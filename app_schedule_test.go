package main

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

// at は UTC の日時を作る。曜日は t.Fatalf で確かめる(2026-11-02 は月曜)。
func at(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.UTC)
}

func TestFixtureDatesAreWeekdaysWeExpect(t *testing.T) {
	if got := at(2026, 11, 2, 0, 0).Weekday(); got != time.Monday {
		t.Fatalf("2026-11-02 は月曜のはず: %v", got)
	}
}

func TestNormalizeSchedule(t *testing.T) {
	t.Run("既定: 行わない・間隔は 60 分・時刻の行は空", func(t *testing.T) {
		got := normalizeSchedule(ScanSchedule{})
		want := ScanSchedule{Mode: "off", IntervalMinutes: 60, Times: []ScanScheduleEntry{}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("方式が不明なら行わない。interval と times は通る", func(t *testing.T) {
		for in, want := range map[string]string{"": "off", "x": "off", "off": "off", "interval": "interval", "times": "times"} {
			if got := normalizeSchedule(ScanSchedule{Mode: in}).Mode; got != want {
				t.Errorf("%q → %q, want %q", in, got, want)
			}
		}
	})
	t.Run("間隔は 5〜1440 に丸める(1〜4 分は 5 分)", func(t *testing.T) {
		for in, want := range map[int]int{-1: 60, 0: 60, 1: 5, 4: 5, 5: 5, 59: 59, 1440: 1440, 1441: 1440, 99999: 1440} {
			if got := normalizeSchedule(ScanSchedule{IntervalMinutes: in}).IntervalMinutes; got != want {
				t.Errorf("%d → %d, want %d", in, got, want)
			}
		}
	})
	t.Run("時刻の行: 形式の違う時刻・曜日が空の行は捨て、曜日は重複を除いて並べ、時刻は HH:MM にそろえる", func(t *testing.T) {
		got := normalizeSchedule(ScanSchedule{Mode: "times", Times: []ScanScheduleEntry{
			{Days: []int{3, 1, 1, 9, -1}, Time: "3:05"},
			{Days: []int{}, Time: "04:00"},     // 曜日が空
			{Days: []int{2}, Time: "24:00"},    // 範囲外
			{Days: []int{2}, Time: "12:60"},    // 範囲外
			{Days: []int{2}, Time: "あ"},        // 形式違い
			{Days: []int{0, 6}, Time: "23:59"}, // 通る
		}})
		want := []ScanScheduleEntry{{Days: []int{1, 3}, Time: "03:05"}, {Days: []int{0, 6}, Time: "23:59"}}
		if !reflect.DeepEqual(got.Times, want) {
			t.Fatalf("got %+v", got.Times)
		}
	})
	t.Run("行数は 20 まで", func(t *testing.T) {
		var in []ScanScheduleEntry
		for i := 0; i < 30; i++ {
			in = append(in, ScanScheduleEntry{Days: []int{1}, Time: "01:00"})
		}
		if n := len(normalizeSchedule(ScanSchedule{Times: in}).Times); n != 20 {
			t.Fatalf("n = %d", n)
		}
	})
}

func TestLastScheduled(t *testing.T) {
	// 月・水の 03:00 と、毎日 12:00。
	entries := []ScanScheduleEntry{
		{Days: []int{1, 3}, Time: "03:00"},
		{Days: []int{0, 1, 2, 3, 4, 5, 6}, Time: "12:00"},
	}
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"月曜 03:30 → 同じ日の 03:00", at(2026, 11, 2, 3, 30), at(2026, 11, 2, 3, 0)},
		{"ちょうど 03:00 → 03:00 を含む", at(2026, 11, 2, 3, 0), at(2026, 11, 2, 3, 0)},
		{"月曜 02:59 → 前の日(日曜)の 12:00", at(2026, 11, 2, 2, 59), at(2026, 11, 1, 12, 0)},
		{"月曜 13:00 → 同じ日の 12:00", at(2026, 11, 2, 13, 0), at(2026, 11, 2, 12, 0)},
		{"火曜 01:00 → 月曜の 12:00", at(2026, 11, 3, 1, 0), at(2026, 11, 2, 12, 0)},
	}
	for _, c := range tests {
		got, ok := lastScheduled(entries, c.now)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%s: got %v ok=%v, want %v", c.name, got, ok, c.want)
		}
	}

	t.Run("週に1度の行は、7日前までさかのぼる", func(t *testing.T) {
		weekly := []ScanScheduleEntry{{Days: []int{1}, Time: "03:00"}} // 月曜 03:00 だけ
		got, ok := lastScheduled(weekly, at(2026, 11, 2, 2, 0))        // 月曜 02:00 → 先週の月曜 03:00
		if !ok || !got.Equal(at(2026, 10, 26, 3, 0)) {
			t.Fatalf("got %v ok=%v", got, ok)
		}
	})
	t.Run("行が無ければ ok=false", func(t *testing.T) {
		if _, ok := lastScheduled(nil, at(2026, 11, 2, 3, 0)); ok {
			t.Fatal("ok=true")
		}
	})
}

func TestShouldScanOnStartup(t *testing.T) {
	now := at(2026, 11, 2, 10, 0) // 月曜 10:00
	off := ScanSchedule{Mode: "off"}
	times := ScanSchedule{Mode: "times", Times: []ScanScheduleEntry{{Days: []int{1}, Time: "03:00"}}} // 月曜 03:00

	tests := []struct {
		name string
		last time.Time
		auto bool
		s    ScanSchedule
		want bool
	}{
		{"起動時のスキャンがオンなら、毎回する(前回が直前でも)", now.Add(-time.Minute), true, off, true},
		{"オンなら、時刻指定でも、取りこぼしが無くても、する", at(2026, 11, 2, 3, 30), true, times, true},
		{"オンなら、前回のスキャンが無くても、する", time.Time{}, true, off, true},
		{"オフで、定期スキャンも行わないなら、しない", now.Add(-48 * time.Hour), false, off, false},
		{"オフで、間隔指定なら、しない(起動時に補うのは時刻指定だけ)", now.Add(-48 * time.Hour), false, ScanSchedule{Mode: "interval", IntervalMinutes: 60}, false},
		{"オフでも、時刻指定で、前回より後に指定時刻を過ぎていれば、補う", at(2026, 11, 2, 2, 0), false, times, true},
		{"オフで、時刻指定でも、前回が指定時刻の後なら、しない", at(2026, 11, 2, 3, 30), false, times, false},
		{"オフで、時刻指定で、前回のスキャンが無ければ、補う", time.Time{}, false, times, true},
	}
	for _, c := range tests {
		if got := shouldScanOnStartup(now, c.last, c.auto, c.s); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestScheduledScanDue(t *testing.T) {
	since := at(2026, 11, 2, 10, 0)
	interval := ScanSchedule{Mode: "interval", IntervalMinutes: 30}
	times := ScanSchedule{Mode: "times", Times: []ScanScheduleEntry{{Days: []int{1}, Time: "12:00"}}} // 月曜 12:00

	tests := []struct {
		name string
		s    ScanSchedule
		now  time.Time
		want bool
	}{
		{"行わない", ScanSchedule{Mode: "off"}, at(2026, 11, 9, 0, 0), false},
		{"間隔指定: 満たなければ、まだ", interval, since.Add(29 * time.Minute), false},
		{"間隔指定: ちょうどで、する", interval, since.Add(30 * time.Minute), true},
		{"間隔指定: 過ぎていれば、する", interval, since.Add(2 * time.Hour), true},
		{"時刻指定: 指定時刻の前は、まだ", times, at(2026, 11, 2, 11, 59), false},
		{"時刻指定: 指定時刻になれば、する", times, at(2026, 11, 2, 12, 0), true},
		{"時刻指定: 指定時刻を過ぎていれば、する(スリープ明けなど)", times, at(2026, 11, 2, 18, 0), true},
		{"時刻指定: 翌日(火曜)でも、since(月曜 10:00)の後に月曜 12:00 を過ぎていて未実行なら、する", times, at(2026, 11, 3, 12, 0), true},
	}
	for _, c := range tests {
		if got := scheduledScanDue(c.s, c.now, since); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	t.Run("時刻指定: since が指定時刻より後なら、同じ時刻では二度としない", func(t *testing.T) {
		if scheduledScanDue(times, at(2026, 11, 2, 13, 0), at(2026, 11, 2, 12, 5)) {
			t.Fatal("since 以降に指定時刻を過ぎていないのに、true")
		}
	})
}

// fakeClock は、テストで進められる時計。
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) set(t time.Time) {
	c.mu.Lock()
	c.t = t
	c.mu.Unlock()
}

func newScheduleTestApp(t *testing.T, start time.Time) (*App, chan event, *fakeClock) {
	t.Helper()
	a, ch := newTestApp(t)
	clk := &fakeClock{t: start}
	a.nowFn = clk.now
	return a, ch, clk
}

// 中身が動画でなくても、拡張子で動画として登録される(ffmpeg が無くても動くテスト)。
func newLibraryDir(t *testing.T, n int) string {
	t.Helper()
	root := t.TempDir()
	for i := 0; i < n; i++ {
		if err := os.WriteFile(filepath.Join(root, "v"+string(rune('a'+i))+".mp4"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestBackend_ScanScheduleSettings(t *testing.T) {
	a, _ := newTestApp(t)

	s, err := a.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if s.ScanSchedule.Mode != "off" || s.ScanSchedule.IntervalMinutes != 60 {
		t.Fatalf("既定値: %+v", s)
	}

	in := ScanSchedule{Mode: "times", IntervalMinutes: 2, Times: []ScanScheduleEntry{{Days: []int{6, 0, 6}, Time: "4:30"}, {Days: nil, Time: "01:00"}}}
	if err := a.SetScanSchedule(in); err != nil {
		t.Fatal(err)
	}
	want := ScanSchedule{Mode: "times", IntervalMinutes: 5, Times: []ScanScheduleEntry{{Days: []int{0, 6}, Time: "04:30"}}}
	if s, _ = a.Settings(); !reflect.DeepEqual(s.ScanSchedule, want) {
		t.Fatalf("保存した設定(整えた後) = %+v", s.ScanSchedule)
	}

	// 再起動したときと同じように、保存内容から読み直しても同じになる。
	a.schedule = ScanSchedule{}
	a.loadScheduleState()
	if s, _ = a.Settings(); !reflect.DeepEqual(s.ScanSchedule, want) {
		t.Fatalf("読み直した設定 = %+v", s.ScanSchedule)
	}

	// Settings で返した値を書き換えても、中の設定は変わらない(コピーを返している)。
	s.ScanSchedule.Times[0].Days[0] = 3
	if s2, _ := a.Settings(); !reflect.DeepEqual(s2.ScanSchedule, want) {
		t.Fatalf("返した値の書き換えが中に届いた: %+v", s2.ScanSchedule)
	}

	// 保存内容が壊れていても、起動を止めず、既定値になる。
	if err := a.store.SetSetting(keyScanSchedule, "{こわれた"); err != nil {
		t.Fatal(err)
	}
	a.loadScheduleState()
	if s, _ = a.Settings(); s.ScanSchedule.Mode != "off" {
		t.Fatalf("壊れた設定の扱い: %+v", s.ScanSchedule)
	}
}

func TestBackend_LastFullScanIsRecordedOnSuccessOnly(t *testing.T) {
	a, ch, clk := newScheduleTestApp(t, at(2026, 11, 2, 10, 0))
	root := newLibraryDir(t, 1)
	_ = a.store.AddRootFolder(root)

	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)
	raw, ok, _ := a.store.GetSetting(keyLastFullScan)
	if !ok || raw == "" {
		t.Fatal("成功したスキャンの時刻が保存されていない")
	}
	if !a.lastFullScan.Equal(clk.now()) {
		t.Fatalf("メモリの最後のスキャン時刻 = %v", a.lastFullScan)
	}

	// 到達できないフォルダがあって失敗したスキャンでは、更新しない。
	clk.set(at(2026, 11, 2, 11, 0))
	_ = a.store.AddRootFolder(filepath.Join(t.TempDir(), "unplugged-nas"))
	if err := a.Rescan(); err != nil {
		t.Fatal(err)
	}
	if d := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone); d.Error == "" {
		t.Fatalf("失敗するはずのスキャンが成功した: %+v", d)
	}
	waitIdle(t, a)
	if got, _, _ := a.store.GetSetting(keyLastFullScan); got != raw {
		t.Fatalf("失敗したスキャンで時刻が更新された: %q → %q", raw, got)
	}
}

func TestBackend_StartupScanAndMissedSchedule(t *testing.T) {
	a, ch, clk := newScheduleTestApp(t, at(2026, 11, 2, 10, 0)) // 月曜 10:00
	_ = a.store.AddRootFolder(newLibraryDir(t, 1))

	// 起動時のスキャンがオンなら、前回のスキャンが直前でも、毎回する。
	a.autoScanOnStartup()
	d := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
	if !d.Auto || d.Periodic {
		t.Fatalf("起動時のスキャン: %+v", d)
	}
	waitIdle(t, a)
	clk.set(at(2026, 11, 2, 10, 1))
	a.autoScanOnStartup()
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)

	// オフにすると、しない(定期スキャンを設定していなければ、取りこぼしの補完もしない)。
	if err := a.SetAutoScan(false); err != nil {
		t.Fatal(err)
	}
	clk.set(at(2026, 11, 9, 10, 0))
	a.autoScanOnStartup()
	noEvent(t, ch, "scan:state", 500*time.Millisecond)

	// オフでも、時刻指定(月曜 12:00)で、前回(月曜 10:01)の後に指定時刻を過ぎていれば、1回補う。
	if err := a.SetScanSchedule(ScanSchedule{Mode: "times", Times: []ScanScheduleEntry{{Days: []int{1}, Time: "12:00"}}}); err != nil {
		t.Fatal(err)
	}
	clk.set(at(2026, 11, 2, 13, 0))
	a.autoScanOnStartup()
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)

	// 補ったあとは、次の指定時刻まで、もう補わない。
	clk.set(at(2026, 11, 2, 14, 0))
	a.autoScanOnStartup()
	noEvent(t, ch, "scan:state", 500*time.Millisecond)
}

func TestBackend_CheckScheduleStartsPeriodicScan(t *testing.T) {
	a, ch, clk := newScheduleTestApp(t, at(2026, 11, 2, 10, 0))
	_ = a.store.AddRootFolder(newLibraryDir(t, 1))
	a.schedBase = clk.now()

	// 行わない設定では、何も始めない。
	if a.checkSchedule(at(2026, 11, 2, 23, 0)) {
		t.Fatal("行わない設定なのに、始めた")
	}

	// 間隔指定(30分)。設定を変えた時刻(10:00)から数える。
	if err := a.SetScanSchedule(ScanSchedule{Mode: "interval", IntervalMinutes: 30}); err != nil {
		t.Fatal(err)
	}
	if a.checkSchedule(at(2026, 11, 2, 10, 29)) {
		t.Fatal("間隔に満たないのに、始めた")
	}
	if !a.checkSchedule(at(2026, 11, 2, 10, 30)) {
		t.Fatal("間隔に達したのに、始めなかった")
	}
	d := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
	if !d.Auto || !d.Periodic {
		t.Fatalf("定期スキャンの通知: %+v", d)
	}
	waitIdle(t, a)

	// 始めた直後は、また間隔が満ちるまで始めない(始めた時刻から数える)。
	if a.checkSchedule(at(2026, 11, 2, 10, 31)) {
		t.Fatal("始めた直後に、また始めた")
	}
}

func TestBackend_CheckScheduleWaitsWhileScanning(t *testing.T) {
	a, _, _ := newScheduleTestApp(t, at(2026, 11, 2, 10, 0))
	_ = a.store.AddRootFolder(newLibraryDir(t, 1))
	a.schedBase = at(2026, 11, 2, 10, 0)
	if err := a.SetScanSchedule(ScanSchedule{Mode: "interval", IntervalMinutes: 5}); err != nil {
		t.Fatal(err)
	}
	a.schedBase = at(2026, 11, 2, 10, 0)

	// スキャン中は始められない。終わったら、次の確認でやり直す(時刻を進めなくても始まる)。
	a.scanning.Store(true)
	if a.checkSchedule(at(2026, 11, 2, 10, 5)) {
		t.Fatal("スキャン中なのに、始めた")
	}
	a.scanning.Store(false)
	if !a.checkSchedule(at(2026, 11, 2, 10, 5)) {
		t.Fatal("スキャンが終わっても、始めなかった")
	}
	waitIdle(t, a)
}

func TestBackend_CheckScheduleTimesTriggersOncePerOccurrence(t *testing.T) {
	a, ch, _ := newScheduleTestApp(t, at(2026, 11, 2, 2, 0))
	_ = a.store.AddRootFolder(newLibraryDir(t, 1))
	if err := a.SetScanSchedule(ScanSchedule{Mode: "times", Times: []ScanScheduleEntry{{Days: []int{1}, Time: "03:00"}}}); err != nil {
		t.Fatal(err)
	}
	a.schedBase = at(2026, 11, 2, 2, 0)

	if a.checkSchedule(at(2026, 11, 2, 2, 59)) {
		t.Fatal("指定時刻の前に始めた")
	}
	if !a.checkSchedule(at(2026, 11, 2, 3, 0)) {
		t.Fatal("指定時刻になったのに、始めなかった")
	}
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)
	if a.checkSchedule(at(2026, 11, 2, 3, 1)) {
		t.Fatal("同じ指定時刻で、二度始めた")
	}
	// 次の週の月曜 03:00 には、また始める。
	if !a.checkSchedule(at(2026, 11, 9, 3, 0)) {
		t.Fatal("翌週の指定時刻に、始めなかった")
	}
	waitEvent(t, ch, "scan:done", 30*time.Second)
	waitIdle(t, a)
}

// 確認のループが、時計の進みを見て、実際にスキャンを始めること。終了時にきちんと止まること。
func TestBackend_SchedulerLoopRunsAndStops(t *testing.T) {
	a, ch, clk := newScheduleTestApp(t, at(2026, 11, 2, 2, 59))
	_ = a.store.AddRootFolder(newLibraryDir(t, 1))
	a.schedPoll = 10 * time.Millisecond
	if err := a.SetScanSchedule(ScanSchedule{Mode: "times", Times: []ScanScheduleEntry{{Days: []int{1}, Time: "03:00"}}}); err != nil {
		t.Fatal(err)
	}

	a.startScheduler()
	noEvent(t, ch, "scan:state", 200*time.Millisecond) // 03:00 の前は、始めない

	clk.set(at(2026, 11, 2, 3, 0))
	d := waitEvent(t, ch, "scan:done", 30*time.Second).(ScanDone)
	if !d.Periodic {
		t.Fatalf("定期スキャンの通知: %+v", d)
	}
	waitIdle(t, a)

	done := make(chan struct{})
	go func() {
		a.stopScheduler()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("確認のループが止まらない")
	}
}
