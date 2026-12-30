//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// revealInExplorer はエクスプローラーで path を選択した状態で開く。
// explorer は /select,"パス" を1つの引数として解釈するので、コマンドラインを直接組み立てる。
// explorer.exe は成功しても終了コード 1 を返すことがあるため、Run のエラーは無視する。
func revealInExplorer(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	_ = cmd.Run()
	return nil
}
