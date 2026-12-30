package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// スキャンを実行するタイミング(起動中の定期スキャンと、時刻指定の取りこぼしの補完)。
//
// 設定テーブルには、次を保存する:
//
//	LastFullScanAt   最後に全スキャンが成功した時刻(RFC3339)。手動・起動時・定期のどれでも更新する
//	ScanScheduleJson 定期スキャンの設定(ScanSchedule の JSON)
//
// 起動時のスキャンのオン・オフは、別(AutoScanOnStartup)。

const (
	keyLastFullScan = "LastFullScanAt"
	keyScanSchedule = "ScanScheduleJson"
)

// 定期スキャンの方式。
const (
	scheduleOff      = "off"      // 行わない
	scheduleInterval = "interval" // 間隔指定: 前回から N 分たったら
	scheduleTimes    = "times"    // 時刻指定: 指定した曜日・時刻に
)

const (
	// 間隔指定の下限。短すぎると、全フォルダの走査が続いて重くなる。
	minScanIntervalMinutes     = 5
	maxScanIntervalMinutes     = 1440
	defaultScanIntervalMinutes = 60
	// 時刻指定で登録できる行数の上限。
	maxScheduleEntries = 20
	// 定期スキャンの時刻を確認する間隔。スリープからの復帰などで時刻が飛んでも追いつけるよう、
	// 次の時刻まで眠るのではなく、一定間隔で今の時刻と見比べる。
	defaultSchedulePoll = 30 * time.Second
)

// scanKind は、スキャンを始めた理由。
type scanKind int

const (
	scanManual   scanKind = iota // 右上のボタン、フォルダの追加・削除、スキャン設定の変更
	scanStartup                  // 起動時
	scanPeriodic                 // 定期スキャン
)

// ScanScheduleEntry は、時刻指定の1行(この曜日の、この時刻)。
type ScanScheduleEntry struct {
	// Days は曜日(日曜=0、月曜=1 … 土曜=6。Go の time.Weekday と同じ)。
	Days []int `json:"days"`
	// Time は "HH:MM"(24 時間)。
	Time string `json:"time"`
}

// ScanSchedule は定期スキャンの設定。
type ScanSchedule struct {
	// Mode は "off" / "interval" / "times"。
	Mode string `json:"mode"`
	// IntervalMinutes は、間隔指定の間隔(分)。
	IntervalMinutes int `json:"intervalMinutes"`
	// Times は、時刻指定の行。
	Times []ScanScheduleEntry `json:"times"`
}

// parseClock は "HH:MM" を時・分にする。形式が違う・範囲外なら ok=false。
func parseClock(s string) (hour, minute int, ok bool) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

// normalizeSchedule は、設定を使える形に整える。方式が不明なら「行わない」、間隔は範囲内に丸め、
// 形式の違う時刻・曜日が空の行は捨てる(画面から来る値も、保存された値も、同じ処理を通す)。
func normalizeSchedule(s ScanSchedule) ScanSchedule {
	out := ScanSchedule{Mode: s.Mode, IntervalMinutes: s.IntervalMinutes, Times: []ScanScheduleEntry{}}
	if out.Mode != scheduleInterval && out.Mode != scheduleTimes {
		out.Mode = scheduleOff
	}
	switch {
	case out.IntervalMinutes <= 0:
		out.IntervalMinutes = defaultScanIntervalMinutes
	case out.IntervalMinutes < minScanIntervalMinutes:
		out.IntervalMinutes = minScanIntervalMinutes
	case out.IntervalMinutes > maxScanIntervalMinutes:
		out.IntervalMinutes = maxScanIntervalMinutes
	}
	for _, e := range s.Times {
		if len(out.Times) >= maxScheduleEntries {
			break
		}
		h, m, ok := parseClock(e.Time)
		if !ok {
			continue
		}
		var days []int
		for _, d := range e.Days {
			if d >= 0 && d <= 6 && !slices.Contains(days, d) {
				days = append(days, d)
			}
		}
		if len(days) == 0 {
			continue
		}
		slices.Sort(days)
		out.Times = append(out.Times, ScanScheduleEntry{Days: days, Time: fmt.Sprintf("%02d:%02d", h, m)})
	}
	return out
}

// lastScheduled は、時刻指定の行のうち、now 以前で最も新しい実行時刻を返す(無ければ ok=false)。
// 週に1度の行でも見つかるよう、今日から7日前までさかのぼる。時刻は now のタイムゾーンで見る。
func lastScheduled(entries []ScanScheduleEntry, now time.Time) (time.Time, bool) {
	var best time.Time
	for back := 0; back <= 7; back++ {
		day := now.AddDate(0, 0, -back)
		for _, e := range entries {
			if !slices.Contains(e.Days, int(day.Weekday())) {
				continue
			}
			h, m, ok := parseClock(e.Time)
			if !ok {
				continue
			}
			o := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, now.Location())
			if !o.After(now) && o.After(best) {
				best = o
			}
		}
	}
	return best, !best.IsZero()
}

// shouldScanOnStartup は、起動時にスキャンするかどうか。
//   - 「起動時に自動でスキャンする」(autoScan)がオン: 毎回する。
//   - オフでも、時刻指定で、前回のスキャン以降に指定時刻を過ぎている(アプリを閉じていて取りこぼした)
//     なら、1回する。
func shouldScanOnStartup(now, last time.Time, autoScan bool, s ScanSchedule) bool {
	if autoScan {
		return true
	}
	if s.Mode != scheduleTimes {
		return false
	}
	o, ok := lastScheduled(s.Times, now)
	return ok && o.After(last)
}

// scheduledScanDue は、定期スキャンを実行する時刻になっているか。since は「ここから数える」基準で、
// 最後のスキャン・最後に始めた定期スキャン・数え始めのうち、最も新しいもの。
//   - 間隔指定: since から間隔(分)以上たった。
//   - 時刻指定: since より後に、指定時刻を過ぎた。
func scheduledScanDue(s ScanSchedule, now, since time.Time) bool {
	switch s.Mode {
	case scheduleInterval:
		return !now.Before(since.Add(time.Duration(s.IntervalMinutes) * time.Minute))
	case scheduleTimes:
		o, ok := lastScheduled(s.Times, now)
		return ok && o.After(since)
	}
	return false
}

func latest(ts ...time.Time) time.Time {
	var best time.Time
	for _, t := range ts {
		if t.After(best) {
			best = t
		}
	}
	return best
}

// ---- 状態の読み書き ----

func (a *App) clock() time.Time {
	if a.nowFn != nil {
		return a.nowFn()
	}
	return time.Now()
}

// loadScheduleState は、保存済みのスケジュール関連の設定を、メモリへ読む(init から呼ぶ)。
// 壊れた値は、ログに残して既定値として扱う(スキャンのタイミングが取れないだけで、起動は止めない)。
func (a *App) loadScheduleState() {
	a.schedStop = make(chan struct{})
	a.schedule = normalizeSchedule(ScanSchedule{})

	if raw, ok, err := a.store.GetSetting(keyScanSchedule); err == nil && ok {
		var s ScanSchedule
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			a.logger.Printf("定期スキャンの設定を読めませんでした(無視します): %v", err)
		} else {
			a.schedule = normalizeSchedule(s)
		}
	}
	if raw, ok, err := a.store.GetSetting(keyLastFullScan); err == nil && ok {
		if t, err := time.Parse(time.RFC3339Nano, raw); err != nil {
			a.logger.Printf("最後のスキャン時刻を読めませんでした(無視します): %v", err)
		} else {
			a.lastFullScan = t
		}
	}
}

// recordFullScan は、全スキャンが成功した時刻を記録する。
func (a *App) recordFullScan(t time.Time) {
	a.schedMu.Lock()
	a.lastFullScan = t
	a.schedMu.Unlock()
	if err := a.store.SetSetting(keyLastFullScan, t.UTC().Format(time.RFC3339Nano)); err != nil {
		a.logger.Printf("最後のスキャン時刻を保存できません: %v", err)
	}
}

// currentSchedule は、いまの定期スキャンの設定(コピー)を返す。
func (a *App) currentSchedule() ScanSchedule {
	a.schedMu.Lock()
	defer a.schedMu.Unlock()
	s := a.schedule
	s.Times = slices.Clone(s.Times)
	for i := range s.Times {
		s.Times[i].Days = slices.Clone(s.Times[i].Days)
	}
	return s
}

// SetScanSchedule は、定期スキャンの設定を保存して、すぐに反映する(再起動は要らない)。
// 間隔は、設定を変えた時刻から数え直す。
func (a *App) SetScanSchedule(s ScanSchedule) error {
	s = normalizeSchedule(s)
	b, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("encode scan schedule: %w", err)
	}
	if err := a.store.SetSetting(keyScanSchedule, string(b)); err != nil {
		return err
	}
	a.schedMu.Lock()
	a.schedule = s
	a.schedBase = a.clock()
	a.schedMu.Unlock()
	return nil
}

// ---- 定期スキャンの実行 ----

// startScheduler は、定期スキャンの確認を始める(画面の準備ができたときに1回だけ呼ぶ)。
func (a *App) startScheduler() {
	a.schedMu.Lock()
	a.schedBase = a.clock() // 起動した時刻から数える(起動時のスキャンをしない設定でも、起動直後に始めない)
	a.schedMu.Unlock()
	a.schedWG.Add(1)
	go a.scheduleLoop()
}

func (a *App) scheduleLoop() {
	defer a.schedWG.Done()
	defer a.recoverPanic("定期スキャン")
	poll := a.schedPoll
	if poll <= 0 {
		poll = defaultSchedulePoll
	}
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		select {
		case <-a.schedStop:
			return
		case <-t.C:
			a.checkSchedule(a.clock())
		}
	}
}

// checkSchedule は、now が定期スキャンの時刻なら、スキャンを始めて true を返す。
// すでにスキャン中・登録フォルダが無いときは始められないので、次の確認でやり直す。
func (a *App) checkSchedule(now time.Time) bool {
	a.schedMu.Lock()
	s := a.schedule
	since := latest(a.lastFullScan, a.lastFire, a.schedBase)
	a.schedMu.Unlock()
	if !scheduledScanDue(s, now, since) {
		return false
	}
	if err := a.startScan(scanPeriodic); err != nil {
		return false
	}
	a.schedMu.Lock()
	a.lastFire = now
	a.schedMu.Unlock()
	return true
}

// stopScheduler は、定期スキャンの確認を止める(終了時)。
func (a *App) stopScheduler() {
	if a.schedStop != nil {
		a.schedStopOnce.Do(func() { close(a.schedStop) })
	}
	a.schedWG.Wait()
}
