// Package player は MPC-BE の起動と、Web Interface からの再生位置の取得を扱う。
package player

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MinResumeMs より短い再生位置はレジューム対象にしない(最初から見るのと大差ないため)。
	MinResumeMs int64 = 5_000
	// WatchedRatio 以上再生していれば「視聴済み」とみなす(位置が取れた場合のみ判定に使う)。1.0 は、最終フレームまで
	// 再生し終えた(位置が長さに達した)ときだけ。MPC-BE は、最後まで再生すると位置が長さちょうどで止まる。
	WatchedRatio = 1.0
	// PollInterval は Web Interface を確認する間隔。確認するだけなら軽い(ローカル通信 + DB の
	// 1行更新)ので、短くしても問題は無い。DB への書き込み・画面への通知は、ここより長い間隔で
	// 別途まとめて行う(App.Play の progressSaveInterval)ので、確認を頻繁にしても、その分だけ
	// 書き込みが増えるわけではない。
	PollInterval = 1 * time.Second
	// WarmupPollInterval は、まだ一度も位置が取れていない間の確認間隔。起動直後は Web Interface が
	// まだ立ち上がっていないことがあるので、短い間隔で試し、取れたら PollInterval に戻す。
	// (PollInterval と同じ値で構わないが、意味合いが違うので、定数としては分けておく)
	WarmupPollInterval = 1 * time.Second
	// DefaultWebPort は MPC-BE の Web Interface の既定ポート。
	DefaultWebPort = 13579
	// MinWebPort / MaxWebPort は、指定できるポートの範囲。
	MinWebPort = 1
	MaxWebPort = 65535
)

// ValidWebPort は、port が Web Interface のポートとして使える値かどうか。
func ValidWebPort(port int) bool { return port >= MinWebPort && port <= MaxWebPort }

// NormalizePosition は保存する再生位置を整える。MinResumeMs 未満は「見ていない」のと同じなので 0 にする。
// (再開の閾値と、画面の「途中」表示の閾値をそろえるため、保存の時点で丸める)
func NormalizePosition(positionMs int64) int64 {
	if positionMs < MinResumeMs {
		return 0
	}
	return positionMs
}

// Decide は再生終了時の (視聴済みか, 保存する再生位置, 判定できたか) を決める。
//
// Web Interface から一度も情報が取れなかった場合(無効/未対応のプレイヤー、取れる前に閉じた)は
// 判定材料がないので known=false を返す。呼び出し側は視聴状態を何も変えないこと
// (開いてすぐ閉じただけで視聴済みにしないため)。
//
// 視聴済みになっても、実際に再生した位置はそのまま保存する(サムネイルに、どこまで見たか表示する
// ため)。次に見るとき最初から再生させたい場合は、呼び出し側(App.Play)で、視聴済みのときだけ
// レジューム位置として使わないようにすること(保存されている位置自体は変えない)。
func Decide(finalPositionMs, finalDurationMs int64) (watched bool, savedPositionMs int64, known bool) {
	if finalDurationMs <= 0 {
		return false, 0, false
	}
	if float64(finalPositionMs) >= float64(finalDurationMs)*WatchedRatio {
		return true, NormalizePosition(finalPositionMs), true
	}
	return false, NormalizePosition(finalPositionMs), true
}

// BuildArgs は MPC-BE に渡す引数を作る。再生位置が一定以上あれば /start で再開する。
func BuildArgs(videoPath string, resumeMs int64) []string {
	args := []string{videoPath}
	if resumeMs >= MinResumeMs {
		args = append(args, "/start", strconv.FormatInt(resumeMs, 10))
	}
	return args
}

// Status は再生位置と長さ(ミリ秒)、いま再生しているファイルのパス。
type Status struct {
	PositionMs int64
	DurationMs int64
	// FilePath は、いま再生しているファイルのフルパス。variables.html に無い・空のときは空文字
	// (このアプリを介さずに切り替えられたかどうかの判定には使うが、無くても位置・長さは使える)。
	FilePath string
	// State は再生状態(MPC の state 項目: 0=停止, 1=一時停止, 2=再生中)。取れなければ StateUnknown。
	State int
}

// StateUnknown は、variables.html から再生状態が取れなかったとき。
const StateUnknown = -1

// MPC の state 項目の値。
const stateStopped = 0

// reachedEnd は、最後まで(最終フレームまで)再生し終えたかどうか。
//   - 位置が長さに達した(実機の MPC-BE は、再生し終えると位置が長さちょうどで止まる)
//   - 停止して位置が 0 に戻ったが、直前の確認で位置が長さに達していた
//
// 終わり際に差し掛かっただけ(長さに達していない)では、終わりとみなさない。視聴済みの判定
// (Decide、WatchedRatio=1.0)と同じ基準。
func reachedEnd(st Status, lastPos, lastDur int64) bool {
	if st.DurationMs > 0 && st.PositionMs >= st.DurationMs {
		return true
	}
	if st.State == stateStopped && lastDur > 0 {
		watched, _, _ := Decide(lastPos, lastDur)
		return watched
	}
	return false
}

// Client は MPC-BE の Web Interface(variables.html)を読む。
type Client struct {
	// urlMu は baseURL を守る。設定画面でポートを変えると、再生中のポーリングと並行して書き換わるため。
	urlMu   sync.RWMutex
	baseURL string
	http    *http.Client
}

func localURL(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }

// NewClient は 127.0.0.1:port の Web Interface に接続するクライアントを返す。
func NewClient(port int) *Client {
	return NewClientTransport(localURL(port), nil)
}

// SetPort は、接続先を 127.0.0.1:port に変える。次の通信から反映される(再生中でも使える)。
func (c *Client) SetPort(port int) {
	c.urlMu.Lock()
	c.baseURL = localURL(port)
	c.urlMu.Unlock()
}

func (c *Client) base() string {
	c.urlMu.RLock()
	defer c.urlMu.RUnlock()
	return c.baseURL
}

// NewClientTransport はベース URL と、通信の実体(rt)を指定してクライアントを作る。rt が nil なら標準の通信。
//
// テストでは、実際のソケットを開かずに応答を返す RoundTripper を渡す。テスト用の exe が
// ローカルで待ち受け・接続をすると、セキュリティソフトの許可確認が毎回出て(テスト用の exe は
// 実行のたびに違う場所に作られる)、その間の通信が待たされてテストが不安定になるため。
func NewClientTransport(baseURL string, rt http.RoundTripper) *Client {
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: 5 * time.Second, Transport: rt}}
}

var reNumber = func(id string) *regexp.Regexp {
	return regexp.MustCompile(`<p id="` + id + `">(-?\d+)</p>`)
}

var (
	rePosition = reNumber("position")
	reDuration = reNumber("duration")
	// reFilePath は、いま再生しているファイルのフルパス(variables.html の filepath 項目)。
	reFilePath = regexp.MustCompile(`<p id="filepath">(.*?)</p>`)
	reState    = reNumber("state")
)

// ParseStatus は variables.html から位置・長さ・ファイルパスを取り出す。位置・長さが取れなければ
// ok=false(ファイルパスは、無い・空でも ok=true のまま。古いバージョンでは無いことがあるため)。
func ParseStatus(body string) (Status, bool) {
	pm := rePosition.FindStringSubmatch(body)
	dm := reDuration.FindStringSubmatch(body)
	if pm == nil || dm == nil {
		return Status{}, false
	}
	pos, err1 := strconv.ParseInt(pm[1], 10, 64)
	dur, err2 := strconv.ParseInt(dm[1], 10, 64)
	if err1 != nil || err2 != nil {
		return Status{}, false
	}
	st := Status{PositionMs: pos, DurationMs: dur, State: StateUnknown}
	if fm := reFilePath.FindStringSubmatch(body); fm != nil {
		st.FilePath = html.UnescapeString(fm[1])
	}
	if sm := reState.FindStringSubmatch(body); sm != nil {
		if v, err := strconv.Atoi(sm[1]); err == nil {
			st.State = v
		}
	}
	return st, true
}

// Status は現在の再生状態を返す。Web Interface が無効・未起動・応答なしのときは ok=false
// (レジューム機能が使えないだけなので、エラーにはしない)。
func (c *Client) Status(ctx context.Context) (Status, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+"/variables.html", nil)
	if err != nil {
		return Status{}, false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Status{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Status{}, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Status{}, false
	}
	return ParseStatus(string(body))
}

// queryEscape は、クエリ文字列の値を組み立てる。url.QueryEscape(url.Values.Encode が使うもの)は
// 空白を "+" にするが、MPC-BE の Web Interface は "+" を空白に戻さない(実機で確認済み)。
// そのため url.PathEscape を使い、空白は "%20" にする。
func queryEscape(s string) string { return url.PathEscape(s) }

// get は、Web Interface に GET だけ投げて、200 で返ってきたかどうかを見る(本文は使わない)。
// query はすでに組み立て済みのクエリ文字列(key=value の並び。queryEscape で組み立てる)。
// isUnreachable は、Web Interface に「そもそも繋がらない」(無効になっている、応答するものが無い)と
// 言えるかどうか。タイムアウト(繋がってはいるが、応答が遅い・途中で止まった)は含めない。
// タイムアウトのときは、サーバー側(MPC-BE)は生きていて処理中の可能性があり、そこへ実行ファイルを
// 起動し直してもう一つファイルを開かせようとすると、二重に開こうとして MPC-BE 側で競合し、
// クラッシュすることがある(実機でアクセス違反を確認済み)。
func isUnreachable(err error) bool {
	if err == nil {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return false
	}
	return true
}

func (c *Client) get(ctx context.Context, path string, query string) error {
	u := c.base() + path
	if query != "" {
		u += "?" + query
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("web interface returned %s", resp.Status)
	}
	return nil
}

// OpenFile は、Web Interface(/browser.html?path=...)経由で、いま起動しているプレイヤーに
// 指定したファイルを開かせる(MPC-HC/MPC-BE のソース(WebClientSocket.cpp の OnBrowser)で確認した
// 挙動)。プレイヤーを起動し直さずにファイルだけ切り替えたいときに使う。
func (c *Client) OpenFile(ctx context.Context, path string) error {
	return c.get(ctx, "/browser.html", "path="+queryEscape(path))
}

// SeekTo は、Web Interface(/command.html?wm_command=-1&position=...)経由で再生位置を移動する
// (同じく WebClientSocket.cpp の OnCommand、CMD_SETPOS で確認)。position は H:MM:SS:mmm 形式
// (区切りの文字自体は何でもよいが、見慣れた形にそろえる)。
func (c *Client) SeekTo(ctx context.Context, ms int64) error {
	if ms < 0 {
		ms = 0
	}
	h := ms / 3_600_000
	m := (ms / 60_000) % 60
	s := (ms / 1_000) % 60
	rem := ms % 1_000
	pos := fmt.Sprintf("%d:%02d:%02d:%03d", h, m, s, rem)
	return c.get(ctx, "/command.html", "wm_command=-1&position="+queryEscape(pos))
}

// pollStatus は ctx が終わるまで status を繰り返し呼び、長さが取れた(DurationMs > 0)ものを onOK に渡す。
// まだ一度も取れていない間は warmup 間隔、一度取れたら steady 間隔で確認する。
func pollStatus(ctx context.Context, status func(context.Context) (Status, bool), warmup, steady time.Duration, onOK func(Status)) {
	interval := warmup
	t := time.NewTimer(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if st, ok := status(ctx); ok && st.DurationMs > 0 {
				interval = steady
				onOK(st)
			}
			t.Reset(interval)
		}
	}
}

// Launcher は MPC-BE を起動して再生を見守る。
//
// 既に起動しているときに続けて Play を呼んでも、ウィンドウは開き直さない。Web Interface が
// 使えれば、それ経由(/browser.html?path=...)でいま開いているウィンドウにファイルだけ開かせる。
// 使えなければ、MPC-BE の既定の「複数のインスタンスを起動しない」設定を当てにして、実行ファイルを
// 起動し直す(新しいウィンドウは開かず、いま開いているウィンドウへ転送されて、後から起動した
// プロセス自体はすぐ終了する)。この Launcher は、それを前提に「本体のプロセス(最初に起動した
// もの)がまだ生きているか」と「いまどのファイルを追っているか」を別々に管理する。
type Launcher struct {
	ExePath string
	Web     *Client

	// Resolve は、このアプリを介さず(プレイヤー自体の操作で)別のファイルに切り替わったと分かった
	// ときに呼ばれる。path がライブラリに無い(呼び出し側が知らない)ときは tracked=false を返すこと
	// (そのまま見失った扱いにする)。tracked=true なら、resumeMs の位置へシークしてから、
	// onProgress/onExit を使って(通常の Play と同じように)そのファイルの追跡を続ける。
	// nil なら、見失ったファイルは追わない。
	Resolve func(path string) (resumeMs int64, onProgress func(pos, dur int64), onExit func(pos, dur int64), tracked bool)

	mu      sync.Mutex
	running bool      // 本体のプロセス(最初の起動)がまだ終了していないか
	cur     *tracking // いま追っているファイル(何も再生していない・見失っていれば nil)
}

// tracking は、いま追っている1本の動画の状態。
type tracking struct {
	cancel     context.CancelFunc   // このファイルのポーリングを止める
	onProgress func(pos, dur int64) // 進捗を、呼び出し元(App)へ知らせる
	onExit     func(pos, dur int64) // このファイルの最後を、呼び出し元(App)へ知らせる
	want       string               // 追っているファイルのパス(見失ったかどうかの判定に使う)
	lastPos    int64
	lastDur    int64
	// confirmed は、want のファイルであることを、filepath の一致で一度でも確認できたか。
	confirmed bool
	// loadWaits は、confirmed が付く前に、filepath が一致しなかった回数(読み込み中の猶予に使う)。
	loadWaits int
}

// confirmLoadWaits は、Web Interface 経由でファイルを開かせた直後、confirmed が付く前に
// filepath が一致しなくても待つ回数。MPC-BE 側の反映が一瞬遅れることがあるための猶予
// (これを超えても一致しなければ、見失ったとみなして諦める)。
const confirmLoadWaits = 3

// ErrPlayerNotFound はプレイヤーの実行ファイルが見つからないとき。
var ErrPlayerNotFound = errors.New("player executable not found")

// samePath は、ファイルパスを大文字小文字を区別せずに比べる(Windows のパスなので)。
func samePath(a, b string) bool { return strings.EqualFold(a, b) }

// Play は動画を再生する。resumeMs が一定以上あればその位置から再開する。
//
// 何も再生していなければ、プレイヤーを新しく起動し、その終了(ウィンドウを閉じる)を見守る。
// 既に何か追跡中なら(MPC-BE は複数のインスタンスを起動しない設定が前提)、ウィンドウは開き直さず
// ファイルだけ開かせ、それまで追っていたファイルの最後の位置・長さを、その呼び出しの onExit に
// まず知らせてから、新しいファイルの追跡に切り替える。
//
// 再生中は Web Interface を確認して(位置が取れるまでは WarmupPollInterval、以降は PollInterval ごと)
// onProgress に通知し、このファイルの追跡が終わったとき(次のファイルに切り替わった、プレイヤー側で
// 別のファイルを開かれて見失った、またはプレイヤー本体が終了した)、最後に分かっていた位置・長さを
// onExit に通知する(取れなかったときは 0, 0)。どちらのコールバックも別の goroutine から呼ばれる。
func (l *Launcher) Play(videoPath string, resumeMs int64, onProgress func(pos, dur int64), onExit func(pos, dur int64)) error {
	if l.ExePath == "" {
		return fmt.Errorf("%w (not set)", ErrPlayerNotFound)
	}
	if _, err := os.Stat(l.ExePath); err != nil {
		return fmt.Errorf("%w: %s", ErrPlayerNotFound, l.ExePath)
	}

	l.mu.Lock()
	prev := l.cur
	l.cur = nil         // 前のファイルは、これから確定させる(この後の起動に失敗しても、宙ぶらりんにしない)
	fresh := !l.running // 本体のプロセスがまだ無ければ、これから新しく起動する
	if fresh {
		l.running = true
	}
	l.mu.Unlock()

	// 既に何か追っていれば、まずそちらを確定させる(プロセスの終了を待たず、いま切り替わったことにする)。
	if prev != nil {
		prev.cancel()
		l.mu.Lock()
		pos, dur := prev.lastPos, prev.lastDur
		l.mu.Unlock()
		if prev.onExit != nil {
			prev.onExit(pos, dur)
		}
	}

	var cmd *exec.Cmd
	if fresh {
		// 何も起動していない: 実行ファイルを新しく起動する。
		cmd = exec.Command(l.ExePath, BuildArgs(videoPath, resumeMs)...)
		if err := cmd.Start(); err != nil {
			l.mu.Lock()
			l.running = false
			l.mu.Unlock()
			return fmt.Errorf("start player: %w", err)
		}
	} else if err := l.Web.OpenFile(context.Background(), videoPath); err == nil {
		// 既に起動済み: Web Interface 経由でファイルだけ開かせる(ウィンドウは開き直さない)。
		if resumeMs >= MinResumeMs {
			_ = l.Web.SeekTo(context.Background(), resumeMs) // 失敗しても、最初から再生されるだけ
		}
	} else if isUnreachable(err) {
		// Web Interface に接続すらできない(無効になっている等、明確に「無い」と分かる)ときだけ、
		// 実行ファイルを起動し直す。MPC-BE が複数のインスタンスを起動しない設定なら、いま開いている
		// ウィンドウへ転送されるはず。
		//
		// タイムアウトなど「繋がってはいるが遅い・失敗した」場合はここに来させない。Web Interface は
		// 生きている(=本体のプロセスも生きている)可能性が高く、そこへもう一つプロセスを起動して
		// 二重にファイルを開かせようとすると、MPC-BE 側で競合してクラッシュすることがある
		// (実機で確認済み: アクセス違反で mpc-be64.exe が落ちた)。
		cmd = exec.Command(l.ExePath, BuildArgs(videoPath, resumeMs)...)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start player: %w", err)
		}
	} else {
		return fmt.Errorf("open next file via web interface: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	t := &tracking{cancel: cancel, onProgress: onProgress, onExit: onExit, want: videoPath}
	l.mu.Lock()
	l.cur = t
	l.mu.Unlock()

	// 進捗の確認は、プロセス終了の検知とは別に自走させる。
	pollDone := make(chan struct{})
	go func() {
		defer close(pollDone)
		pollStatus(ctx, l.Web.Status, WarmupPollInterval, PollInterval, func(st Status) { l.onStatus(t, st) })
	}()

	if fresh {
		// 最初の起動のときだけ、本体のプロセス(ウィンドウ)の終了を見守る。複数のインスタンスを
		// 起動しない設定なら、以降の Play はこのプロセスを起動し直さない(2個目以降の起動は、
		// ファイルを転送してすぐ終了するだけなので、その終了は追わない)。
		go func() {
			_ = cmd.Wait()
			cancel()
			<-pollDone // poll goroutine の書き込みが終わってから読む(happens-before)
			l.mu.Lock()
			l.running = false
			cur := l.cur
			l.cur = nil
			var pos, dur int64
			if cur != nil {
				pos, dur = cur.lastPos, cur.lastDur
			}
			l.mu.Unlock()
			if cur != nil {
				// cur は、後から Web Interface 経由で切り替えたファイルのこともある。その確認は
				// 上の cancel(最初のファイルのもの)では止まらないので、ここで止める。
				cur.cancel()
				if cur.onExit != nil {
					cur.onExit(pos, dur)
				}
			}
		}()
	} else if cmd != nil {
		// Web Interface が使えず実行ファイルを起動し直した場合: ファイルを転送したら終わるだけの
		// プロセスなので、看取るだけ(結果は見ない)。
		go func() { _ = cmd.Wait() }()
	}
	return nil
}

// onStatus は、追跡中の t について、Web Interface から取れた状態 st を処理する(ポーリングの goroutine から呼ぶ)。
func (l *Launcher) onStatus(t *tracking, st Status) {
	l.mu.Lock()
	if l.cur != t {
		l.mu.Unlock()
		return // 既に切り替わっている(競合の後始末)
	}
	// ファイルパスが取れていて、追っているものと違えば、このアプリを介さず
	// プレイヤー側で別のファイルに切り替えられたとみなす(取れない・空のときは判定しない)。
	if st.FilePath != "" && !samePath(st.FilePath, t.want) {
		// このファイルへの切り替え自体を、まだ一度も確認できていない(t.confirmed が false)
		// うちは例外にする。Web Interface 経由で開かせた直後は、MPC-BE 側の反映が一瞬遅れて、
		// まだ前のファイルの filepath を返すことがある(読み込み中)。confirmLoadWaits 回までは
		// 「まだ読み込み中」として待ち、それでも一致しなければ、そこで諦める。
		if !t.confirmed {
			t.loadWaits++
			if t.loadWaits < confirmLoadWaits {
				l.mu.Unlock()
				return
			}
		}
		// 直前まで分かっていたこのファイルの状態で確定する。
		l.cur = nil
		prevOnExit, prevPos, prevDur := t.onExit, t.lastPos, t.lastDur
		l.mu.Unlock()
		if prevOnExit != nil {
			prevOnExit(prevPos, prevDur)
		}
		l.followSwitch(t, st.FilePath)
		return
	}
	t.confirmed = true
	// 最後まで再生し終えたら、プレイヤーを閉じるのを待たずに、このファイルを確定する
	// (ウィンドウは開いたまま。「自動で次を再生」が、ここから次のファイルへ進める)。
	if reachedEnd(st, t.lastPos, t.lastDur) {
		pos, dur := st.PositionMs, st.DurationMs
		if st.DurationMs <= 0 || st.PositionMs < st.DurationMs {
			pos, dur = t.lastPos, t.lastDur // 停止して位置が 0 に戻った場合は、直前の値を使う
		}
		onProgress, onExit := t.onProgress, t.onExit
		l.cur = nil
		l.mu.Unlock()
		t.cancel()
		if onProgress != nil {
			onProgress(pos, dur)
		}
		if onExit != nil {
			onExit(pos, dur)
		}
		return
	}
	t.lastPos, t.lastDur = st.PositionMs, st.DurationMs
	onProgress := t.onProgress
	l.mu.Unlock()
	if onProgress != nil {
		onProgress(st.PositionMs, st.DurationMs)
	}
}

// followSwitch は、プレイヤー側の操作で newPath に切り替わったとき、呼び出し元(App)がそのファイルを
// 知っていれば、保存されている位置へシークしてから、t を使って追い続ける。知らなければ追跡をやめる
// (何を再生しているか分からないまま、無理に追い続けない)。
func (l *Launcher) followSwitch(t *tracking, newPath string) {
	if l.Resolve != nil {
		if resumeMs, onProgress, onExit, tracked := l.Resolve(newPath); tracked {
			if resumeMs >= MinResumeMs {
				_ = l.Web.SeekTo(context.Background(), resumeMs)
			}
			l.mu.Lock()
			t.want, t.onProgress, t.onExit = newPath, onProgress, onExit
			t.lastPos, t.lastDur, t.confirmed, t.loadWaits = 0, 0, false, 0
			l.cur = t
			l.mu.Unlock()
			return
		}
	}
	l.mu.Lock()
	l.cur = nil
	l.mu.Unlock()
	t.cancel()
}
