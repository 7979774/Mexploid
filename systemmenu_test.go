package main

import "testing"

func TestSystemMenuEnabled(t *testing.T) {
	// 標準のタイトルバーと同じ: 最大化中は「元に戻す」だけ、通常のときは「元に戻す」以外。
	normal := systemMenuEnabled(false)
	maxed := systemMenuEnabled(true)

	type want struct{ normal, maxed bool }
	for name, c := range map[string]struct {
		cmd uintptr
		want
	}{
		"元に戻す":  {scRestore, want{false, true}},
		"移動":    {scMove, want{true, false}},
		"サイズ変更": {scSize, want{true, false}},
		"最小化":   {scMinimize, want{true, true}},
		"最大化":   {scMaximize, want{true, false}},
		"閉じる":   {scClose, want{true, true}},
	} {
		if got, ok := normal[c.cmd]; !ok || got != c.want.normal {
			t.Errorf("%s(通常): got %v (ok=%v), want %v", name, got, ok, c.want.normal)
		}
		if got, ok := maxed[c.cmd]; !ok || got != c.want.maxed {
			t.Errorf("%s(最大化中): got %v (ok=%v), want %v", name, got, ok, c.want.maxed)
		}
	}
	if len(normal) != 6 || len(maxed) != 6 {
		t.Errorf("項目数 = %d / %d, want 6 / 6", len(normal), len(maxed))
	}
}

// SC_* の値は Win32 の定義と同じであること(値を打ち間違えると、別のコマンドが実行されてしまう)。
func TestSystemMenuCommandValues(t *testing.T) {
	for name, c := range map[string]struct{ got, want uintptr }{
		"SC_SIZE":     {scSize, 0xF000},
		"SC_MOVE":     {scMove, 0xF010},
		"SC_MINIMIZE": {scMinimize, 0xF020},
		"SC_MAXIMIZE": {scMaximize, 0xF030},
		"SC_CLOSE":    {scClose, 0xF060},
		"SC_RESTORE":  {scRestore, 0xF120},
	} {
		if c.got != c.want {
			t.Errorf("%s = %#x, want %#x", name, c.got, c.want)
		}
	}
}
