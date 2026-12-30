package main

import (
	"sync"
	"time"

	"mexploid/internal/db"
	"mexploid/internal/meta"
)

// MetaProgress はメタデータ取得の進捗。
type MetaProgress struct {
	Running   bool `json:"running"`
	Done      int  `json:"done"`
	Total     int  `json:"total"`
	NoFfprobe bool `json:"noFfprobe"`
}

// ---- メタデータ(ffprobe) ----

// startProbe は、未取得の動画のメタデータを、バックグラウンドで取得する。実行中に呼ばれたら、
// 今の周回が終わった後に、もう一周する(終わりがけに追加された動画を取りこぼさないため)。
func (a *App) startProbe() {
	a.probeAgain.Store(true)
	if !a.probing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		for {
			for a.probeAgain.Swap(false) {
				a.probeAll()
			}
			a.probing.Store(false)
			// probing を下ろす直前に頼まれた分は、ここで拾う(頼んだ側は、実行中と見て帰っている)。
			if !a.probeAgain.Load() || !a.probing.CompareAndSwap(false, true) {
				return
			}
		}
	}()
}

// probeAll は、未取得の動画がなくなるまで取得し、進捗を画面へ知らせる。
func (a *App) probeAll() {
	defer a.recoverPanic("メタデータ取得", func() { a.emit("meta:progress", MetaProgress{}) })
	total, err := a.store.CountUnprobed()
	if err != nil {
		a.logger.Printf("未取得件数を数えられません: %v", err)
		return
	}
	if a.currentFfprobePath() == "" {
		a.emit("meta:progress", MetaProgress{Total: total, NoFfprobe: total > 0})
		return
	}
	done := 0
	for {
		// ffprobe のパスは毎回読み直す。設定画面で修正されたときに、実行中のこのループへすぐ
		// 反映されるようにするため(このループが終わるまで古いパスを使い続けてしまわないように)。
		ffprobe := a.currentFfprobePath()
		if ffprobe == "" {
			break
		}
		paths, err := a.store.UnprobedPaths(60)
		if err != nil {
			a.logger.Printf("未取得の一覧を取得できません: %v", err)
			break
		}
		if len(paths) == 0 {
			break
		}
		updated := a.probeBatch(ffprobe, paths, backgroundProbeWorkers)
		// done は、実際に処理できた件数だけ数える。ProbeNow(優先取得)と処理中がかぶって
		// 飛ばした分を数えてしまうと、同じパスが次の周回でも UnprobedPaths に出てくるたびに
		// 二重に数えられて、Done が Total を超えてしまう。
		done += len(updated)
		if len(updated) > 0 {
			a.emit("meta:updates", updated)
		} else {
			// 全件が、ProbeNow で処理中だった。同じ一覧を空回りして取り直さないよう、少し待つ。
			time.Sleep(100 * time.Millisecond)
		}
		a.emit("meta:progress", MetaProgress{Running: true, Done: done, Total: total})
	}
	a.emit("meta:progress", MetaProgress{Done: done, Total: total})
}

const (
	// バックグラウンドで全件を取得するときの並列数。
	backgroundProbeWorkers = 5
	// 表示中の動画を優先して取得するときの並列数と、1回に受け付ける最大件数。
	priorityProbeWorkers = 4
	priorityProbeMax     = 100
)

// ProbeNow は、画面に表示されている動画のメタデータを、バックグラウンドの順番を待たずに優先して取得する。
// 全件(数千件)をパス順に処理すると、表示中の動画の番が来るまで長さが出ないため、フロントが
// 表示範囲の未取得の動画を、この関数で先に取りに行く。結果は "meta:updates" イベントで届く。
func (a *App) ProbeNow(paths []string) {
	ffprobe := a.currentFfprobePath()
	if ffprobe == "" || len(paths) == 0 {
		return
	}
	if len(paths) > priorityProbeMax {
		paths = paths[:priorityProbeMax]
	}
	var todo []string
	for _, p := range paths {
		v, err := a.store.GetVideo(p)
		if err != nil || v == nil || v.Probed {
			continue
		}
		todo = append(todo, p)
	}
	if len(todo) == 0 {
		return
	}
	go func() {
		defer a.recoverPanic("メタデータの優先取得")
		if updated := a.probeBatch(ffprobe, todo, priorityProbeWorkers); len(updated) > 0 {
			a.emit("meta:updates", updated)
		}
	}()
}

// probeBatch は paths を workers 並列で ffprobe にかけて保存し、この呼び出しで取得できた動画を返す。
// 別の呼び出し(優先取得とバックグラウンド)で処理中のものは飛ばす(同じファイルを二重に読まない)。
// 失敗した動画も probed=1 で保存し(壊れたファイルを毎回プローブしない)、ログに残す。
func (a *App) probeBatch(ffprobe string, paths []string, workers int) []db.Video {
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	var mine []string
	for _, p := range paths {
		if _, busy := a.inflight.LoadOrStore(p, struct{}{}); busy {
			continue
		}
		mine = append(mine, p)
		wg.Add(1)
		sem <- struct{}{}
		go func(p string) {
			defer wg.Done()
			defer func() { <-sem }()
			defer a.inflight.Delete(p)
			info, err := meta.Probe(a.ctx, ffprobe, p)
			if err != nil {
				a.logger.Printf("メタデータを取得できません: %v", err)
			}
			if err := a.store.SaveProbe(p, info.DurationMs, info.Width, info.Height, info.Fps); err != nil {
				a.logger.Printf("メタデータを保存できません (%s): %v", p, err)
			}
		}(p)
	}
	wg.Wait()

	out := make([]db.Video, 0, len(mine))
	for _, p := range mine {
		if v, err := a.store.GetVideo(p); err == nil && v != nil {
			out = append(out, *v)
		}
	}
	return out
}
