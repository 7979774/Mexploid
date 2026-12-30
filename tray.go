package main

import (
	_ "embed"
	"runtime"

	"github.com/energye/systray"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// アプリのアイコンをそのままタスクトレイのアイコンにも使う。
//
//go:embed build/windows/icon.ico
var trayIconData []byte

// startTray は、タスクトレイのアイコンを準備する。systray.Run はアプリの終了までブロックするので、
// 呼び出し側(App.startup)で別ゴルーチンにして呼ぶこと(Wails 本体のメッセージループとは別スレッドで動く)。
func (a *App) startTray() {
	// systray.Run は、トレイ用のウィンドウを作り、そのまま GetMessage でメッセージを待つ。Windows のウィンドウの
	// メッセージは、作った OS スレッドにしか届かないが、systray.Run はスレッドを固定しない。固定しないと、
	// ゴルーチンが別の OS スレッドへ移ったとき、クリックなどを受け取れなくなる(アイコンが反応しない)。
	// このゴルーチンは終了までトレイ専用なので、固定したまま戻さない。
	runtime.LockOSThread()
	systray.Run(a.onTrayReady, func() {})
}

// onTrayReady は、トレイのアイコン・メニュー(開く・終了)を用意する。
// 左クリックはメニューを出さずに直接ウィンドウを開き、右クリックだけメニューを出す
// (Windows のタスクトレイの一般的な挙動に合わせる)。
func (a *App) onTrayReady() {
	systray.SetIcon(trayIconData)
	systray.SetTooltip("Mexploid")

	show := systray.AddMenuItem("", "")
	show.Click(a.showFromTray)
	systray.AddSeparator()
	quit := systray.AddMenuItem("", "")
	quit.Click(a.quitFromTray)
	a.trayMu.Lock()
	a.trayShow, a.trayQuit = show, quit
	a.trayMu.Unlock()
	a.updateTrayLabels()

	systray.SetOnClick(func(menu systray.IMenu) { a.showFromTray() })
	systray.SetOnRClick(func(menu systray.IMenu) { _ = menu.ShowMenu() })
}

// updateTrayLabels は、トレイのメニューの文言を、いまの言語にする(トレイがまだ無ければ何もしない)。
func (a *App) updateTrayLabels() {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()
	if a.trayShow == nil {
		return
	}
	a.trayShow.SetTitle(a.tr("開く", "Open"))
	a.trayShow.SetTooltip(a.tr("ウィンドウを表示", "Show the window"))
	a.trayQuit.SetTitle(a.tr("終了", "Quit"))
	a.trayQuit.SetTooltip(a.tr("アプリを終了する", "Quit the app"))
}

// showFromTray は、トレイのアイコンの左クリック・「開く」から、閉じるボタンで隠れているウィンドウを
// 元に戻す。
func (a *App) showFromTray() {
	if a.ctx == nil {
		return
	}
	wruntime.WindowShow(a.ctx)
}

// quitFromTray は、トレイの「終了」から、今度こそアプリを終了する(閉じるボタン(×)は、これを
// 経由しないので、onBeforeClose がタスクトレイへ格納するだけに留める)。
func (a *App) quitFromTray() {
	a.quitting.Store(true)
	if a.ctx != nil {
		wruntime.Quit(a.ctx)
	}
}

// stopTray は、アプリの終了時にトレイのアイコンを片付ける。
func stopTray() { systray.Quit() }
