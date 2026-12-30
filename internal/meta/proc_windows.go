//go:build windows

package meta

import (
	"os/exec"
	"syscall"
)

// hideWindow は子プロセス(ffmpeg/ffprobe)のコンソールウィンドウが一瞬表示されるのを防ぐ。
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
