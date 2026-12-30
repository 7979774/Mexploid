package player

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// このテストバイナリ自身を、疑似プレイヤーとして使うための仕掛け(Play が本物の exe を起動する
// 前提のため)。環境変数(stopfile のパス)が立っていれば、テストは実行せず、その stopfile が
// 現れる(またはタイムアウトする)まで生き続けて終了する(=ウィンドウが開きっぱなしの体を作る)。
// 無ければ、いつも通りテストを実行する。
func TestMain(m *testing.M) {
	if stopFile := os.Getenv("MEXPLOID_TEST_FAKE_PLAYER_STOPFILE"); stopFile != "" {
		deadline := time.Now().Add(20 * time.Second) // 何かの理由で消し忘れても、いつかは終わる保険
		for time.Now().Before(deadline) {
			if _, err := os.Stat(stopFile); err == nil {
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakePlayerExe は、Launcher.ExePath に指定できる「本物の exe」として、このテストバイナリ自身の
// パスを返す。起動すると、テストが終わって t.Cleanup が stopfile を作るまで生き続ける
// (=本体のプロセスが生きている状態を、テストの都合に合わせて作れる)。テストの終了後に
// このテストバイナリ自身のファイルが削除できず go test がエラーになるのを防ぐため、時間ではなく
// 合図(stopfile)で終わらせる。
func fakePlayerExe(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	stopFile := filepath.Join(t.TempDir(), "stop")
	t.Setenv("MEXPLOID_TEST_FAKE_PLAYER_STOPFILE", stopFile)
	t.Cleanup(func() {
		_ = os.WriteFile(stopFile, nil, 0o644)
		time.Sleep(150 * time.Millisecond) // 子プロセスが気づいて終わる猶予
	})
	return exe
}

// 常に接続できない(位置は取れない)、切り替えの挙動だけを見るための Web Interface。
func unreachableWeb() *Client {
	return NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	}))
}

// recorder は、onExit が呼ばれた順番と引数を、goroutine から積んでも安全に記録する。
type recorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorder) onExit(name string) func(pos, dur int64) {
	return func(pos, dur int64) {
		r.mu.Lock()
		r.calls = append(r.calls, name+":"+strconv.FormatInt(pos, 10)+"/"+strconv.FormatInt(dur, 10))
		r.mu.Unlock()
	}
}

func (r *recorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("待っていた条件が満たされないままタイムアウトした")
}

func TestDecide(t *testing.T) {
	cases := []struct {
		name         string
		pos, dur     int64
		wantWatched  bool
		wantSavedPos int64
		wantKnown    bool
	}{
		{"情報なし(長さ0)は判定しない(視聴済みにしない)", 0, 0, false, 0, false},
		{"負の長さも情報なし扱い", 5, -1, false, 0, false},
		{"100%(位置が長さに達した)だけが視聴済み。位置はサムネイル表示用にそのまま保存", 1_000_000, 1_000_000, true, 1_000_000, true},
		{"99.9% でも視聴済みにしない(最終フレームまで見ていない)", 999_000, 1_000_000, false, 999_000, true},
		{"98% は視聴済みにせず位置を保存", 980_000, 1_000_000, false, 980_000, true},
		{"89% は途中で位置を保存", 890_000, 1_000_000, false, 890_000, true},
		{"5 秒ちょうどは再開できるので保存", MinResumeMs, 1_000_000, false, MinResumeMs, true},
		{"5 秒未満は見ていない扱い(0 に丸める)", MinResumeMs - 1, 1_000_000, false, 0, true},
		{"開始直後(0)", 0, 1_000_000, false, 0, true},
	}
	for _, c := range cases {
		w, p, k := Decide(c.pos, c.dur)
		if w != c.wantWatched || p != c.wantSavedPos || k != c.wantKnown {
			t.Errorf("%s: got (%v,%d,%v), want (%v,%d,%v)", c.name, w, p, k, c.wantWatched, c.wantSavedPos, c.wantKnown)
		}
	}
}

func TestNormalizePosition(t *testing.T) {
	for _, c := range []struct{ in, want int64 }{
		{0, 0}, {1, 0}, {MinResumeMs - 1, 0}, {MinResumeMs, MinResumeMs}, {123_456, 123_456},
	} {
		if got := NormalizePosition(c.in); got != c.want {
			t.Errorf("NormalizePosition(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

// 位置が取れるまでは短い間隔(warmup)で試し、取れたら長い間隔(steady)に戻る。
func TestPollStatus_WarmupThenSteady(t *testing.T) {
	var calls []time.Time
	status := func(context.Context) (Status, bool) {
		calls = append(calls, time.Now())
		switch len(calls) {
		case 1, 2:
			return Status{}, false // まだ Web Interface が立ち上がっていない
		case 3:
			return Status{PositionMs: 1, DurationMs: 0}, true // 長さ 0 は「まだ」扱い
		default:
			return Status{PositionMs: int64(len(calls)) * 1000, DurationMs: 60_000}, true
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	var got []Status
	done := make(chan struct{})
	go func() {
		defer close(done)
		pollStatus(ctx, status, 20*time.Millisecond, 150*time.Millisecond, func(st Status) {
			got = append(got, st)
			if len(got) == 2 {
				cancel()
			}
		})
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("pollStatus が終わらない")
	}

	if len(got) != 2 || got[0].DurationMs != 60_000 {
		t.Fatalf("通知された状態 = %+v (calls=%d)", got, len(calls))
	}
	// 4 回目(最初に取れた)から 5 回目(次)までは steady 間隔、それ以前は warmup 間隔。
	if gap := calls[1].Sub(calls[0]); gap > 120*time.Millisecond {
		t.Errorf("取れるまでは短い間隔のはず: %v", gap)
	}
	if gap := calls[4].Sub(calls[3]); gap < 100*time.Millisecond {
		t.Errorf("取れた後は長い間隔に戻るはず: %v", gap)
	}
}

func TestBuildArgs(t *testing.T) {
	if got := BuildArgs(`D:\v\a.mp4`, 0); !reflect.DeepEqual(got, []string{`D:\v\a.mp4`}) {
		t.Errorf("再開なし: %v", got)
	}
	if got := BuildArgs(`D:\v\a.mp4`, 4_999); len(got) != 1 {
		t.Errorf("5秒未満は再開しない: %v", got)
	}
	want := []string{`D:\v\a.mp4`, "/start", "12345"}
	if got := BuildArgs(`D:\v\a.mp4`, 12_345); !reflect.DeepEqual(got, want) {
		t.Errorf("再開あり: %v, want %v", got, want)
	}
}

func TestParseStatus(t *testing.T) {
	body := `<html><p id="state">2</p><p id="position">83000</p><p id="duration">1420000</p></html>`
	st, ok := ParseStatus(body)
	if !ok || st.PositionMs != 83000 || st.DurationMs != 1420000 {
		t.Fatalf("got %+v %v", st, ok)
	}
	if st.FilePath != "" {
		t.Errorf("filepath が無ければ空のはず: %q", st.FilePath)
	}
	if _, ok := ParseStatus(`<p id="position">1</p>`); ok {
		t.Error("duration が無いときは ok=false")
	}
	if _, ok := ParseStatus(`no such`); ok {
		t.Error("該当なしは ok=false")
	}

	withPath := `<p id="position">1</p><p id="duration">2</p><p id="filepath">D:\v\a &amp; b.mkv</p>`
	st2, ok := ParseStatus(withPath)
	if !ok || st2.FilePath != `D:\v\a & b.mkv` {
		t.Fatalf("filepath を取り出せていない(HTML エスケープの解除も): %+v %v", st2, ok)
	}
}

// roundTripFunc は、実際のソケットを開かずに HTTP 応答を返す(http.RoundTripper)。
// httptest.NewServer でローカルに待ち受けると、セキュリティソフトの許可確認が出て通信が待たされる
// (テスト用の exe は実行のたびに違う場所に作られるので、毎回出る)ため、このテストでは使わない。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fakeResponse(r *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}
}

func TestClientStatus(t *testing.T) {
	var requested []string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		if r.URL.Path != "/variables.html" {
			return fakeResponse(r, http.StatusNotFound, "not found"), nil
		}
		return fakeResponse(r, http.StatusOK, `<p id="position">1500</p><p id="duration">3000</p>`), nil
	})

	st, ok := NewClientTransport("http://127.0.0.1:13579", rt).Status(context.Background())
	if !ok || st.PositionMs != 1500 || st.DurationMs != 3000 {
		t.Fatalf("got %+v %v", st, ok)
	}
	if want := []string{"http://127.0.0.1:13579/variables.html"}; !reflect.DeepEqual(requested, want) {
		t.Fatalf("リクエスト先 = %v, want %v", requested, want)
	}

	// Web Interface が応答しない(接続できない)ときは、エラーにせず ok=false。
	down := roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") })
	if _, ok := NewClientTransport("http://127.0.0.1:13579", down).Status(context.Background()); ok {
		t.Error("接続できないときは ok=false のはず")
	}
}

func TestClientSetPort(t *testing.T) {
	var requested []string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requested = append(requested, r.URL.String())
		return fakeResponse(r, http.StatusOK, `<p id="position">1</p><p id="duration">2</p>`), nil
	})
	c := NewClientTransport(localURL(DefaultWebPort), rt)
	c.SetPort(8080)
	_, _ = c.Status(context.Background())
	_ = c.OpenFile(context.Background(), `D:\a.mp4`)
	want := []string{"http://127.0.0.1:8080/variables.html", "http://127.0.0.1:8080/browser.html?path=D:%5Ca.mp4"}
	if !reflect.DeepEqual(requested, want) {
		t.Fatalf("リクエスト先 = %v, want %v", requested, want)
	}
}

func TestValidWebPort(t *testing.T) {
	for _, tc := range []struct {
		port int
		want bool
	}{{0, false}, {1, true}, {13579, true}, {65535, true}, {65536, false}, {-1, false}} {
		if got := ValidWebPort(tc.port); got != tc.want {
			t.Errorf("ValidWebPort(%d) = %v, want %v", tc.port, got, tc.want)
		}
	}
}

func TestClientStatus_Non200(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return fakeResponse(r, http.StatusInternalServerError, `<p id="position">1</p><p id="duration">2</p>`), nil
	})
	if _, ok := NewClientTransport("http://127.0.0.1:13579", rt).Status(context.Background()); ok {
		t.Error("500 は、本文が正しく見えても ok=false のはず")
	}
}

func TestPlay_PlayerNotFound(t *testing.T) {
	l := &Launcher{ExePath: `Z:\no\such\mpc.exe`, Web: NewClient(DefaultWebPort)}
	if err := l.Play(`D:\v\a.mp4`, 0, nil, nil); err == nil {
		t.Fatal("存在しないプレイヤーではエラーのはず")
	}
	l2 := &Launcher{Web: NewClient(DefaultWebPort)}
	if err := l2.Play(`D:\v\a.mp4`, 0, nil, nil); err == nil {
		t.Fatal("未設定ではエラーのはず")
	}
}

// 「自動で次を再生」などで Play が続けて呼ばれたとき、ウィンドウ(本体のプロセス)は開き直さず、
// 前のファイルはプロセスの終了を待たずにすぐ確定させて、次のファイルの追跡に切り替わること。
func TestPlay_SwitchFinishesPreviousWithoutClosingWindow(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)
	l := &Launcher{ExePath: exe, Web: unreachableWeb()}
	var rec recorder

	if err := l.Play(`D:\v\a.mp4`, 0, nil, rec.onExit("a")); err != nil {
		t.Fatalf("1本目: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // 起動の猶予(この間に a のプロセスが終わっていないことが前提)

	if err := l.Play(`D:\v\b.mp4`, 0, nil, rec.onExit("b")); err != nil {
		t.Fatalf("2本目: %v", err)
	}
	// 2本目を再生した直後に、1本目の onExit がすぐ呼ばれる(a のプロセスは、まだ生きたままのはず)。
	if got := rec.snapshot(); len(got) != 1 || got[0] != "a:0/0" {
		t.Fatalf("2本目への切り替え直後の onExit = %v, want [a:0/0]", got)
	}

	if err := l.Play(`D:\v\c.mp4`, 0, nil, rec.onExit("c")); err != nil {
		t.Fatalf("3本目: %v", err)
	}
	if got := rec.snapshot(); len(got) != 2 || got[1] != "b:0/0" {
		t.Fatalf("3本目への切り替え直後の onExit = %v, want 2件目が b:0/0", got)
	}
}

// Web Interface が使えるときは、切り替え時に実行ファイルを起動し直すのではなく、
// /browser.html?path=... を叩いて、いま開いているウィンドウにファイルだけ開かせること。
func TestPlay_SwitchUsesWebInterfaceWithoutRelaunching(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)

	var mu sync.Mutex
	var requested []string
	current := `D:\v\a.mp4`
	var pos int64
	web := NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		requested = append(requested, r.URL.String())
		if r.URL.Path == "/browser.html" {
			current = r.URL.Query().Get("path")
			return fakeResponse(r, http.StatusOK, ""), nil
		}
		if r.URL.Path == "/command.html" {
			return fakeResponse(r, http.StatusOK, ""), nil
		}
		pos += 500
		body := `<p id="position">` + strconv.FormatInt(pos, 10) + `</p><p id="duration">60000</p><p id="filepath">` + current + `</p>`
		return fakeResponse(r, http.StatusOK, body), nil
	}))

	l := &Launcher{ExePath: exe, Web: web}
	var rec recorder

	if err := l.Play(`D:\v\a.mp4`, 0, nil, rec.onExit("a")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond) // 「a」の位置が少なくとも1回は取れるのを待つ

	if err := l.Play(`D:\v\b.mp4`, 0, nil, rec.onExit("b")); err != nil {
		t.Fatal(err)
	}
	if got := rec.snapshot(); len(got) != 1 || !strings.HasPrefix(got[0], "a:") || strings.HasSuffix(got[0], ":0/0") {
		t.Fatalf("切り替え直後の onExit = %v(位置が取れているはず)", got)
	}

	mu.Lock()
	gotBrowser := false
	for _, u := range requested {
		if strings.Contains(u, "/browser.html") && strings.Contains(u, "b.mp4") {
			gotBrowser = true
		}
	}
	mu.Unlock()
	if !gotBrowser {
		t.Fatal("Web Interface(/browser.html)経由で切り替えていない")
	}
}

// Web Interface 経由で切り替えた後にプレイヤーを閉じたら、切り替え先の確認も止まること
// (止まらないと、閉じた後も Web Interface を確認し続ける)。
func TestPlay_StopsPollingSwitchedFileWhenPlayerExits(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)
	stopFile := os.Getenv("MEXPLOID_TEST_FAKE_PLAYER_STOPFILE")

	var mu sync.Mutex
	statusCalls := 0
	current := `D:\v\a.mp4`
	web := NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/browser.html":
			current = r.URL.Query().Get("path")
			return fakeResponse(r, http.StatusOK, ""), nil
		case "/command.html":
			return fakeResponse(r, http.StatusOK, ""), nil
		}
		statusCalls++
		body := `<p id="position">1000</p><p id="duration">60000</p><p id="filepath">` + current + `</p>`
		return fakeResponse(r, http.StatusOK, body), nil
	}))
	calls := func() int {
		mu.Lock()
		defer mu.Unlock()
		return statusCalls
	}

	l := &Launcher{ExePath: exe, Web: web}
	var rec recorder
	if err := l.Play(`D:\v\a.mp4`, 0, nil, rec.onExit("a")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if err := l.Play(`D:\v\b.mp4`, 0, nil, rec.onExit("b")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond) // 「b」の位置が少なくとも1回は取れるのを待つ

	if err := os.WriteFile(stopFile, nil, 0o644); err != nil { // プレイヤーを閉じる
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, func() bool { return len(rec.snapshot()) == 2 })
	if got := rec.snapshot(); got[1] != "b:1000/60000" {
		t.Fatalf("閉じたときの onExit = %v", got)
	}
	before := calls()
	time.Sleep(2500 * time.Millisecond)     // 確認の間隔(1 秒)の2回分以上
	if after := calls(); after > before+1 { // 閉じた瞬間に送っていた1回までは許す
		t.Fatalf("プレイヤーを閉じた後も Web Interface を確認し続けている(%d 回 → %d 回)", before, after)
	}
}

// このアプリを介さず、プレイヤー自体のプレイリスト・「次を開く」などで別のファイルに変わったとき
// (Web Interface の filepath が、追っているものと違う値を返してきたとき)は、それまでのファイルを
// 直前の状態で確定させ、以降は(どのファイルか分からないので)追わない。化けた後の状態を
// 誤って進捗として流してもいけない。
func TestPlay_DetectsFileChangedInsidePlayer(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)

	var mu sync.Mutex
	paths := []string{`D:\v\a.mp4`, `D:\v\a.mp4`} // 3回目の応答から、別のファイルに化ける
	var pos int64
	web := NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		pos += 500
		p := `D:\v\other.mp4`
		if len(paths) > 0 {
			p = paths[0]
			paths = paths[1:]
		}
		body := `<p id="position">` + strconv.FormatInt(pos, 10) + `</p><p id="duration">60000</p><p id="filepath">` + p + `</p>`
		return fakeResponse(r, http.StatusOK, body), nil
	}))

	l := &Launcher{ExePath: exe, Web: web}
	var rec recorder
	var pmu sync.Mutex
	progressCount := 0
	onProgress := func(int64, int64) {
		pmu.Lock()
		progressCount++
		pmu.Unlock()
	}

	if err := l.Play(`D:\v\a.mp4`, 0, onProgress, rec.onExit("a")); err != nil {
		t.Fatal(err)
	}

	waitFor(t, 10*time.Second, func() bool { return len(rec.snapshot()) == 1 })
	// 1・2回目(D:\v\a.mp4、pos=500,1000)までの状態のまま確定し、3回目(別ファイル、pos=1500)は
	// 反映されていないはず。
	if got := rec.snapshot(); got[0] != "a:1000/60000" {
		t.Fatalf("見失ったときに、直前の状態で確定していない: %v", got)
	}
	pmu.Lock()
	n := progressCount
	pmu.Unlock()
	if n != 2 {
		t.Fatalf("化けた後の読み取りを進捗として流してはいけない: onProgress は %d 回呼ばれた(2回のはず)", n)
	}
}

func TestParseStatus_State(t *testing.T) {
	st, _ := ParseStatus(`<p id="state">0</p><p id="position">1</p><p id="duration">2</p>`)
	if st.State != 0 {
		t.Errorf("state=0 を読めていない: %+v", st)
	}
	st, _ = ParseStatus(`<p id="position">1</p><p id="duration">2</p>`)
	if st.State != StateUnknown {
		t.Errorf("state が無ければ StateUnknown のはず: %+v", st)
	}
}

func TestReachedEnd(t *testing.T) {
	const dur = 60_000
	cases := []struct {
		name             string
		st               Status
		lastPos, lastDur int64
		want             bool
	}{
		{"途中", Status{PositionMs: 30_000, DurationMs: dur, State: 2}, 29_000, dur, false},
		{"再生中のまま終わり際(まだ切らない)", Status{PositionMs: dur - 1, DurationMs: dur, State: 2}, 0, 0, false},
		{"一時停止で、長さの1ms手前(最終フレームに達していない)", Status{PositionMs: dur - 1, DurationMs: dur, State: 1}, 0, 0, false},
		{"実機の終端: 一時停止で位置が長さちょうど", Status{PositionMs: dur, DurationMs: dur, State: 1}, 0, 0, true},
		{"再生中でも位置が長さに達した", Status{PositionMs: dur, DurationMs: dur, State: 2}, 0, 0, true},
		{"state が取れなくても、位置が長さに達した", Status{PositionMs: dur, DurationMs: dur, State: StateUnknown}, 0, 0, true},
		{"一時停止だが、途中(ユーザーが止めただけ)", Status{PositionMs: 30_000, DurationMs: dur, State: 1}, 0, 0, false},
		{"停止して位置が 0 に戻ったが、直前は長さに達していた", Status{PositionMs: 0, DurationMs: dur, State: 0}, dur, dur, true},
		{"停止して位置が 0 に戻り、直前は終わり際(長さには未達)", Status{PositionMs: 0, DurationMs: dur, State: 0}, dur - 500, dur, false},
		{"途中で停止しただけ", Status{PositionMs: 0, DurationMs: dur, State: 0}, 10_000, dur, false},
		{"停止でも、それまで何も取れていない", Status{PositionMs: 0, DurationMs: dur, State: 0}, 0, 0, false},
	}
	for _, c := range cases {
		if got := reachedEnd(c.st, c.lastPos, c.lastDur); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// 実機(MPC-BE 1.9.1)の variables.html(最後まで再生し終えた直後)をそのまま読めて、終端と判定されること。
func TestParseStatus_RealMPCBEAtEnd(t *testing.T) {
	body := `<p id="file">a.mp4</p>
<p id="filepath">X:\Videos\2024\海辺の郵便屋\海辺の郵便屋 第06話 「手紙の行方」[1080p].mp4</p>
<p id="state">1</p>
<p id="statestring">一時停止</p>
<p id="position">1420016</p>
<p id="positionstring">00:23:40</p>
<p id="duration">1420016</p>
<p id="durationstring">00:23:40</p>`
	st, ok := ParseStatus(body)
	if !ok || st.State != 1 || st.PositionMs != 1420016 || st.DurationMs != 1420016 {
		t.Fatalf("got %+v %v", st, ok)
	}
	if !strings.HasSuffix(st.FilePath, `第06話 「手紙の行方」[1080p].mp4`) || !strings.HasPrefix(st.FilePath, `X:\Videos`) {
		t.Fatalf("filepath = %q", st.FilePath)
	}
	if !reachedEnd(st, 0, 0) {
		t.Error("終端で止まった状態は、終わりと判定されるはず")
	}
}

// 最後まで再生し終えたら、プレイヤーを閉じなくても、そのファイルが確定する。続けて Play すれば、
// (本体は生きたままなので)Web Interface 経由で次のファイルへ切り替わる。
func TestPlay_FinishesAtEndWithoutClosingPlayer(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)

	var mu sync.Mutex
	positions := []int64{55_000, 60_000} // 2回目で終端(長さちょうど)に達し、以降も同じ位置(=終端の状態が続く)
	var requested []string
	web := NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		requested = append(requested, r.URL.Path)
		if r.URL.Path != "/variables.html" {
			return fakeResponse(r, http.StatusOK, ""), nil
		}
		p := int64(60_000)
		if len(positions) > 0 {
			p = positions[0]
			positions = positions[1:]
		}
		body := `<p id="position">` + strconv.FormatInt(p, 10) + `</p><p id="duration">60000</p><p id="filepath">D:\v\a.mp4</p>`
		return fakeResponse(r, http.StatusOK, body), nil
	}))

	l := &Launcher{ExePath: exe, Web: web}
	var rec recorder
	if err := l.Play(`D:\v\a.mp4`, 0, nil, rec.onExit("a")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool { return len(rec.snapshot()) == 1 })
	if got := rec.snapshot(); got[0] != "a:60000/60000" {
		t.Fatalf("最後まで再生した時点で確定していない: %v", got)
	}

	// プレイヤーは開いたまま(本体のプロセスは生きている)なので、次は Web Interface 経由で開く。
	if err := l.Play(`D:\v\b.mp4`, 0, nil, rec.onExit("b")); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	sawBrowser := false
	for _, p := range requested {
		if p == "/browser.html" {
			sawBrowser = true
		}
	}
	mu.Unlock()
	if !sawBrowser {
		t.Fatal("次のファイルを、Web Interface(/browser.html)経由で開いていない")
	}
	if got := rec.snapshot(); len(got) != 1 {
		t.Fatalf("a の onExit が二重に呼ばれている: %v", got)
	}
}

// Web Interface 経由でファイルを開かせた直後、MPC-BE 側の反映が一瞬遅れて、まだ前のファイルの
// filepath を返しても(実機で観測した状況)、すぐには見失わず、追い付いてから正しく追跡し続けること。
func TestPlay_TolerateDelayedFilepathAfterSwitch(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)

	var mu sync.Mutex
	current := `D:\v\a.mp4`
	staleReads := 0 // 切り替え後、実際の filepath が追い付くまでの遅れ(この回数だけ、前のパスを返す)
	var pos int64
	web := NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/browser.html" {
			staleReads = 2 // 切り替え後、2回分は古いパスのまま(反映が遅れる想定。猶予の3回より少ない)
			return fakeResponse(r, http.StatusOK, ""), nil
		}
		reportPath := current
		if staleReads > 0 {
			reportPath = `D:\v\a.mp4` // まだ前のファイルを報告する
			staleReads--
		}
		pos += 500
		body := `<p id="position">` + strconv.FormatInt(pos, 10) + `</p><p id="duration">60000</p><p id="filepath">` + reportPath + `</p>`
		return fakeResponse(r, http.StatusOK, body), nil
	}))

	l := &Launcher{ExePath: exe, Web: web}
	var rec recorder
	if err := l.Play(`D:\v\a.mp4`, 0, nil, rec.onExit("a")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)

	mu.Lock()
	current = `D:\v\b.mp4`
	mu.Unlock()
	if err := l.Play(`D:\v\b.mp4`, 0, nil, rec.onExit("b")); err != nil {
		t.Fatal(err)
	}

	// 切り替え直後、しばらく filepath が古いままでも、b を見失って onExit してしまわないこと。
	time.Sleep(2500 * time.Millisecond)
	if got := rec.snapshot(); len(got) != 1 {
		t.Fatalf("猶予の間に b を見失ってはいけない: %v", got)
	}

	// filepath が追い付いた後は、通常どおり b の位置を記録できる。ここで切り替えて確定させ、
	// 0/0(未確認のまま終わった)ではないことを確認する。
	time.Sleep(2 * time.Second)
	if err := l.Play(`D:\v\c.mp4`, 0, nil, rec.onExit("c")); err != nil {
		t.Fatal(err)
	}
	if got := rec.snapshot(); len(got) != 2 || got[1] == "b:0/0" {
		t.Fatalf("b が正しく追跡されず確定した: %v", got)
	}
}

// 実機の MPC-BE(1.9.1)で確認した挙動: /browser.html?path=... の空白は %20 でなければならない。
// url.Values.Encode (url.QueryEscape) が使う "+" は、MPC-BE 側で空白に戻されず、ファイルが
// 見つからないまま(フォルダの一覧が返るだけで)開かれない。
func TestClient_OpenFile_EncodesSpaceAsPercent20(t *testing.T) {
	var gotURL string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		return fakeResponse(r, http.StatusOK, ""), nil
	})
	c := NewClientTransport("http://127.0.0.1:13579", rt)
	if err := c.OpenFile(context.Background(), `R:\a b\第01話 「決闘」.mp4`); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gotURL, "+") {
		t.Fatalf("空白が + のままになっている(MPC-BE が戻せない): %s", gotURL)
	}
	if !strings.Contains(gotURL, "a%20b") || !strings.Contains(gotURL, "%E8%A9%B1%20%E3%80%8C") {
		t.Fatalf("空白が %%20 になっていない: %s", gotURL)
	}
}

// isUnreachable: タイムアウトは「繋がらない」に含めない(サーバーが処理中の可能性があるため)。
// それ以外(接続できない・応答が変等)は「繋がらない」として扱う。
func TestIsUnreachable(t *testing.T) {
	if isUnreachable(nil) {
		t.Error("nil は false のはず")
	}
	if isUnreachable(context.DeadlineExceeded) {
		t.Error("素の DeadlineExceeded(net.Error を実装しない)は net.Error 判定に乗らず true 側になる想定だが、念のため明示")
	}
	// http.Client.Do が実際に返す形(*url.Error でラップされる)を模す。
	timeoutErr := &url.Error{Op: "Get", URL: "http://x", Err: context.DeadlineExceeded}
	if isUnreachable(timeoutErr) {
		t.Error("タイムアウトは false(フォールバックで実行ファイルを起動し直させない)のはず")
	}
	refusedErr := &url.Error{Op: "Get", URL: "http://x", Err: errors.New("connection refused")}
	if !isUnreachable(refusedErr) {
		t.Error("接続できない場合は true(フォールバックしてよい)のはず")
	}
	if !isUnreachable(errors.New("some other error")) {
		t.Error("その他のエラーも true 側で扱うはず")
	}
}

// Web Interface がタイムアウトしただけ(応答が遅い)のときは、実行ファイルを起動し直して
// もう一つ開かせようとしない(実機でのクラッシュを踏まえた安全策)。
func TestPlay_DoesNotRelaunchOnWebInterfaceTimeout(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)
	// 最初の1回(1本目の Play の疎通確認・ポーリング)は普通に応答するが、/browser.html だけ
	// タイムアウト(応答しない)ようにする。
	web := NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/browser.html" {
			return nil, context.DeadlineExceeded
		}
		return fakeResponse(r, http.StatusOK, `<p id="position">1000</p><p id="duration">60000</p><p id="filepath">D:\v\a.mp4</p>`), nil
	}))
	l := &Launcher{ExePath: exe, Web: web}
	if err := l.Play(`D:\v\a.mp4`, 0, nil, nil); err != nil {
		t.Fatalf("1本目: %v", err)
	}
	time.Sleep(200 * time.Millisecond)

	err := l.Play(`D:\v\b.mp4`, 0, nil, nil)
	if err == nil {
		t.Fatal("Web Interface がタイムアウトしたときは、エラーを返すはず(実行ファイルは起動し直さない)")
	}
}

// このアプリを介さず、プレイヤー自体の操作で別のファイルに切り替わっても、そのファイルを
// Resolve が知っていれば、保存されている位置へシークしてから追跡を続けること。
func TestPlay_ResumesKnownFileAfterManualSwitch(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用(このリポジトリの実行環境が Windows のため)")
	}
	exe := fakePlayerExe(t)

	var mu sync.Mutex
	current := `D:\v\a.mp4`
	var seekedTo []string
	web := NewClientTransport("http://127.0.0.1:13579", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/command.html" {
			seekedTo = append(seekedTo, r.URL.Query().Get("position"))
			return fakeResponse(r, http.StatusOK, ""), nil
		}
		body := `<p id="position">1000</p><p id="duration">60000</p><p id="filepath">` + current + `</p>`
		return fakeResponse(r, http.StatusOK, body), nil
	}))

	l := &Launcher{ExePath: exe, Web: web}
	var rec recorder
	resolveCalls := 0
	l.Resolve = func(path string) (int64, func(int64, int64), func(int64, int64), bool) {
		resolveCalls++
		if path != `D:\v\b.mp4` {
			return 0, nil, nil, false
		}
		return 30_000, nil, rec.onExit("b"), true // b は 30 秒まで見ていた想定
	}

	if err := l.Play(`D:\v\a.mp4`, 0, nil, rec.onExit("a")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond) // a の追跡が始まる猶予

	// このアプリを介さず(l.Play を呼ばずに)、プレイヤー側で b.mp4 に切り替わったことにする。
	mu.Lock()
	current = `D:\v\b.mp4`
	mu.Unlock()

	waitFor(t, 10*time.Second, func() bool { return resolveCalls > 0 })
	// a は、見失った時点の状態で確定しているはず。
	if got := rec.snapshot(); len(got) != 1 || !strings.HasPrefix(got[0], "a:") {
		t.Fatalf("a が確定していない: %v", got)
	}
	// 保存されていた b の位置(30 秒)へシークしているはず。
	mu.Lock()
	gotSeeks := append([]string(nil), seekedTo...)
	mu.Unlock()
	if len(gotSeeks) == 0 || gotSeeks[0] != "0:00:30:000" {
		t.Fatalf("b の保存位置へシークしていない: %v", gotSeeks)
	}

	// 引き続き b を追跡できていること(次に切り替えると、b の onExit が正しく呼ばれる)。
	if err := l.Play(`D:\v\c.mp4`, 0, nil, rec.onExit("c")); err != nil {
		t.Fatal(err)
	}
	if got := rec.snapshot(); len(got) != 2 || !strings.HasPrefix(got[1], "b:") {
		t.Fatalf("b の追跡が続いていない: %v", got)
	}
}
