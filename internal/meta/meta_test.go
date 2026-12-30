package meta

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestParseFrameRate(t *testing.T) {
	cases := map[string]float64{
		"24000/1001": 23.976023976023978,
		"30/1":       30,
		"30":         30,
		"0/0":        0,
		"":           0,
		"abc":        0,
		"10/0":       0,
	}
	for in, want := range cases {
		got := ParseFrameRate(in)
		if diff := got - want; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("ParseFrameRate(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestParseProbe(t *testing.T) {
	js := `{"streams":[{"codec_type":"video","width":1920,"height":1080,"avg_frame_rate":"24000/1001","r_frame_rate":"24000/1001"}],
	        "format":{"duration":"1420.5"}}`
	info, err := ParseProbe([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	if info.DurationMs != 1420500 || info.Width != 1920 || info.Height != 1080 || info.Fps != 23.98 {
		t.Fatalf("got %+v", info)
	}

	// format.duration が無いときはストリームの duration を使う。avg が 0/0 なら r_frame_rate。
	js = `{"streams":[{"codec_type":"video","width":640,"height":360,"avg_frame_rate":"0/0","r_frame_rate":"25/1","duration":"12.34"}],"format":{}}`
	info, err = ParseProbe([]byte(js))
	if err != nil || info.DurationMs != 12340 || info.Fps != 25 {
		t.Fatalf("fallback: %+v err=%v", info, err)
	}

	// 映像ストリームが無い/壊れた JSON。
	if info, err = ParseProbe([]byte(`{"streams":[],"format":{"duration":"3"}}`)); err != nil || info.DurationMs != 3000 || info.Width != 0 {
		t.Fatalf("no stream: %+v err=%v", info, err)
	}
	if _, err = ParseProbe([]byte(`not json`)); err == nil {
		t.Fatal("壊れた JSON はエラーのはず")
	}
}

func TestSeekSeconds(t *testing.T) {
	cases := map[int64]float64{0: 5, -1: 5, 5_000: 1, 600_000: 60, 99_999_999: 120}
	for ms, want := range cases {
		if got := SeekSeconds(ms); got != want {
			t.Errorf("SeekSeconds(%d) = %v, want %v", ms, got, want)
		}
	}
}

func TestKey(t *testing.T) {
	mt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	k1 := Key(`D:\v\A.mp4`, 100, mt)
	if k1 != Key(`d:\v\a.mp4`, 100, mt) {
		t.Error("パスの大文字小文字は同じキーにする(Windows)")
	}
	if k1 == Key(`D:\v\A.mp4`, 101, mt) || k1 == Key(`D:\v\A.mp4`, 100, mt.Add(time.Second)) {
		t.Error("サイズ・更新日時が変われば別のキーのはず")
	}
	if len(k1) != 40 {
		t.Errorf("sha1 hex の長さ = %d", len(k1))
	}
}

func TestThumbnailer_NoFfmpeg(t *testing.T) {
	th := NewThumbnailer("", t.TempDir(), 2)
	if _, err := th.Get(context.Background(), `D:\v\a.mp4`, 1, time.Now(), 0); err == nil {
		t.Fatal("ffmpeg 未設定ではエラーのはず")
	}
}

// 実際の ffmpeg / ffprobe がある環境でだけ動く統合テスト。
func TestThumbnailerAndProbe_Integration(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg が PATH に無いためスキップ")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe が PATH に無いためスキップ")
	}

	dir := t.TempDir()
	video := filepath.Join(dir, "test.mp4")
	gen := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=size=640x360:rate=24:duration=3",
		"-pix_fmt", "yuv420p", "-y", video)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("テスト動画を作れません: %v: %s", err, out)
	}
	st, _ := os.Stat(video)

	info, err := Probe(context.Background(), ffprobe, video)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 640 || info.Height != 360 || info.Fps != 24 || info.DurationMs < 2900 || info.DurationMs > 3100 {
		t.Fatalf("probe = %+v", info)
	}

	th := NewThumbnailer(ffmpeg, filepath.Join(dir, "thumbs"), 2)
	// 同時に複数リクエストが来ても、全員が同じ結果を得る(生成は1回にまとまる)。
	var wg sync.WaitGroup
	paths := make([]string, 5)
	errs := make([]error, 5)
	for i := range paths {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			paths[i], errs[i] = th.Get(context.Background(), video, st.Size(), st.ModTime(), info.DurationMs)
		}(i)
	}
	wg.Wait()
	for i := range paths {
		if errs[i] != nil || paths[i] != paths[0] {
			t.Fatalf("Get[%d] = %q, %v", i, paths[i], errs[i])
		}
	}
	b, err := os.ReadFile(paths[0])
	if err != nil || len(b) < 3 || b[0] != 0xFF || b[1] != 0xD8 {
		t.Fatalf("JPEG ではない: %v", err)
	}
	// 一時ファイルが残っていない。
	matches, _ := filepath.Glob(filepath.Join(dir, "thumbs", "*", "*.tmp.jpg"))
	if len(matches) != 0 {
		t.Fatalf("一時ファイルが残っている: %v", matches)
	}
	// 2回目はキャッシュを返す(更新されない)。
	before, _ := os.Stat(paths[0])
	again, err := th.Get(context.Background(), video, st.Size(), st.ModTime(), info.DurationMs)
	after, _ := os.Stat(again)
	if err != nil || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("キャッシュが効いていない: %v", err)
	}

	// 壊れたファイルは失敗し、続けて呼んでも再実行されない(失敗キャッシュ)。
	bad := filepath.Join(dir, "bad.mp4")
	_ = os.WriteFile(bad, []byte("not a video"), 0o644)
	bst, _ := os.Stat(bad)
	if _, err := th.Get(context.Background(), bad, bst.Size(), bst.ModTime(), 0); err == nil {
		t.Fatal("壊れたファイルは失敗するはず")
	}
	if _, err := th.Get(context.Background(), bad, bst.Size(), bst.ModTime(), 0); err == nil {
		t.Fatal("失敗キャッシュ中もエラーのはず")
	}
}
