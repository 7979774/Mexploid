package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"mexploid/internal/db"
	"mexploid/internal/player"
)

// roundTripperFunc は、実際の通信をせずに応答(またはエラー)を返す http.RoundTripper。
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// event は App が画面へ送ったイベント(テストで記録する)。
type event struct {
	name string
	data any
}

// newTestApp は一時フォルダを使う App を作る。イベントは channel に記録する。
func newTestApp(t *testing.T) (*App, chan event) {
	t.Helper()
	ch := make(chan event, 4096)
	a := &App{dataDir: filepath.Join(t.TempDir(), "Data"), ctx: context.Background()}
	a.emit = func(name string, data ...any) {
		var d any
		if len(data) > 0 {
			d = data[0]
		}
		select {
		case ch <- event{name, d}:
		default:
		}
	}
	if err := a.init(); err != nil {
		t.Fatalf("init: %v", err)
	}
	t.Cleanup(func() {
		// バックグラウンドのメタデータ取得が終わってから DB を閉じる(一時フォルダを片付けられるように)。
		for i := 0; i < 200 && (a.probing.Load() || a.scanning.Load()); i++ {
			time.Sleep(50 * time.Millisecond)
		}
		a.shutdown(context.Background())
	})
	return a, ch
}

// waitEvent は name のイベントが来るまで待つ(他のイベントは読み飛ばす)。
func waitEvent(t *testing.T, ch chan event, name string, timeout time.Duration) any {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case e := <-ch:
			if e.name == name {
				return e.data
			}
		case <-deadline:
			t.Fatalf("イベント %q が %v 以内に来ませんでした", name, timeout)
		}
	}
}

func requireTool(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s が PATH に無いためスキップ", name)
	}
	return p
}

func makeVideo(t *testing.T, ffmpeg, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi",
		"-i", "testsrc=size=320x180:rate=10:duration=1", "-pix_fmt", "yuv420p", "-y", path).CombinedOutput()
	if err != nil {
		t.Fatalf("テスト動画を作れません: %v: %s", err, out)
	}
}

func TestBackend_ScanProbeThumbnailAndSafety(t *testing.T) {
	ffmpeg := requireTool(t, "ffmpeg")
	requireTool(t, "ffprobe")

	a, ch := newTestApp(t)
	root := t.TempDir()
	v1 := filepath.Join(root, "2025", "作品A", "第1話.mp4")
	v2 := filepath.Join(root, "2025", "作品A", "第2話.mp4")
	makeVideo(t, ffmpeg, v1)
	makeVideo(t, ffmpeg, v2)
	if err := os.WriteFile(filepath.Join(root, "2025", "メモ.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1) フォルダが未登録のときは、DB を空にしないようエラーにする。
	if err := a.Rescan(); err == nil {
		t.Fatal("フォルダ未登録の Rescan はエラーのはず")
	}

	// 2) 登録してスキャン。
	if err := a.store.AddRootFolder(root); err != nil {
		t.Fatal(err)
	}
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	done := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
	if done.Error != "" || done.Added != 2 || done.Total != 2 {
		t.Fatalf("scan:done = %+v", done)
	}
	videos, _ := a.Videos()
	if len(videos) != 2 || videos[0].SizeBytes == 0 {
		t.Fatalf("Videos = %+v", videos)
	}

	// 3) メタデータ(ffprobe)がバックグラウンドで埋まる。
	deadline := time.Now().Add(30 * time.Second)
	for {
		n, _ := a.store.CountUnprobed()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("メタデータ取得が終わりません(未取得 %d 件)", n)
		}
		time.Sleep(100 * time.Millisecond)
	}
	got, _ := a.Video(v1)
	if got == nil || got.Width != 320 || got.Height != 180 || got.Fps != 10 || got.DurationMs < 900 || got.DurationMs > 1200 {
		t.Fatalf("メタデータ = %+v", got)
	}

	// 4) サムネイル配信: 登録済みの動画は JPEG、未登録や存在しないパスは 404。
	get := func(p string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		a.serveThumb(rec, httptest.NewRequest(http.MethodGet, "/thumb?p="+url.QueryEscape(p), nil))
		return rec
	}
	rec := get(v1)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("サムネイル: code=%d type=%q cache=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Cache-Control"))
	}
	if b := rec.Body.Bytes(); len(b) < 3 || b[0] != 0xFF || b[1] != 0xD8 {
		t.Fatal("JPEG ではない")
	}
	if c := get(filepath.Join(root, "2025", "メモ.txt")).Code; c != 404 {
		t.Fatalf("動画でないファイルは 404 のはず: %d", c)
	}
	if c := get(filepath.Join(root, "no-such.mp4")).Code; c != 404 {
		t.Fatalf("存在しないパスは 404 のはず: %d", c)
	}
	rec = httptest.NewRecorder()
	a.serveThumb(rec, httptest.NewRequest(http.MethodGet, "/other", nil))
	if rec.Code != 404 {
		t.Fatalf("/thumb 以外は 404 のはず: %d", rec.Code)
	}

	// 5) 動画を1つ消して再スキャン → 削除として反映される。
	if err := os.Remove(v2); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, a)
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	done = waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
	if done.Error != "" || done.Removed != 1 || done.Total != 1 {
		t.Fatalf("2回目 scan:done = %+v", done)
	}

	// 6) 到達できないルートがあるときは、ライブラリを更新しない(全動画が消えたと誤解して削除しない)。
	missing := filepath.Join(t.TempDir(), "unplugged-nas")
	if err := a.store.AddRootFolder(missing); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, a)
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	done = waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
	if done.Error == "" || len(done.MissingRoots) != 1 || done.MissingRoots[0] != missing {
		t.Fatalf("到達できないルートの scan:done = %+v", done)
	}
	if videos, _ = a.Videos(); len(videos) != 1 {
		t.Fatalf("到達できないルートがあるのに、ライブラリが変わった: %d 件", len(videos))
	}
}

// noEvent は、d の間に name のイベントが来ないことを確かめる。
func noEvent(t *testing.T, ch chan event, name string, d time.Duration) {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case e := <-ch:
			if e.name == name {
				t.Fatalf("来ないはずのイベント %q が来ました: %+v", name, e.data)
			}
		case <-deadline:
			return
		}
	}
}

func TestBackend_RefreshFolder(t *testing.T) {
	writeVideo := func(t *testing.T, p string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// root\a.mp4, root\Sub\b.mp4 で、全体スキャン済みの状態を作る。
	setup := func(t *testing.T) (*App, chan event, string) {
		a, ch := newTestApp(t)
		root := t.TempDir()
		writeVideo(t, filepath.Join(root, "a.mp4"))
		writeVideo(t, filepath.Join(root, "Sub", "b.mp4"))
		_ = a.store.AddRootFolder(root)
		if err := a.Rescan(); err != nil {
			t.Fatal(err)
		}
		waitEvent(t, ch, "scan:done", 30*time.Second)
		waitIdle(t, a)
		return a, ch, root
	}
	refresh := func(t *testing.T, a *App, ch chan event, dir string) FolderRefreshed {
		t.Helper()
		a.RefreshFolder(dir)
		return waitEvent(t, ch, "folder:refreshed", 30*time.Second).(FolderRefreshed)
	}
	count := func(a *App) int { v, _ := a.Videos(); return len(v) }

	t.Run("増えた動画・消えた動画が、そのフォルダの直下に反映される", func(t *testing.T) {
		a, ch, root := setup(t)
		writeVideo(t, filepath.Join(root, "new.mp4"))
		if err := os.Remove(filepath.Join(root, "a.mp4")); err != nil {
			t.Fatal(err)
		}
		r := refresh(t, a, ch, root)
		if r.Error != "" || r.Added != 1 || r.Removed != 1 {
			t.Fatalf("folder:refreshed = %+v", r)
		}
		if v, _ := a.Video(filepath.Join(root, "new.mp4")); v == nil {
			t.Fatal("新しい動画が登録されていない")
		}
		if v, _ := a.Video(filepath.Join(root, "a.mp4")); v != nil {
			t.Fatal("消えた動画が残っている")
		}
		if count(a) != 2 { // new.mp4 と Sub\b.mp4
			t.Fatalf("動画数 = %d", count(a))
		}
	})

	t.Run("既存のサブフォルダの中身には、触らない(そのフォルダを開いたときに読む)", func(t *testing.T) {
		a, ch, root := setup(t)
		writeVideo(t, filepath.Join(root, "Sub", "later.mp4")) // 上のフォルダを読み直しても、まだ出ない
		r := refresh(t, a, ch, root)
		if r.Added != 0 || r.Removed != 0 {
			t.Fatalf("folder:refreshed = %+v", r)
		}
		if v, _ := a.Video(filepath.Join(root, "Sub", "later.mp4")); v != nil {
			t.Fatal("サブフォルダの中まで読んでいる(軽い読み直しではなくなる)")
		}
		// そのフォルダを開いたら、出る。
		r = refresh(t, a, ch, filepath.Join(root, "Sub"))
		if r.Added != 1 {
			t.Fatalf("Sub の読み直し = %+v", r)
		}
	})

	t.Run("新しいサブフォルダは、中身まで再帰的に読む", func(t *testing.T) {
		a, ch, root := setup(t)
		writeVideo(t, filepath.Join(root, "Fresh", "n1.mp4"))
		writeVideo(t, filepath.Join(root, "Fresh", "deep", "n2.mp4"))
		r := refresh(t, a, ch, root)
		if r.Added != 2 || r.Removed != 0 {
			t.Fatalf("folder:refreshed = %+v", r)
		}
	})

	t.Run("サブフォルダごと消えたら、その配下をまとめて外す", func(t *testing.T) {
		a, ch, root := setup(t)
		if err := os.RemoveAll(filepath.Join(root, "Sub")); err != nil {
			t.Fatal(err)
		}
		r := refresh(t, a, ch, root)
		if r.Removed != 1 || count(a) != 1 {
			t.Fatalf("folder:refreshed = %+v, 動画数 = %d", r, count(a))
		}
	})

	t.Run("dir が空なら、登録フォルダのすべてを(直下だけ)読み直す", func(t *testing.T) {
		a, ch, root := setup(t)
		writeVideo(t, filepath.Join(root, "top.mp4"))
		r := refresh(t, a, ch, "")
		if r.Dir != root || r.Added != 1 {
			t.Fatalf("folder:refreshed = %+v", r)
		}
	})

	t.Run("未接続のフォルダは、何も更新せず、エラーで知らせる", func(t *testing.T) {
		a, ch, root := setup(t)
		// 登録フォルダの中の、存在しないパス(=未接続の NAS などを模す)
		gone := filepath.Join(root, "unplugged")
		r := refresh(t, a, ch, gone)
		if r.Error == "" || r.Added != 0 || r.Removed != 0 {
			t.Fatalf("folder:refreshed = %+v", r)
		}
		if count(a) != 2 {
			t.Fatalf("読めなかったのに、ライブラリが変わった: %d 件", count(a))
		}
	})

	t.Run("登録フォルダの外は、読み直さない", func(t *testing.T) {
		a, ch, _ := setup(t)
		outside := t.TempDir()
		writeVideo(t, filepath.Join(outside, "x.mp4"))
		a.RefreshFolder(outside)
		noEvent(t, ch, "folder:refreshed", 500*time.Millisecond)
		if count(a) != 2 {
			t.Fatalf("登録外のフォルダの動画が入った: %d 件", count(a))
		}
	})

	t.Run("全体スキャン中は、何もしない", func(t *testing.T) {
		a, ch, root := setup(t)
		writeVideo(t, filepath.Join(root, "during.mp4"))
		a.scanning.Store(true) // 全体スキャン中の印
		a.RefreshFolder(root)
		noEvent(t, ch, "folder:refreshed", 500*time.Millisecond)
		a.scanning.Store(false)
	})

	t.Run("大文字小文字が違っても、登録フォルダの配下と判定する", func(t *testing.T) {
		a, ch, root := setup(t)
		writeVideo(t, filepath.Join(root, "Sub", "case.mp4"))
		r := refresh(t, a, ch, strings.ToUpper(filepath.Join(root, "Sub")))
		if r.Error != "" {
			t.Fatalf("folder:refreshed = %+v", r)
		}
	})
}

func TestUnderAnyRoot(t *testing.T) {
	roots := []string{`D:\Videos`, `E:\nas\media\`}
	for dir, want := range map[string]bool{
		`D:\Videos`:         true,
		`d:\videos\2025\q2`: true,
		`D:\Videos\`:        true,
		`E:\NAS\media\a`:    true,
		`D:\VideosExtra`:    false, // 名前が前方一致するだけ
		`D:\Other`:          false,
		`C:\Users\someone`:  false,
		``:                  false,
	} {
		if got := underAnyRoot(dir, roots); got != want {
			t.Errorf("underAnyRoot(%q) = %v, want %v", dir, got, want)
		}
	}
}

func TestBackend_AutoScanOnStartup(t *testing.T) {
	// 中身が動画でなくても、拡張子で動画として登録される(ffmpeg が無くても動くテスト)。
	newLibrary := func(t *testing.T, n int) string {
		root := t.TempDir()
		for i := 0; i < n; i++ {
			if err := os.WriteFile(filepath.Join(root, "v"+string(rune('a'+i))+".mp4"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}

	t.Run("登録フォルダがあれば、画面の準備完了で、自動スキャンが1回だけ走る", func(t *testing.T) {
		a, ch := newTestApp(t)
		_ = a.store.AddRootFolder(newLibrary(t, 2))

		a.FrontendReady()
		done := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
		if !done.Auto || done.Error != "" || done.Added != 2 || done.Total != 2 {
			t.Fatalf("scan:done = %+v", done)
		}
		// 準備完了を、もう一度通知しても、スキャンし直さない。
		waitIdle(t, a)
		a.FrontendReady()
		noEvent(t, ch, "scan:done", 500*time.Millisecond)
		// 手動のスキャンは、Auto にならない。
		if err := a.Rescan(); err != nil {
			t.Fatal(err)
		}
		if manual := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone); manual.Auto {
			t.Fatalf("手動のスキャンなのに Auto=true: %+v", manual)
		}
	})

	t.Run("登録フォルダが無ければ、何もしない(エラーも出さない)", func(t *testing.T) {
		a, ch := newTestApp(t)
		a.FrontendReady()
		noEvent(t, ch, "scan:state", 500*time.Millisecond)
	})

	t.Run("設定でオフにすると、自動スキャンしない。オンに戻せる", func(t *testing.T) {
		a, ch := newTestApp(t)
		_ = a.store.AddRootFolder(newLibrary(t, 1))
		if s, _ := a.Settings(); !s.AutoScan {
			t.Fatal("既定はオンのはず")
		}
		if err := a.SetAutoScan(false); err != nil {
			t.Fatal(err)
		}
		if s, _ := a.Settings(); s.AutoScan {
			t.Fatal("オフにしたのに Settings.AutoScan=true")
		}
		a.autoScanOnStartup()
		noEvent(t, ch, "scan:state", 500*time.Millisecond)

		if err := a.SetAutoScan(true); err != nil {
			t.Fatal(err)
		}
		a.autoScanOnStartup()
		if d := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone); !d.Auto || d.Added != 1 {
			t.Fatalf("scan:done = %+v", d)
		}
	})

	t.Run("到達できないフォルダがあれば、ライブラリを更新せず、Auto つきのエラーで知らせる", func(t *testing.T) {
		a, ch := newTestApp(t)
		root := newLibrary(t, 1)
		_ = a.store.AddRootFolder(root)
		a.autoScanOnStartup()
		waitEvent(t, ch, "scan:done", 30*time.Second)
		waitIdle(t, a)

		missing := filepath.Join(t.TempDir(), "unplugged-nas")
		_ = a.store.AddRootFolder(missing)
		a.autoScanOnStartup()
		d := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
		if !d.Auto || d.Error == "" || len(d.MissingRoots) != 1 {
			t.Fatalf("scan:done = %+v", d)
		}
		if videos, _ := a.Videos(); len(videos) != 1 {
			t.Fatalf("ライブラリが変わった: %d 件", len(videos))
		}
	})
}

// 表示中の動画は、バックグラウンドの順番を待たずに、ProbeNow で先にメタデータが入る。
func TestBackend_ProbeNowPrioritizesVisibleVideos(t *testing.T) {
	ffmpeg := requireTool(t, "ffmpeg")
	requireTool(t, "ffprobe")

	a, ch := newTestApp(t)
	root := t.TempDir()
	v1 := filepath.Join(root, "a.mp4")
	makeVideo(t, ffmpeg, v1)
	_ = a.store.AddRootFolder(root)
	// スキャン後にバックグラウンドの取得が走り出さないよう、実行中の印を立てておく(=優先取得だけを試す)。
	a.probing.Store(true)
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, ch, "scan:done", 30*time.Second)
	if v, _ := a.Video(v1); v == nil || v.Probed || v.DurationMs != 0 {
		t.Fatalf("優先取得の前は未取得のはず: %+v", v)
	}

	a.ProbeNow([]string{v1, filepath.Join(root, "unknown.mp4")}) // 未登録の動画は無視される
	upd := waitEvent(t, ch, "meta:updates", 30*time.Second)
	list, ok := upd.([]db.Video)
	if !ok || len(list) != 1 || list[0].Path != v1 || list[0].DurationMs < 900 || !list[0].Probed {
		t.Fatalf("meta:updates = %+v", upd)
	}
	// 取得済みのものを、もう一度頼んでも何も起きない(イベントが増えない)。
	a.ProbeNow([]string{v1})
	select {
	case e := <-ch:
		if e.name == "meta:updates" {
			t.Fatalf("取得済みなのに再取得された: %+v", e)
		}
	case <-time.After(500 * time.Millisecond):
	}
	a.probing.Store(false)
}

func TestBackend_PlayFlowKeepsStateWhenNoWebInterface(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows 専用")
	}
	// 引数を無視してすぐ終了する既存の exe を、疑似プレイヤーとして使う(GUI を出さない)。
	whoami := filepath.Join(os.Getenv("SystemRoot"), "System32", "whoami.exe")
	if _, err := os.Stat(whoami); err != nil {
		t.Skip("whoami.exe が無いためスキップ")
	}

	a, ch := newTestApp(t)
	// Web Interface に「接続できない」状況を、実際のソケットを開かずに作る(テスト用 exe が
	// ローカルへ接続すると、セキュリティソフトの許可確認が毎回出るため)。
	web := player.NewClientTransport("http://127.0.0.1:13579", roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	}))
	a.launcher = &player.Launcher{ExePath: whoami, Web: web}
	root := t.TempDir()
	video := filepath.Join(root, "a.mp4")
	if err := os.WriteFile(video, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = a.store.AddRootFolder(root)
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)

	if err := a.Play(filepath.Join(root, "unknown.mp4")); err == nil {
		t.Fatal("未登録の動画の再生はエラーのはず")
	}
	if err := a.Play(video); err != nil {
		t.Fatalf("Play: %v", err)
	}
	waitEvent(t, ch, "playback:started", 5*time.Second)
	end := waitEvent(t, ch, "playback:ended", 15*time.Second).(PlaybackEvent)
	// Web Interface から位置が取れなかったので、視聴済みにも途中にもしない。
	// すぐ閉じただけなので、画面への通知(NoInfo)も出さない。
	if end.Watched || end.PositionMs != 0 || end.NoInfo {
		t.Fatalf("playback:ended = %+v", end)
	}
	v, _ := a.Video(video)
	if v == nil || v.Watched || v.LastPlayedAt == "" || v.LastPositionMs != 0 {
		t.Fatalf("再生後の DB = %+v", v)
	}

	// 手動で視聴済みにも、未視聴にも戻せる。
	if err := a.SetWatched(video, true); err != nil {
		t.Fatal(err)
	}
	if v, _ = a.Video(video); !v.Watched {
		t.Fatal("SetWatched(true) が効いていない")
	}
	if err := a.SetWatched(video, false); err != nil {
		t.Fatal(err)
	}
	if v, _ = a.Video(video); v.Watched {
		t.Fatal("SetWatched(false) が効いていない")
	}
}

// 再生中の位置保存を間引く判定(初回は必ず保存し、以降は progressSaveInterval に1回だけ)。
func TestShouldSaveProgress(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if !shouldSaveProgress(base, time.Time{}) {
		t.Error("初回(まだ保存していない)は、必ず保存するはず")
	}
	if shouldSaveProgress(base.Add(progressSaveInterval-time.Millisecond), base) {
		t.Error("間隔に満たなければ、保存しないはず")
	}
	if !shouldSaveProgress(base.Add(progressSaveInterval), base) {
		t.Error("間隔ちょうど・それ以上なら、保存するはず")
	}
}

// 再生終了時の保存と通知(視聴済みの判定・位置の丸め・取得失敗時の扱い)。
func TestBackend_OnPlaybackEnded(t *testing.T) {
	a, ch := newTestApp(t)
	root := t.TempDir()
	video := filepath.Join(root, "a.mp4")
	if err := os.WriteFile(video, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = a.store.AddRootFolder(root)
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)

	const dur = 1_000_000 // 1000 秒
	end := func(pos, d int64, elapsed time.Duration) PlaybackEvent {
		a.onPlaybackEnded(video, pos, d, elapsed)
		return waitEvent(t, ch, "playback:ended", 5*time.Second).(PlaybackEvent)
	}
	state := func() (watched bool, pos int64) {
		v, _ := a.Video(video)
		return v.Watched, v.LastPositionMs
	}

	// 途中で閉じた: 位置を保存する。
	if e := end(300_000, dur, time.Minute); e.Watched || e.PositionMs != 300_000 || e.NoInfo {
		t.Fatalf("途中: %+v", e)
	}
	if w, p := state(); w || p != 300_000 {
		t.Fatalf("途中の DB: watched=%v pos=%d", w, p)
	}

	// 位置が取れなかった(すぐ閉じた): 途中の位置も視聴状態も、そのまま。通知も出さない。
	if e := end(0, 0, 3*time.Second); e.Watched || e.NoInfo {
		t.Fatalf("すぐ閉じた: %+v", e)
	}
	if w, p := state(); w || p != 300_000 {
		t.Fatalf("すぐ閉じても状態は変わらないはず: watched=%v pos=%d", w, p)
	}

	// 位置が取れないまま長く起動していた(Web Interface が使えていない): 状態はそのままで、画面に知らせる。
	if e := end(0, 0, 30*time.Second); !e.NoInfo || e.Watched {
		t.Fatalf("長く起動: %+v", e)
	}
	if w, p := state(); w || p != 300_000 {
		t.Fatalf("取得失敗でも状態は変わらないはず: watched=%v pos=%d", w, p)
	}

	// 5 秒未満で閉じた(再開できない位置)は、0 に丸める(「途中」と表示されないように)。
	if e := end(4_000, dur, time.Minute); e.PositionMs != 0 {
		t.Fatalf("5 秒未満: %+v", e)
	}
	if _, p := state(); p != 0 {
		t.Fatalf("5 秒未満は 0 のはず: %d", p)
	}

	// 100%(位置が長さに達した)で閉じた: 視聴済みになる。位置は(サムネイル表示用に)そのまま保存する。
	if e := end(dur, dur, time.Minute); !e.Watched || e.PositionMs != dur {
		t.Fatalf("視聴済み: %+v", e)
	}
	if w, p := state(); !w || p != dur {
		t.Fatalf("視聴済みの DB: watched=%v pos=%d", w, p)
	}
}

// 100%(位置が長さに達している)なら最初から。それ以外(途中でやめた、手動で視聴済みにしただけ等)は
// 保存されている位置から再開する。
func TestResumePosition(t *testing.T) {
	if got := resumePosition(db.Video{LastPositionMs: 1_000_000, DurationMs: 1_000_000}); got != 0 {
		t.Errorf("100%%は 0(最初から)のはず: %d", got)
	}
	if got := resumePosition(db.Video{Watched: true, LastPositionMs: 90_000, DurationMs: 1_000_000}); got != 90_000 {
		t.Errorf("視聴済みでも、位置が長さ未満なら保存位置から再開するはず: %d", got)
	}
	if got := resumePosition(db.Video{LastPositionMs: 90_000, DurationMs: 1_000_000}); got != 90_000 {
		t.Errorf("途中は保存位置から再開するはず: %d", got)
	}
	if got := resumePosition(db.Video{LastPositionMs: 90_000, DurationMs: 0}); got != 90_000 {
		t.Errorf("長さ未取得のときは、長さに達したか判断できないので、保存位置のまま: %d", got)
	}
}

// resolveManualSwitch: ライブラリに登録されている動画なら、保存位置から追跡できる状態を返す。
// 登録されていない・パス違いなどでは、追跡できないと返す。
func TestResolveManualSwitch(t *testing.T) {
	a, ch := newTestApp(t)
	root := t.TempDir()
	video := filepath.Join(root, "a.mp4")
	if err := os.WriteFile(video, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = a.store.AddRootFolder(root)
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)
	if err := a.store.UpdatePlaybackResult(video, 30_000, false); err != nil {
		t.Fatal(err)
	}

	resumeMs, onProgress, onExit, tracked := a.resolveManualSwitch(video)
	if !tracked || resumeMs != 30_000 || onProgress == nil || onExit == nil {
		t.Fatalf("登録済みの動画は追跡できるはず: resumeMs=%d tracked=%v", resumeMs, tracked)
	}
	waitEvent(t, ch, "playback:started", 5*time.Second)

	if _, _, _, tracked := a.resolveManualSwitch(filepath.Join(root, "no-such.mp4")); tracked {
		t.Fatal("登録されていない動画は追跡できないはず")
	}
}

func TestBackend_SettingsAndViewSettings(t *testing.T) {
	a, _ := newTestApp(t)

	s, err := a.Settings()
	if err != nil || s.DataDir != a.dataDir {
		t.Fatalf("Settings = %+v err=%v", s, err)
	}
	// 既定: .nomedia は反映する、隠しファイルは含めない。
	if s.IncludeHidden || !s.RespectNoMedia {
		t.Fatalf("スキャン設定の既定値 = %+v", s)
	}
	// フォルダ未登録なので、内部の Rescan はエラーになる(無視される)が、設定の保存は成功する。
	if err := a.SetScanOptions(true, false); err != nil {
		t.Fatalf("SetScanOptions: %v", err)
	}
	if s, _ = a.Settings(); !s.IncludeHidden || s.RespectNoMedia {
		t.Fatalf("保存したスキャン設定が反映されていない: %+v", s)
	}

	if v, _ := a.ViewSettings(); v != "" {
		t.Fatalf("未保存の表示設定は空のはず: %q", v)
	}
	const js = `{"display":"files","layout":"grid"}`
	if err := a.SaveViewSettings(js); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.ViewSettings(); v != js {
		t.Fatalf("表示設定 = %q", v)
	}
}

func TestBackend_WebPort(t *testing.T) {
	a, _ := newTestApp(t)

	if s, _ := a.Settings(); s.WebPort != player.DefaultWebPort {
		t.Fatalf("既定のポート = %d", s.WebPort)
	}
	if err := a.SetWebPort(8080); err != nil {
		t.Fatalf("SetWebPort: %v", err)
	}
	if s, _ := a.Settings(); s.WebPort != 8080 {
		t.Fatalf("保存したポート = %d", s.WebPort)
	}
	// 範囲外は保存しない(保存済みの値のまま)。
	for _, p := range []int{0, 65536} {
		if err := a.SetWebPort(p); err == nil {
			t.Errorf("SetWebPort(%d) はエラーになるはず", p)
		}
	}
	if s, _ := a.Settings(); s.WebPort != 8080 {
		t.Fatalf("範囲外を指定した後のポート = %d", s.WebPort)
	}
	// DB に不正な値が入っていても、既定値で動く。
	_ = a.store.SetSetting(keyWebPort, "abc")
	if p := a.webPort(); p != player.DefaultWebPort {
		t.Fatalf("不正な保存値のときのポート = %d", p)
	}
}

func TestBackend_RootNames(t *testing.T) {
	a, _ := newTestApp(t)

	// 同名のフォルダを2つ登録する(別の親フォルダの下の "Anime")。
	r1 := filepath.Join(t.TempDir(), "Anime")
	r2 := filepath.Join(t.TempDir(), "Anime")
	for _, r := range []string{r1, r2} {
		if err := os.MkdirAll(r, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := a.store.AddRootFolder(r); err != nil {
			t.Fatal(err)
		}
	}
	waitIdle(t, a)

	names, err := a.RootNames()
	if err != nil || len(names) != 0 {
		t.Fatalf("未設定のはずが RootNames = %v err=%v", names, err)
	}

	// 前後の空白は取り除いて保存する。
	if err := a.SetRootName(r1, "  録画  "); err != nil {
		t.Fatalf("SetRootName: %v", err)
	}
	if err := a.SetRootName(r2, "アニメ"); err != nil {
		t.Fatalf("SetRootName: %v", err)
	}
	if names, _ = a.RootNames(); names[r1] != "録画" || names[r2] != "アニメ" || len(names) != 2 {
		t.Fatalf("保存した名前 = %v", names)
	}

	// 空白だけにすると名前を外す(フォルダ名の表示に戻る)。他のフォルダの名前は残る。
	if err := a.SetRootName(r2, "   "); err != nil {
		t.Fatal(err)
	}
	if names, _ = a.RootNames(); len(names) != 1 || names[r1] != "録画" {
		t.Fatalf("名前を外した後 = %v", names)
	}

	// 登録されていないフォルダには付けられない(任意のキーを溜めない)。
	if err := a.SetRootName(filepath.Join(t.TempDir(), "other"), "x"); err == nil {
		t.Fatal("未登録のフォルダに名前を付けられてしまった")
	}

	// 登録フォルダを外すと、その名前も消える。
	if err := a.RemoveRoot(r1); err != nil {
		t.Fatal(err)
	}
	waitIdle(t, a)
	if names, _ = a.RootNames(); len(names) != 0 {
		t.Fatalf("フォルダを外した後も名前が残っている: %v", names)
	}

	// 保存内容が壊れていても、エラーにせず空として扱う。
	if err := a.store.SetSetting(keyRootNames, "{壊れた"); err != nil {
		t.Fatal(err)
	}
	if names, err = a.RootNames(); err != nil || len(names) != 0 {
		t.Fatalf("壊れた設定の扱い: names=%v err=%v", names, err)
	}
}

func TestFindHelpers(t *testing.T) {
	if fileExists("") || fileExists(t.TempDir()) {
		t.Error("空文字やディレクトリは fileExists=false のはず")
	}
	f := filepath.Join(t.TempDir(), "x.exe")
	_ = os.WriteFile(f, nil, 0o644)
	if !fileExists(f) {
		t.Error("ファイルは fileExists=true のはず")
	}
	if got := findFirstExisting([]string{"", filepath.Join(t.TempDir(), "no"), f}); got != f {
		t.Errorf("findFirstExisting = %q", got)
	}
}

// onBeforeClose: タスクトレイの「終了」(quitting=true)からの close だけは、既定の終了を止めない。
// quitting=false の分岐は wruntime.WindowHide を呼ぶため(Wails のフロントエンドが無いテストでは
// 実行できない)、ここでは確認しない。
func TestOnBeforeCloseAllowsQuitFromTray(t *testing.T) {
	a := &App{}
	a.quitting.Store(true)
	if got := a.onBeforeClose(context.Background()); got {
		t.Errorf("トレイの「終了」では、既定の終了を止めない(false)はず: got %v", got)
	}
}

// waitIdle はスキャン・メタデータ取得が落ち着くまで待つ。
func waitIdle(t *testing.T, a *App) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if !a.scanning.Load() && !a.probing.Load() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("バックグラウンド処理が終わりません")
}
