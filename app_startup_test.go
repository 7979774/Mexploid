package main

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestParseStartupCommand(t *testing.T) {
	tests := []struct {
		in       string
		wantExe  string
		wantArgs []string
	}{
		{`"D:\apps\Media Library\Mexploid.exe" --tray`, `D:\apps\Media Library\Mexploid.exe`, []string{"--tray"}},
		{`"D:\apps\Mexploid.exe"`, `D:\apps\Mexploid.exe`, nil},
		{`"D:\a\M.exe" --tray --x`, `D:\a\M.exe`, []string{"--tray", "--x"}},
		{`D:\apps\Mexploid.exe --tray`, `D:\apps\Mexploid.exe`, []string{"--tray"}}, // 引用符なし(他のツールが書いたもの)
		{`  "D:\a\M.exe"   --tray  `, `D:\a\M.exe`, []string{"--tray"}},
		{`"D:\a\M.exe`, `D:\a\M.exe`, nil}, // 閉じる引用符が無い(壊れた値)でも、落ちない
		{``, ``, nil},
	}
	for _, c := range tests {
		exe, args := parseStartupCommand(c.in)
		if exe != c.wantExe || !reflect.DeepEqual(args, c.wantArgs) {
			t.Errorf("%q → (%q, %v), want (%q, %v)", c.in, exe, args, c.wantExe, c.wantArgs)
		}
	}
}

func TestStartupCommandRoundTrip(t *testing.T) {
	exe := `D:\My Apps\Media Library\Mexploid.exe` // 空白を含むパス
	got, args := parseStartupCommand(startupCommand(exe))
	if got != exe || !hasTrayArg(args) {
		t.Fatalf("round trip: (%q, %v)", got, args)
	}
	if want := `"D:\My Apps\Media Library\Mexploid.exe" --tray`; startupCommand(exe) != want {
		t.Fatalf("command = %s", startupCommand(exe))
	}
}

func TestStartupNeedsUpdate(t *testing.T) {
	exe := `D:\apps\Mexploid.exe`
	tests := []struct {
		name       string
		registered string
		want       bool
	}{
		{"同じ場所・--tray つき", `"D:\apps\Mexploid.exe" --tray`, false},
		{"大文字小文字・区切りの違いは同じ場所", `"d:/APPS/mexploid.EXE" --tray`, false},
		{"フォルダを移動した", `"E:\moved\Mexploid.exe" --tray`, true},
		{"--tray が無い(古い登録)", `"D:\apps\Mexploid.exe"`, true},
		{"引用符なしでも、同じ場所・--tray つきなら、更新は要らない", `D:\apps\Mexploid.exe --tray`, false},
		{"空の値", ``, true},
	}
	for _, c := range tests {
		if got := startupNeedsUpdate(c.registered, exe); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestHasTrayArg(t *testing.T) {
	if !hasTrayArg([]string{"--tray"}) || !hasTrayArg([]string{"x", "--TRAY"}) {
		t.Fatal("--tray を見つけられない")
	}
	if hasTrayArg(nil) || hasTrayArg([]string{"--trayx", "tray", "-tray"}) {
		t.Fatal("--tray ではないものを見つけた")
	}
}

func TestSingleInstanceID(t *testing.T) {
	a := singleInstanceID(`D:\apps\Data`)
	if a != singleInstanceID(`d:/APPS/data/`) {
		t.Fatal("大文字小文字・区切り・末尾の違いは、同じデータフォルダのはず")
	}
	if a == singleInstanceID(`E:\other\Data`) {
		t.Fatal("別のデータフォルダなのに、同じ ID")
	}
	// Wails がミューテックス名・ウィンドウクラス名に使うので、英数字とハイフンだけにする。
	if !regexp.MustCompile(`^Mexploid-[0-9a-f]{16}$`).MatchString(a) {
		t.Fatalf("ID の形式: %q", a)
	}
}

// fakeStartupRegistry は、レジストリの代わりに、メモリに保存する。
type fakeStartupRegistry struct {
	unsupported bool
	values      map[string]string
	getErr      error
	setErr      error
}

func (f *fakeStartupRegistry) Supported() bool { return !f.unsupported }

func (f *fakeStartupRegistry) Get(name string) (string, bool, error) {
	if f.getErr != nil {
		return "", false, f.getErr
	}
	v, ok := f.values[name]
	return v, ok, nil
}

func (f *fakeStartupRegistry) Set(name, command string) error {
	if f.setErr != nil {
		return f.setErr
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[name] = command
	return nil
}

func (f *fakeStartupRegistry) Delete(name string) error {
	delete(f.values, name)
	return nil
}

func newStartupTestApp(t *testing.T, exe string) (*App, *fakeStartupRegistry) {
	t.Helper()
	a, _ := newTestApp(t)
	reg := &fakeStartupRegistry{}
	a.startupRegistry = reg
	a.exePath = func() (string, error) { return exe, nil }
	return a, reg
}

func TestBackend_Startup(t *testing.T) {
	exe := `D:\apps\Media Library\Mexploid.exe`

	t.Run("既定は、未登録", func(t *testing.T) {
		a, _ := newStartupTestApp(t, exe)
		st, err := a.StartupState()
		if err != nil || st != (StartupState{Supported: true}) {
			t.Fatalf("state = %+v err=%v", st, err)
		}
	})

	t.Run("登録すると、いまの exe を --tray つきで、引用符で囲んで保存する", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		if err := a.SetStartup(true); err != nil {
			t.Fatal(err)
		}
		if got, want := reg.values[startupValueName], `"D:\apps\Media Library\Mexploid.exe" --tray`; got != want {
			t.Fatalf("登録されたコマンド = %q, want %q", got, want)
		}
		if st, _ := a.StartupState(); st != (StartupState{Supported: true, Enabled: true}) {
			t.Fatalf("state = %+v", st)
		}
	})

	t.Run("解除すると、登録が消える。未登録のまま解除してもエラーにならない", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		_ = a.SetStartup(true)
		if err := a.SetStartup(false); err != nil {
			t.Fatal(err)
		}
		if _, ok := reg.values[startupValueName]; ok {
			t.Fatal("解除したのに、登録が残っている")
		}
		if err := a.SetStartup(false); err != nil {
			t.Fatalf("未登録での解除: %v", err)
		}
		if st, _ := a.StartupState(); st.Enabled {
			t.Fatalf("state = %+v", st)
		}
	})

	t.Run("フォルダを移動すると、更新が必要と分かり、登録し直すと直る", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		_ = a.SetStartup(true)
		a.exePath = func() (string, error) { return `E:\moved\Mexploid.exe`, nil }
		if st, _ := a.StartupState(); !st.Enabled || !st.NeedsUpdate {
			t.Fatalf("移動後: %+v", st)
		}
		if err := a.SetStartup(true); err != nil {
			t.Fatal(err)
		}
		if reg.values[startupValueName] != `"E:\moved\Mexploid.exe" --tray` {
			t.Fatalf("登録し直した後: %q", reg.values[startupValueName])
		}
		if st, _ := a.StartupState(); st.NeedsUpdate {
			t.Fatalf("登録し直した後も、更新が必要のまま: %+v", st)
		}
	})

	t.Run("--tray の無い古い登録も、更新が必要", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		reg.values = map[string]string{startupValueName: `"` + exe + `"`}
		if st, _ := a.StartupState(); !st.NeedsUpdate {
			t.Fatalf("state = %+v", st)
		}
	})

	t.Run("この OS で登録できないなら、状態は何も無く、登録しようとするとエラー", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		reg.unsupported = true
		if st, err := a.StartupState(); err != nil || st != (StartupState{}) {
			t.Fatalf("state = %+v err=%v", st, err)
		}
		if err := a.SetStartup(true); err == nil {
			t.Fatal("登録できないのに、成功した")
		}
	})

	t.Run("レジストリを読めなくても、設定画面(Settings)は開ける。登録済みとは見せない", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		reg.getErr = errors.New("アクセスが拒否されました")
		if _, err := a.StartupState(); err == nil {
			t.Fatal("読めないのに、エラーにならなかった")
		}
		s, err := a.Settings()
		if err != nil || !s.Startup.Supported || s.Startup.Enabled {
			t.Fatalf("Settings.Startup = %+v err=%v", s.Startup, err)
		}
	})

	t.Run("書き込みに失敗したら、エラーを返す", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		reg.setErr = errors.New("書き込めません")
		if err := a.SetStartup(true); err == nil || !strings.Contains(err.Error(), "書き込めません") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("exe の場所が取れないとき、登録はエラー。状態は「更新が必要」とは言わない", func(t *testing.T) {
		a, reg := newStartupTestApp(t, exe)
		_ = a.SetStartup(true)
		a.exePath = func() (string, error) { return "", errors.New("取得できません") }
		if err := a.SetStartup(true); err == nil {
			t.Fatal("exe の場所が取れないのに、登録できてしまった")
		}
		if st, _ := a.StartupState(); !st.Enabled || st.NeedsUpdate {
			t.Fatalf("state = %+v", st)
		}
		if reg.values[startupValueName] == "" {
			t.Fatal("失敗した登録で、元の登録が消えた")
		}
	})

	t.Run("Settings にスタートアップの状態が入る", func(t *testing.T) {
		a, _ := newStartupTestApp(t, exe)
		_ = a.SetStartup(true)
		if s, _ := a.Settings(); s.Startup != (StartupState{Supported: true, Enabled: true}) {
			t.Fatalf("Settings.Startup = %+v", s.Startup)
		}
	})
}

func TestBackend_OnSecondInstanceIgnoresTrayLaunch(t *testing.T) {
	a, _ := newTestApp(t)
	// ctx が無い(画面の準備前)ときや、--tray の重複起動では、何もしない(落ちない)。
	a.ctx = nil
	a.onSecondInstance(nil)
	a.onSecondInstance([]string{"--tray"})
}
