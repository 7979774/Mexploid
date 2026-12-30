package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"mexploid/internal/meta"
	"mexploid/internal/player"
)

// Settings は設定画面に出す内容。
type Settings struct {
	PlayerPath string `json:"playerPath"`
	// WebPort は、MPC-BE の Web Interface のポート。
	WebPort        int    `json:"webPort"`
	FfmpegPath     string `json:"ffmpegPath"`
	FfprobePath    string `json:"ffprobePath"`
	IncludeHidden  bool   `json:"includeHidden"`
	RespectNoMedia bool   `json:"respectNoMedia"`
	AutoScan       bool   `json:"autoScan"`
	// ScanSchedule は、起動中の定期スキャンの設定。
	ScanSchedule ScanSchedule `json:"scanSchedule"`
	// Startup は、Windows のスタートアップへの登録の状態。
	Startup StartupState `json:"startup"`
	DataDir string       `json:"dataDir"`
	// Language は、画面の言語の設定値("auto" / "ja" / "en")。
	Language string `json:"language"`
}

// ---- 初期化 ----

func (a *App) initPlayer() {
	exe, _, _ := a.store.GetSetting(keyPlayerPath)
	if !fileExists(exe) {
		exe = findFirstExisting(playerCandidates())
		if exe != "" {
			if err := a.store.SetSetting(keyPlayerPath, exe); err != nil {
				a.logger.Printf("プレイヤーのパスを保存できません: %v", err)
			}
		}
	}
	a.launcher = &player.Launcher{ExePath: exe, Web: player.NewClient(a.webPort()), Resolve: a.resolveManualSwitch}
}

// webPort は、保存されている Web Interface のポート。未設定・不正な値なら既定値。
func (a *App) webPort() int {
	v, ok, err := a.store.GetSetting(keyWebPort)
	if err != nil {
		a.logger.Printf("Web Interface のポートを読めないため、既定の %d を使います: %v", player.DefaultWebPort, err)
		return player.DefaultWebPort
	}
	if !ok {
		return player.DefaultWebPort
	}
	p, err := strconv.Atoi(v)
	if err != nil || !player.ValidWebPort(p) {
		a.logger.Printf("保存されている Web Interface のポート %q が不正なため、既定の %d を使います", v, player.DefaultWebPort)
		return player.DefaultWebPort
	}
	return p
}

// SetWebPort は、MPC-BE の Web Interface のポートを保存し、すぐに接続先へ反映する(再生中でもよい)。
func (a *App) SetWebPort(port int) error {
	if !player.ValidWebPort(port) {
		return fmt.Errorf(a.tr("ポートは %d〜%d の数字で指定してください", "The port must be a number from %d to %d"), player.MinWebPort, player.MaxWebPort)
	}
	if err := a.store.SetSetting(keyWebPort, strconv.Itoa(port)); err != nil {
		return err
	}
	a.launcher.Web.SetPort(port)
	return nil
}

func (a *App) initTools() {
	ffmpeg, _, _ := a.store.GetSetting(keyFfmpegPath)
	ffprobe, _, _ := a.store.GetSetting(keyFfprobePath)
	if !fileExists(ffmpeg) {
		ffmpeg = findTool("ffmpeg")
	}
	if !fileExists(ffprobe) {
		ffprobe = findTool("ffprobe")
	}
	a.mu.Lock()
	a.ffprobePath = ffprobe
	a.mu.Unlock()
	a.thumbs = meta.NewThumbnailer(ffmpeg, filepath.Join(a.dataDir, "thumbs"), 3)
	if ffmpeg != "" {
		a.saveSettingOrLog(keyFfmpegPath, ffmpeg)
	}
	if ffprobe != "" {
		a.saveSettingOrLog(keyFfprobePath, ffprobe)
	}
}

// saveSettingOrLog は、失敗しても処理を続けてよい設定を保存する。失敗はログに残す。
func (a *App) saveSettingOrLog(key, value string) {
	if err := a.store.SetSetting(key, value); err != nil {
		a.logger.Printf("設定 %s を保存できませんでした: %v", key, err)
	}
}

// ---- 設定 ----

// Settings は設定画面の内容を返す。
func (a *App) Settings() (Settings, error) {
	playerPath, _, _ := a.store.GetSetting(keyPlayerPath)
	ffmpeg, _, _ := a.store.GetSetting(keyFfmpegPath)
	ffprobe, _, _ := a.store.GetSetting(keyFfprobePath)
	opt := a.scanOptions()
	// スタートアップの状態が読めなくても、設定画面は開けるようにする(その項目が「登録なし」に見えるだけ)。
	startup, err := a.StartupState()
	if err != nil {
		a.logger.Printf("%v", err)
	}
	return Settings{
		PlayerPath: playerPath, WebPort: a.webPort(), FfmpegPath: ffmpeg, FfprobePath: ffprobe,
		IncludeHidden: opt.IncludeHidden, RespectNoMedia: opt.RespectNoMedia, AutoScan: a.autoScanEnabled(),
		ScanSchedule: a.currentSchedule(), Startup: startup, DataDir: a.dataDir, Language: a.languageSetting(),
	}, nil
}

// PickPlayer はプレイヤーの実行ファイルを選ぶダイアログを開いて保存する。キャンセルなら空文字。
func (a *App) PickPlayer() (string, error) {
	p, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:   a.tr("MPC-BE の実行ファイル (mpc-be64.exe) を選択", "Choose the MPC-BE executable (mpc-be64.exe)"),
		Filters: []wruntime.FileFilter{{DisplayName: a.tr("実行ファイル (*.exe)", "Executable (*.exe)"), Pattern: "*.exe"}},
	})
	if err != nil || p == "" {
		return "", err
	}
	if err := a.store.SetSetting(keyPlayerPath, p); err != nil {
		return "", err
	}
	a.launcher.ExePath = p
	return p, nil
}

// PickFfmpeg は ffmpeg.exe を選ぶダイアログを開く。同じフォルダの ffprobe.exe もあわせて設定する。
func (a *App) PickFfmpeg() (string, error) {
	p, err := wruntime.OpenFileDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:   a.tr("ffmpeg.exe を選択(同じフォルダの ffprobe.exe も使います)", "Choose ffmpeg.exe (ffprobe.exe in the same folder is used too)"),
		Filters: []wruntime.FileFilter{{DisplayName: "ffmpeg (ffmpeg.exe)", Pattern: "ffmpeg.exe"}},
	})
	if err != nil || p == "" {
		return "", err
	}
	probe := filepath.Join(filepath.Dir(p), "ffprobe.exe")
	if err := a.store.SetSetting(keyFfmpegPath, p); err != nil {
		return "", err
	}
	a.thumbs.SetFfmpeg(p)
	if fileExists(probe) {
		a.saveSettingOrLog(keyFfprobePath, probe)
		a.mu.Lock()
		a.ffprobePath = probe
		a.mu.Unlock()
	}
	a.startProbe()
	return p, nil
}

// SetScanOptions は隠しファイル・.nomedia の扱いを保存して再スキャンする。
func (a *App) SetScanOptions(includeHidden, respectNoMedia bool) error {
	b2s := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	if err := a.store.SetSetting(keyIncludeHidden, b2s(includeHidden)); err != nil {
		return err
	}
	if err := a.store.SetSetting(keyRespectNoMedia, b2s(respectNoMedia)); err != nil {
		return err
	}
	_ = a.Rescan()
	return nil
}

// ViewSettings は表示設定(JSON 文字列)を返す。未保存なら空文字(フロント側が既定値を使う)。
func (a *App) ViewSettings() (string, error) {
	v, _, err := a.store.GetSetting(keyViewSettings)
	return v, err
}

// SaveViewSettings は表示設定(JSON 文字列)を保存する。
func (a *App) SaveViewSettings(json string) error { return a.store.SetSetting(keyViewSettings, json) }

// ---- 補助 ----

// fileExists は、p が存在するファイル(ディレクトリでない)のとき true。
func fileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// findFirstExisting は、候補の中で最初に存在するファイルを返す(無ければ空)。
func findFirstExisting(candidates []string) string {
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// playerCandidates は、MPC-BE の実行ファイルの、よくある場所。
func playerCandidates() []string {
	var out []string
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		out = append(out,
			filepath.Join(base, "MPC-BE x64", "mpc-be64.exe"),
			filepath.Join(base, "MPC-BE", "mpc-be64.exe"),
			filepath.Join(base, "MPC-BE", "mpc-be.exe"),
		)
	}
	return out
}

// findTool は ffmpeg / ffprobe を、PATH から、無ければ exe と同じフォルダから探す(見つからなければ空)。
func findTool(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return findFirstExisting([]string{filepath.Join(filepath.Dir(exe), name+".exe")})
	}
	return ""
}
