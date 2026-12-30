package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"mexploid/internal/db"
	"mexploid/internal/scan"
)

// ScanState はスキャンの状態(画面の再読み込み時にも取れるようにする)。
type ScanState struct {
	Running bool `json:"running"`
	Found   int  `json:"found"`
}

// ScanDone はスキャン完了の通知。
type ScanDone struct {
	Added        int      `json:"added"`
	Removed      int      `json:"removed"`
	Total        int      `json:"total"`
	Error        string   `json:"error"`
	MissingRoots []string `json:"missingRoots"`
	// Auto は、起動時または定期の自動スキャンだったとき(変更が無ければ、画面に通知を出さないため)。
	Auto bool `json:"auto"`
	// Periodic は、そのうち定期スキャンだったとき(エラーの通知を、続けて出しすぎないため)。
	Periodic bool `json:"periodic"`
}

// ---- 一覧・登録フォルダ ----

// Videos は全動画(視聴状態とメタデータ付き)を返す。
func (a *App) Videos() ([]db.Video, error) { return a.store.ListVideos() }

// Video は1件を返す(再生後・メタデータ更新後の差分更新用)。無ければ nil。
func (a *App) Video(path string) (*db.Video, error) { return a.store.GetVideo(path) }

// Roots は登録済みのスキャン対象フォルダを返す。
func (a *App) Roots() ([]string, error) { return a.store.RootFolders() }

// AddRoot はフォルダ選択ダイアログを開いて登録する。キャンセルなら空文字。登録後に再スキャンする。
func (a *App) AddRoot() (string, error) {
	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{Title: a.tr("動画をスキャンするフォルダを選択してください", "Choose a folder to scan for videos")})
	if err != nil {
		return "", fmt.Errorf(a.tr("フォルダを選べませんでした: %w", "Could not choose a folder: %w"), err)
	}
	if dir == "" {
		return "", nil
	}
	if err := a.store.AddRootFolder(dir); err != nil {
		return "", err
	}
	_ = a.Rescan() // 実行中なら無視する(終了後にもう一度スキャンできる)
	return dir, nil
}

// RemoveRoot は登録フォルダを外して再スキャンする。付けていた名前も消す。
func (a *App) RemoveRoot(path string) error {
	if err := a.store.RemoveRootFolder(path); err != nil {
		return err
	}
	// 名前が残っても表示には影響しないので、消せなくても外す操作は成功扱いにする(ログだけ残す)。
	if err := a.updateRootNames(func(m map[string]string) { delete(m, path) }); err != nil {
		a.logger.Printf("ライブラリ名を消せませんでした (%s): %v", path, err)
	}
	_ = a.Rescan()
	return nil
}

// RootNames は、登録フォルダに付けた名前({フルパス: 名前})を返す。名前を付けていないフォルダは含めない。
// 同名のフォルダを見分けるために、画面は、名前があればフォルダ名の代わりにそれを表示する。
func (a *App) RootNames() (map[string]string, error) {
	a.namesMu.Lock()
	defer a.namesMu.Unlock()
	return a.loadRootNames()
}

// SetRootName は、登録フォルダ path の名前を設定する。空文字(空白のみを含む)なら名前を外して、フォルダ名の表示に戻す。
func (a *App) SetRootName(path, name string) error {
	roots, err := a.store.RootFolders()
	if err != nil {
		return err
	}
	if !slices.Contains(roots, path) {
		return fmt.Errorf(a.tr("登録されていないフォルダです: %s", "This folder is not in the library: %s"), path)
	}
	name = strings.TrimSpace(name)
	return a.updateRootNames(func(m map[string]string) {
		if name == "" {
			delete(m, path)
		} else {
			m[path] = name
		}
	})
}

// loadRootNames は保存済みの名前を読む(呼び出し側で namesMu を取ること)。
// 保存内容が壊れていても、ライブラリの表示を止めないよう、空として扱ってログに残す。
func (a *App) loadRootNames() (map[string]string, error) {
	raw, _, err := a.store.GetSetting(keyRootNames)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	if raw == "" {
		return names, nil
	}
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		a.logger.Printf("ライブラリ名の設定を読めませんでした(無視します): %v", err)
		return map[string]string{}, nil
	}
	return names, nil
}

// updateRootNames は、名前の一覧を読み、change で書き換えて、保存する(読み書きの間は他の更新を止める)。
func (a *App) updateRootNames(change func(map[string]string)) error {
	a.namesMu.Lock()
	defer a.namesMu.Unlock()
	names, err := a.loadRootNames()
	if err != nil {
		return err
	}
	change(names)
	b, err := json.Marshal(names)
	if err != nil {
		return fmt.Errorf("encode library names: %w", err)
	}
	return a.store.SetSetting(keyRootNames, string(b))
}

// SetWatched は視聴済みを手動で切り替える。
func (a *App) SetWatched(path string, watched bool) error { return a.store.SetWatched(path, watched) }

// ---- スキャン ----

// Rescan は登録フォルダを再スキャンする(バックグラウンド。進捗と完了はイベントで通知)。
func (a *App) Rescan() error { return a.startScan(scanManual) }

func (a *App) startScan(kind scanKind) error {
	roots, err := a.store.RootFolders()
	if err != nil {
		return err
	}
	if len(roots) == 0 {
		return errors.New(a.tr("先に設定でスキャンするフォルダを追加してください", "Add a folder to scan in Settings first"))
	}
	if !a.scanning.CompareAndSwap(false, true) {
		return errors.New(a.tr("スキャン中です", "A scan is already running"))
	}
	go a.runScan(roots, kind)
	return nil
}

// FrontendReady は、画面がイベントの購読と最初の読み込みを終えたときに、フロントから呼ばれる(1回だけ動く)。
// 起動時の自動スキャンと、定期スキャンの確認は、ここから始める。画面の準備前に始めると、完了の通知を
// 取りこぼして、新しい動画が一覧に出ないため。
func (a *App) FrontendReady() {
	a.readyOnce.Do(func() {
		a.autoScanOnStartup()
		a.startScheduler()
	})
}

// autoScanOnStartup は、設定でオンなら(オフでも、時刻指定の取りこぼしがあれば)、登録フォルダがあるとき、
// バックグラウンドでスキャンする。
// 登録フォルダが無い・スキャン中などのエラーは、利用者に見せるものではないので、黙って何もしない。
func (a *App) autoScanOnStartup() {
	a.schedMu.Lock()
	last := a.lastFullScan
	a.schedMu.Unlock()
	if !shouldScanOnStartup(a.clock(), last, a.autoScanEnabled(), a.currentSchedule()) {
		return
	}
	_ = a.startScan(scanStartup)
}

func (a *App) autoScanEnabled() bool {
	v, _, _ := a.store.GetSetting(keyAutoScan)
	return v != "0"
}

// SetAutoScan は、起動時の自動スキャンのオン・オフを保存する。
func (a *App) SetAutoScan(enabled bool) error {
	v := "1"
	if !enabled {
		v = "0"
	}
	return a.store.SetSetting(keyAutoScan, v)
}

// FolderRefreshed は、フォルダの読み直し(開いたとき・ウィンドウに戻ったとき)の結果。
type FolderRefreshed struct {
	Dir     string `json:"dir"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Error   string `json:"error"`
}

// RefreshFolder は、フォルダ dir を読み直して、増えた動画・消えた動画を反映する(バックグラウンド。
// 結果は "folder:refreshed" イベントで届く)。フォルダを開いたときと、ウィンドウに戻ったときに、
// フロントから呼ぶ。全体のスキャン(数十秒)と違い、dir の直下を読むだけなので、軽い。
//
//   - dir が空文字のときは、登録フォルダのすべて(それぞれ直下だけ)を読み直す。
//   - 登録フォルダの外は、読み直さない(任意のフォルダを読ませないため)。
//   - 全体スキャン中は何もしない(そちらが反映する)。同じフォルダの読み直しが重なったら、後のものは捨てる。
//   - 読めないフォルダ(NAS の未接続など)は、何も更新せず、エラーで知らせる(全部消えたと誤解して削除しない)。
func (a *App) RefreshFolder(dir string) {
	if a.scanning.Load() {
		return
	}
	roots, err := a.store.RootFolders()
	if err != nil || len(roots) == 0 {
		return
	}
	targets := []string{dir}
	if dir == "" {
		targets = roots
	} else if !underAnyRoot(dir, roots) {
		a.logger.Printf("登録フォルダの外は読み直しません: %s", dir)
		return
	}
	go func() {
		defer a.recoverPanic("フォルダの読み直し")
		for _, d := range targets {
			a.refreshOne(d)
		}
	}()
}

func (a *App) refreshOne(dir string) {
	key := strings.ToLower(strings.TrimRight(dir, `\/`))
	if _, busy := a.refreshing.LoadOrStore(key, struct{}{}); busy {
		return
	}
	defer a.refreshing.Delete(key)
	if a.scanning.Load() {
		return
	}

	res := FolderRefreshed{Dir: dir}
	fail := func(msg string, err error) {
		a.logger.Printf("%s (%s): %v", msg, dir, err)
		res.Error = fmt.Sprintf("%s: %v", msg, err)
		a.emit("folder:refreshed", res)
	}

	opt := a.scanOptions()
	dr, err := scan.ScanDir(dir, opt)
	if err != nil {
		fail(a.tr("フォルダを読めませんでした", "Could not read the folder"), err)
		return
	}
	known, err := a.store.KnownSubdirs(dir)
	if err != nil {
		fail(a.tr("登録済みのフォルダを調べられませんでした", "Could not check the known folders"), err)
		return
	}

	// DB にまだ無い、新しいサブフォルダは、中身を再帰的に読む(新しいフォルダなので、通常は小さい)。
	// すでに登録済みのサブフォルダの中は、そのフォルダを開いたときに読み直す。
	present := make([]string, 0, len(dr.Subdirs))
	var extra []db.ScannedFile
	for _, sub := range dr.Subdirs {
		name := filepath.Base(sub)
		present = append(present, name)
		if _, ok := known[strings.ToLower(name)]; ok {
			continue
		}
		sr, err := scan.Scan(a.ctx, []string{sub}, opt, nil)
		if err != nil {
			fail(a.tr("新しいフォルダを読めませんでした", "Could not read a new folder"), err)
			return
		}
		extra = append(extra, toScannedFiles(sr.Files)...)
	}

	added, removed, err := a.store.ApplyDirScan(dir, toScannedFiles(dr.Files), extra, present)
	if err != nil {
		fail(a.tr("読み直した結果を保存できませんでした", "Could not save the refreshed folder"), err)
		return
	}
	res.Added, res.Removed = added, removed
	a.emit("folder:refreshed", res)
	if added > 0 {
		a.startProbe() // 新しい動画の長さ・解像度を取得する
	}
}

// underAnyRoot は、dir が、いずれかの登録フォルダ(または、その配下)かどうか。大文字小文字は区別しない。
func underAnyRoot(dir string, roots []string) bool {
	d := strings.ToLower(strings.TrimRight(dir, `\/`))
	for _, r := range roots {
		lr := strings.ToLower(strings.TrimRight(r, `\/`))
		if d == lr || strings.HasPrefix(d, lr+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// ScanState は現在のスキャン状態を返す。
func (a *App) ScanState() ScanState { return ScanState{Running: a.scanning.Load()} }

func (a *App) scanOptions() scan.Options {
	h, _, _ := a.store.GetSetting(keyIncludeHidden)
	n, _, _ := a.store.GetSetting(keyRespectNoMedia)
	return scan.Options{IncludeHidden: h == "1", RespectNoMedia: n != "0"} // .nomedia は既定で尊重する
}

func (a *App) runScan(roots []string, kind scanKind) {
	defer a.scanning.Store(false)
	finish := func(d ScanDone) {
		d.Auto = kind != scanManual
		d.Periodic = kind == scanPeriodic
		a.finishScan(d)
	}
	defer a.recoverPanic("スキャン", func() {
		finish(ScanDone{Error: a.tr("スキャン中に予期しないエラーが起きました。", "An unexpected error occurred while scanning.")})
	})

	a.emit("scan:state", ScanState{Running: true})
	res, err := scan.Scan(a.ctx, roots, a.scanOptions(), func(n int) {
		a.emit("scan:state", ScanState{Running: true, Found: n})
	})
	if err != nil {
		finish(ScanDone{Error: fmt.Sprintf(a.tr("スキャンに失敗しました: %v", "Scan failed: %v"), err)})
		return
	}
	// NAS 未接続などでルートに到達できないときは、DB を変更しない(全動画が消えたと誤解して削除しないため)。
	if len(res.MissingRoots) > 0 {
		finish(ScanDone{
			Error:        a.tr("アクセスできないフォルダがあるため、ライブラリは更新しませんでした。", "Some folders are not accessible, so the library was not updated."),
			MissingRoots: res.MissingRoots,
		})
		return
	}
	if res.SkippedDirs > 0 {
		// アクセス拒否などで読めなかったフォルダ(原因追跡用。利用者への通知はしない)。
		a.logger.Printf("スキャン: 読めなかったフォルダが %d 件ありました", res.SkippedDirs)
	}
	files := toScannedFiles(res.Files)
	added, removed, err := a.store.ApplyScan(files)
	if err != nil {
		a.logger.Printf("スキャン結果の保存に失敗: %v", err)
		finish(ScanDone{Error: fmt.Sprintf(a.tr("スキャン結果を保存できませんでした: %v", "Could not save the scan results: %v"), err)})
		return
	}
	a.recordFullScan(a.clock())
	finish(ScanDone{Added: added, Removed: removed, Total: len(files)})
	a.startProbe()
}

// toScannedFiles は、走査の結果を、DB に渡す形に変える。
func toScannedFiles(fs []scan.File) []db.ScannedFile {
	out := make([]db.ScannedFile, len(fs))
	for i, f := range fs {
		out[i] = db.ScannedFile{Path: f.Path, SizeBytes: f.SizeBytes, ModifiedAt: f.ModifiedAt}
	}
	return out
}

func (a *App) finishScan(d ScanDone) {
	if d.Error != "" {
		a.logger.Printf("スキャン: %s %v", d.Error, d.MissingRoots)
	}
	a.emit("scan:state", ScanState{Running: false})
	a.emit("scan:done", d)
}
