//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procWindowFromPoint          = user32.NewProc("WindowFromPoint")
	procGetAncestor              = user32.NewProc("GetAncestor")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetSystemMenu            = user32.NewProc("GetSystemMenu")
	procEnableMenuItem           = user32.NewProc("EnableMenuItem")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procIsZoomed                 = user32.NewProc("IsZoomed")
	procSendMessageW             = user32.NewProc("SendMessageW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
)

const (
	gaRoot          = 2      // GetAncestor: 最上位の親ウィンドウ
	tpmRightButton  = 0x0002 // 右ボタンでも項目を選べる
	tpmReturnCmd    = 0x0100 // 選ばれたコマンドを戻り値で返す(通知メッセージは送らない)
	mfByCommand     = 0x0000
	mfEnabled       = 0x0000
	mfGrayed        = 0x0001
	wmNull          = 0x0000
	wmInitMenu      = 0x0116
	wmInitMenuPopup = 0x0117
	wmSysCommand    = 0x0112
	wsPopup         = 0x80000000 // CreateWindowEx: 枠のないポップアップ(親なし)
	wsExToolWindow  = 0x00000080 // タスクバー・Alt+Tab に出さない
)

type point struct{ X, Y int32 }

// pack は POINT を、x64 の呼び出し規約どおり、1 つのレジスタ(下位 32 ビットが X、上位が Y)に詰める。
func (p point) pack() uintptr { return uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32 }

// showSystemMenu は、マウスカーソルの位置に、このアプリのウィンドウの標準のシステムメニュー
// (元に戻す・移動・サイズ変更・最小化・最大化・閉じる)を出し、選ばれたコマンドを実行する。
//
// フレームレスのウィンドウは、タイトルバーの右クリックを OS が処理しない(=メニューが出ない)ので、
// 画面側(タイトルバーの領域)の右クリックから、これを呼ぶ。カーソルの下にあるのがこのアプリの
// ウィンドウでなければ、何もしない。メニューが閉じるまで戻らない。
func showSystemMenu() error {
	// メニューの操作(メッセージループ)は、このスレッドで行われる。途中でスレッドが変わらないようにする。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var pt point
	if r, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return fmt.Errorf("get cursor position: %w", err)
	}

	hwnd := ownWindowAt(pt)
	if hwnd == 0 {
		return nil
	}

	menu, _, err := procGetSystemMenu.Call(hwnd, 0)
	if menu == 0 {
		return fmt.Errorf("get system menu: %w", err)
	}

	// 通常のタイトルバーのときと同じく、メニューを出す前に本体のウィンドウへ通知する。Sizer など、
	// この通知でシステムメニューに項目を足すツールが、これで動く(状態の設定より先に行う)。
	procSendMessageW.Call(hwnd, wmInitMenu, menu, 0)
	procSendMessageW.Call(hwnd, wmInitMenuPopup, menu, 1<<16) // 上位ワード=1: システムメニュー

	maximised, _, _ := procIsZoomed.Call(hwnd)
	for cmd, enabled := range systemMenuEnabled(maximised != 0) {
		flags := uintptr(mfByCommand | mfGrayed)
		if enabled {
			flags = uintptr(mfByCommand | mfEnabled)
		}
		procEnableMenuItem.Call(menu, cmd, flags)
	}

	// TrackPopupMenu の所有ウィンドウは、呼び出したスレッドのウィンドウでないと、「パラメータが正しくありません」で
	// 失敗する(Wails のウィンドウは、別の(UI)スレッドのもの)。そこで、このスレッド上に、見えない専用の
	// ウィンドウを作って所有者にし、選ばれたコマンドだけを、本体のウィンドウへ送る。
	owner, err := newMenuOwner()
	if err != nil {
		return err
	}
	defer procDestroyWindow.Call(owner)

	// メニューの外をクリックしたときに閉じるよう、先に所有者を前面にしておく。
	procSetForegroundWindow.Call(owner)

	chosen, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, owner, 0)
	// 何も選ばずに閉じたときも、メニューが確実に閉じるよう、空のメッセージを送っておく(TrackPopupMenu の作法)。
	procPostMessageW.Call(owner, wmNull, 0, 0)

	// 本体のウィンドウを前面に戻してから、コマンドを実行する。
	procSetForegroundWindow.Call(hwnd)
	if chosen != 0 {
		procPostMessageW.Call(hwnd, wmSysCommand, chosen, 0)
	}
	return nil
}

// newMenuOwner は、メニューの所有者にするための、見えない小さなウィンドウを、呼び出したスレッド上に作る。
// 独自のウィンドウクラスを登録しなくて済むよう、標準の "STATIC" クラスを使う。
func newMenuOwner() (uintptr, error) {
	class, err := syscall.UTF16PtrFromString("STATIC")
	if err != nil {
		return 0, err
	}
	h, _, cerr := procCreateWindowExW.Call(wsExToolWindow, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		return 0, fmt.Errorf("create menu window: %w", cerr)
	}
	return h, nil
}

// ownWindowAt は、pt(画面座標)にあるウィンドウが、このプロセスのものならその最上位ウィンドウを返す。
// 他のアプリのウィンドウなら 0。
func ownWindowAt(pt point) uintptr {
	child, _, _ := procWindowFromPoint.Call(pt.pack())
	if child == 0 {
		return 0
	}
	root, _, _ := procGetAncestor.Call(child, gaRoot)
	if root == 0 {
		return 0
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(root, uintptr(unsafe.Pointer(&pid)))
	if int(pid) != os.Getpid() {
		return 0
	}
	return root
}

const (
	wmNcRButtonDown = 0x00A4
	wmNcRButtonUp   = 0x00A5
)

// postNcRightClick は、カーソル位置のこのアプリのウィンドウへ、非クライアント領域(hit=ヒットテストの値。
// 最大化ボタンなら HTMAXBUTTON=9、境界なら HTLEFT=10 など)の右クリックを送る。
//
// フレームレスなので、ボタンや境界は画面側(WebView)で処理され、OS からは右クリックが見えない。
// Sizer のように、最大化ボタンや境界の右クリックを検知して独自のメニューを出すツールのために、
// 標準のウィンドウで起きるのと同じメッセージを、代わりに送る。
func postNcRightClick(hit int) error {
	var pt point
	if r, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return fmt.Errorf("get cursor position: %w", err)
	}
	hwnd := ownWindowAt(pt)
	if hwnd == 0 {
		return nil
	}
	lparam := uintptr(uint16(pt.X)) | uintptr(uint16(pt.Y))<<16 // 画面座標(下位=X, 上位=Y)
	procPostMessageW.Call(hwnd, wmNcRButtonDown, uintptr(hit), lparam)
	procPostMessageW.Call(hwnd, wmNcRButtonUp, uintptr(hit), lparam)
	return nil
}
