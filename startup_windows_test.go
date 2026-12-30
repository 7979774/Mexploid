//go:build windows

package main

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// 本物のレジストリ API で、読み・書き・消去ができること。本物の Run キーには触れず、使い捨てのキー
// (HKCU\Software\MexploidTest-<プロセス番号>)を作って使い、終わったら消す。
//
// 注意: Claude のデスクトップアプリ(MSIX)から実行したときは、レジストリの書き込みが、そのアプリ専用の
// コピーにしか入らない。ここが通っても、本物のレジストリで確かめたことにはならない(API の使い方の確認まで)。
func TestSystemStartupRegistry_RoundTrip(t *testing.T) {
	keyPath := fmt.Sprintf(`Software\MexploidTest-%d`, os.Getpid())
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, keyPath) })
	reg := systemStartupRegistry{keyPath: keyPath}

	if !reg.Supported() {
		t.Fatal("Windows なのに、登録できないことになっている")
	}
	// キーが無いときは、未登録として扱う(エラーにしない)。消去もエラーにしない。
	if _, ok, err := reg.Get("Mexploid"); err != nil || ok {
		t.Fatalf("キーが無いとき: ok=%v err=%v", ok, err)
	}
	if err := reg.Delete("Mexploid"); err != nil {
		t.Fatalf("キーが無いときの消去: %v", err)
	}

	cmd := `"D:\apps\Media Library\Mexploid.exe" --tray`
	if err := reg.Set("Mexploid", cmd); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := reg.Get("Mexploid"); err != nil || !ok || got != cmd {
		t.Fatalf("書いた値を読めない: got=%q ok=%v err=%v", got, ok, err)
	}
	// 上書きできる。
	cmd2 := `"E:\moved\Mexploid.exe" --tray`
	if err := reg.Set("Mexploid", cmd2); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := reg.Get("Mexploid"); got != cmd2 {
		t.Fatalf("上書き後: %q", got)
	}
	if err := reg.Delete("Mexploid"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := reg.Get("Mexploid"); err != nil || ok {
		t.Fatalf("消去後: ok=%v err=%v", ok, err)
	}
	// 値が無い(キーは有る)ときの消去も、エラーにしない。
	if err := reg.Delete("Mexploid"); err != nil {
		t.Fatalf("値が無いときの消去: %v", err)
	}
}
