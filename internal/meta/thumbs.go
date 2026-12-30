package meta

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ThumbWidth はサムネイルの幅(px)。一覧・グリッドの両方で使える大きさにする。
const ThumbWidth = 320

// Thumbnailer は ffmpeg でサムネイルを生成し、ディスクにキャッシュする。
// 生成は表示された分だけ(HTTP リクエストが来たときだけ)行い、同時実行数を制限する。
type Thumbnailer struct {
	ffmpegPath string
	dir        string
	sem        chan struct{}

	mu       sync.Mutex
	inflight map[string]*call
	failed   map[string]time.Time
}

type call struct {
	done chan struct{}
	path string
	err  error
}

// ErrNoFfmpeg は ffmpeg が設定されていないとき。
var ErrNoFfmpeg = errors.New("ffmpeg not found")

// NewThumbnailer は dir にキャッシュを置く。concurrency は ffmpeg の同時実行数。
func NewThumbnailer(ffmpegPath, dir string, concurrency int) *Thumbnailer {
	if concurrency < 1 {
		concurrency = 1
	}
	return &Thumbnailer{
		ffmpegPath: ffmpegPath,
		dir:        dir,
		sem:        make(chan struct{}, concurrency),
		inflight:   map[string]*call{},
		failed:     map[string]time.Time{},
	}
}

// SetFfmpeg は ffmpeg のパスを差し替える(設定変更時)。
func (t *Thumbnailer) SetFfmpeg(path string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ffmpegPath = path
	t.failed = map[string]time.Time{}
}

// Key はサムネイルのキャッシュキー。ファイルが変わったら(サイズ・更新日時)別のキーになる。
func Key(videoPath string, sizeBytes int64, modTime time.Time) string {
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d", strings.ToLower(videoPath), sizeBytes, modTime.UnixNano())))
	return hex.EncodeToString(h[:])
}

// SeekSeconds はサムネイルに使う位置(秒)。長さの 10%(1〜120 秒)。長さ不明なら 5 秒。
func SeekSeconds(durationMs int64) float64 {
	if durationMs <= 0 {
		return 5
	}
	s := float64(durationMs) / 1000 / 10
	if s < 1 {
		s = 1
	}
	if s > 120 {
		s = 120
	}
	return s
}

// Get はサムネイル(JPEG)のファイルパスを返す。無ければ生成する。
// 同じ動画への同時リクエストは1回の ffmpeg 実行にまとめる。
func (t *Thumbnailer) Get(ctx context.Context, videoPath string, sizeBytes int64, modTime time.Time, durationMs int64) (string, error) {
	key := Key(videoPath, sizeBytes, modTime)
	out := filepath.Join(t.dir, key[:2], key+".jpg")
	if st, err := os.Stat(out); err == nil && st.Size() > 0 {
		return out, nil
	}

	t.mu.Lock()
	ffmpeg := t.ffmpegPath
	if ffmpeg == "" {
		t.mu.Unlock()
		return "", ErrNoFfmpeg
	}
	// 直近で失敗した動画は、しばらく再試行しない(壊れたファイルで ffmpeg を回し続けない)。
	// 期限が過ぎていれば、ここで掃除する(failed に、二度と参照されない古いキーが残り続けないように)。
	if at, ok := t.failed[key]; ok {
		if time.Since(at) < 10*time.Minute {
			t.mu.Unlock()
			return "", errors.New("thumbnail generation failed recently")
		}
		delete(t.failed, key)
	}
	if c, ok := t.inflight[key]; ok {
		t.mu.Unlock()
		select {
		case <-c.done:
			return c.path, c.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	c := &call{done: make(chan struct{})}
	t.inflight[key] = c
	t.mu.Unlock()

	c.path, c.err = t.generate(ctx, ffmpeg, videoPath, out, durationMs)

	t.mu.Lock()
	delete(t.inflight, key)
	if c.err != nil && ctx.Err() == nil {
		t.failed[key] = time.Now()
	}
	t.mu.Unlock()
	close(c.done)
	return c.path, c.err
}

func (t *Thumbnailer) generate(ctx context.Context, ffmpeg, videoPath, out string, durationMs int64) (string, error) {
	// 同時実行数の制限。
	select {
	case t.sem <- struct{}{}:
		defer func() { <-t.sem }()
	case <-ctx.Done():
		return "", ctx.Err()
	}

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", fmt.Errorf("create thumbnail folder: %w", err)
	}
	tmp := out + ".tmp.jpg"
	defer func() { _ = os.Remove(tmp) }() // 一時ファイルは常に片付ける(成功時は rename 済みで存在しない)

	// 短い動画などでシーク位置が長さを超えると画が取れないので、失敗したら先頭(0 秒)で再試行する。
	seeks := []float64{SeekSeconds(durationMs), 0}
	var lastErr error
	for _, sec := range seeks {
		if err := runFfmpeg(ctx, ffmpeg, videoPath, tmp, sec); err != nil {
			lastErr = err
			continue
		}
		if st, err := os.Stat(tmp); err != nil || st.Size() == 0 {
			lastErr = fmt.Errorf("ffmpeg produced no image (seek=%.0fs)", sec)
			continue
		}
		if err := os.Rename(tmp, out); err != nil {
			return "", fmt.Errorf("save thumbnail: %w", err)
		}
		return out, nil
	}
	return "", lastErr
}

func runFfmpeg(ctx context.Context, ffmpeg, in, out string, seekSec float64) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-ss", strconv.FormatFloat(seekSec, 'f', 3, 64),
		"-i", in,
		"-frames:v", "1",
		"-vf", "scale="+strconv.Itoa(ThumbWidth)+":-2",
		"-q:v", "4",
		"-y", out)
	hideWindow(cmd)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg failed (%s): %w: %s", in, err, strings.TrimSpace(errb.String()))
	}
	return nil
}
