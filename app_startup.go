package main

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Windows のスタートアップ登録(ログイン時の自動起動)と、トレイ起動・二重起動の防止。
//
//   - スタートアップ: HKCU の Run キーに「"<exe のパス>" --tray」を登録する。
//   - トレイ起動: 引数に --tray があるときだけ、ウィンドウを出さずにトレイに入れて起動する(main.go の StartHidden)。
//     手動で exe を起動したときは、いつも通りウィンドウが出る。
//   - 二重起動の防止: すでに起動している(トレイに隠れているときを含む)ときに、もう一度起動したら、
//     新しく立ち上げずに、既存のウィンドウを前面に出す。データフォルダごとに別々に防ぐ
//     (別のフォルダの exe・環境変数 MEXPLOID_DATA_DIR で分けたものは、同時に起動できる)。

const (
	// startupValueName は、Run キーの値の名前。
	startupValueName = "Mexploid"
	// trayArg は、ウィンドウを出さずにトレイへ入れて起動する引数。
	trayArg = "--tray"
)

// startupRegistry は、スタートアップ登録の読み書き(Windows では Run キー)。テストでは差し替える。
type startupRegistry interface {
	// Supported は、この OS で、スタートアップに登録できるか。
	Supported() bool
	// Get は登録されているコマンドを返す。登録が無ければ ok=false。
	Get(name string) (command string, ok bool, err error)
	Set(name, command string) error
	// Delete は登録を消す。もともと無くてもエラーにしない。
	Delete(name string) error
}

// StartupState は、スタートアップ登録の状態(設定画面に出す内容)。
type StartupState struct {
	// Supported は、この OS で、スタートアップに登録できるか(できなければ、設定画面に出さない)。
	Supported bool `json:"supported"`
	// Enabled は、スタートアップに登録されているか。
	Enabled bool `json:"enabled"`
	// NeedsUpdate は、登録されているが、いまの exe の場所や引数と違うとき
	// (フォルダを移動した・古い登録など)。登録し直すと直る。
	NeedsUpdate bool `json:"needsUpdate"`
}

// startupCommand は、スタートアップに登録するコマンド(パスは空白を含みうるので、引用符で囲む)。
func startupCommand(exe string) string {
	return `"` + exe + `" ` + trayArg
}

// parseStartupCommand は、登録されているコマンドから、exe のパスと引数を取り出す。
// 引用符で始まっていれば、閉じる引用符までがパス。そうでなければ、最初の空白までがパス。
func parseStartupCommand(command string) (exe string, args []string) {
	// 引数が無いときは、空の配列ではなく nil にそろえる。
	fields := func(s string) []string {
		if f := strings.Fields(s); len(f) > 0 {
			return f
		}
		return nil
	}
	c := strings.TrimSpace(command)
	if strings.HasPrefix(c, `"`) {
		if end := strings.Index(c[1:], `"`); end >= 0 {
			return c[1 : 1+end], fields(c[end+2:])
		}
		return strings.Trim(c, `"`), nil
	}
	f := fields(c)
	if len(f) == 0 {
		return "", nil
	}
	return f[0], f[1:]
}

// samePath は、Windows のパスとして同じか(大文字小文字・区切り・末尾の違いは無視する)。
func samePath(a, b string) bool {
	norm := func(p string) string { return strings.ToLower(filepath.Clean(strings.ReplaceAll(p, "/", `\`))) }
	return norm(a) == norm(b)
}

// startupNeedsUpdate は、登録されているコマンドが、いまの exe と --tray の組と違うか。
func startupNeedsUpdate(registered, exe string) bool {
	regExe, args := parseStartupCommand(registered)
	return !samePath(regExe, exe) || !hasTrayArg(args)
}

// hasTrayArg は、引数にトレイ起動の指定があるか。
func hasTrayArg(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return strings.EqualFold(a, trayArg) })
}

// singleInstanceID は、二重起動の防止に使う ID。データフォルダごとに変える(別のフォルダのものは別の
// インスタンスとして同時に動かせる)。パスの大文字小文字・区切りの違いは同じものとして扱う。
func singleInstanceID(dataDir string) string {
	p := strings.ToLower(filepath.Clean(strings.ReplaceAll(dataDir, "/", `\`)))
	sum := sha1.Sum([]byte(p))
	return "Mexploid-" + hex.EncodeToString(sum[:])[:16]
}

// ---- App ----

func (a *App) startupReg() startupRegistry {
	if a.startupRegistry != nil {
		return a.startupRegistry
	}
	return systemStartupRegistry{}
}

// currentExe は、いま動いている exe のパス。
func (a *App) currentExe() (string, error) {
	if a.exePath != nil {
		return a.exePath()
	}
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Clean(p), nil
}

// StartupState は、スタートアップ登録の状態を返す。
func (a *App) StartupState() (StartupState, error) {
	reg := a.startupReg()
	if !reg.Supported() {
		return StartupState{}, nil
	}
	st := StartupState{Supported: true}
	cmd, ok, err := reg.Get(startupValueName)
	if err != nil {
		return st, fmt.Errorf(a.tr("スタートアップの登録を読めません: %w", "Could not read the startup entry: %w"), err)
	}
	if !ok {
		return st, nil
	}
	st.Enabled = true
	// いまの exe のパスが取れないときは、違うとは言えないので、更新が要る扱いにはしない。
	if exe, err := a.currentExe(); err == nil {
		st.NeedsUpdate = startupNeedsUpdate(cmd, exe)
	}
	return st, nil
}

// SetStartup は、スタートアップへの登録・解除をする。登録するときは、いまの exe の場所で登録する
// (すでに登録済みでも、場所が古ければ、これで登録し直せる)。
func (a *App) SetStartup(enabled bool) error {
	reg := a.startupReg()
	if !reg.Supported() {
		return errors.New(a.tr("この OS では、スタートアップに登録できません", "Startup registration is not supported on this OS"))
	}
	if !enabled {
		return reg.Delete(startupValueName)
	}
	exe, err := a.currentExe()
	if err != nil {
		return fmt.Errorf(a.tr("実行ファイルの場所を取得できません: %w", "Could not get the executable path: %w"), err)
	}
	return reg.Set(startupValueName, startupCommand(exe))
}

// onSecondInstance は、すでに起動しているときに、もう一度 exe が起動されたときに呼ばれる
// (起動したほうは、これを知らせて終了する)。ウィンドウを前面に出す。
// スタートアップ(--tray)からの重複した起動のときは、ウィンドウを出さない。
func (a *App) onSecondInstance(args []string) {
	if hasTrayArg(args) || a.ctx == nil {
		return
	}
	wruntime.WindowUnminimise(a.ctx)
	wruntime.WindowShow(a.ctx)
}
