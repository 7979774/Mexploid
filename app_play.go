package main

import (
	"errors"
	"fmt"
	"time"

	"mexploid/internal/db"
	"mexploid/internal/player"
)

// PlaybackEvent は再生の開始・進捗・終了の通知。
type PlaybackEvent struct {
	Path       string `json:"path"`
	PositionMs int64  `json:"positionMs"`
	DurationMs int64  `json:"durationMs"`
	Watched    bool   `json:"watched"`
	// NoInfo は、しばらく再生されていたのに Web Interface から位置が一度も取れなかったとき
	// (無効・ポート違いなど)。視聴状態は更新していないので、画面で知らせるために使う。
	// すぐ閉じられただけの場合は、正常な操作なので立てない。
	NoInfo bool `json:"noInfo"`
}

// noInfoNoticeAfter は、位置が取れないまま終了したとき、これ以上起動していれば「Web Interface が
// 使えていない」と判断して知らせる。(位置の確認は起動直後から 1 秒間隔で試すので、これだけ待てば十分)
const noInfoNoticeAfter = 10 * time.Second

// progressSaveInterval は、再生中の位置を DB に保存する間隔。画面への通知(playback:progress)は
// これとは別に、確認できるたび(player.PollInterval)毎回行う(一覧本体には触れない、軽い状態の
// 更新なので、頻繁でも重くならない)。ここで間引くのは、DB への書き込みの頻度だけ。
// 保存していない間にアプリや MPC-BE が落ちると、その分の位置は失われる(最大でこの間隔分)。
const progressSaveInterval = 15 * time.Second

// shouldSaveProgress は、前回保存した時刻(lastSaved、まだ一度も保存していなければゼロ値)から、
// progressSaveInterval 以上経っていれば true。時刻は呼び出し側から渡す(テストしやすいように)。
func shouldSaveProgress(now, lastSaved time.Time) bool {
	return now.Sub(lastSaved) >= progressSaveInterval
}

// ---- 再生 ----

// resumePosition は、再生を始めるときのレジューム位置。保存されている位置が長さに達している
// (=最後まで再生し終えている)ときは、最初から見る意味が無いので 0 にする。それ以外(途中で
// やめた、視聴済みを手動で付けただけ等)は、保存されている位置からそのまま再開する。
// 保存されている位置自体は変えない。
func resumePosition(v db.Video) int64 {
	if v.DurationMs > 0 && v.LastPositionMs >= v.DurationMs {
		return 0
	}
	return v.LastPositionMs
}

// Play は動画を再生する。100% 再生し終えたものは最初から、それ以外は保存されている位置から再開する。
func (a *App) Play(path string) error {
	v, err := a.store.GetVideo(path)
	if err != nil {
		return err
	}
	if v == nil {
		return fmt.Errorf(a.tr("ライブラリに登録されていない動画です: %s", "This video is not in the library: %s"), path)
	}
	// 「続きから再生」で最後に再生した動画が分かるよう、開始時点で最終再生日時を更新する(位置はそのまま)。
	if err := a.store.UpdatePlaybackResult(path, v.LastPositionMs, false); err != nil {
		a.logger.Printf("再生開始の記録に失敗: %v", err)
	}

	onProgress, onExit := a.playbackCallbacks(path)
	if err := a.launcher.Play(path, resumePosition(*v), onProgress, onExit); err != nil {
		a.logger.Printf("再生を開始できません: %v", err)
		if errors.Is(err, player.ErrPlayerNotFound) {
			return errors.New(a.tr("MPC-BE が見つかりません。設定で実行ファイルを指定してください", "MPC-BE was not found. Choose its executable in Settings"))
		}
		return err
	}
	a.emit("playback:started", PlaybackEvent{Path: path})
	return nil
}

// playbackCallbacks は、path の再生中の進捗・終了を扱うコールバックを作る。Play から呼ぶときも、
// プレイヤー側の操作で切り替わった先を引き続き追うとき(resolveManualSwitch)も、同じものを使う。
func (a *App) playbackCallbacks(path string) (onProgress func(pos, dur int64), onExit func(pos, dur int64)) {
	started := time.Now()
	var lastSaved time.Time
	onProgress = func(pos, dur int64) {
		// 画面(一覧とは別に持つ、再生中だけの軽い状態)には、確認できるたびに毎回知らせる。
		// 一覧本体(動画の配列・フォルダツリー)には触れないので、頻繁に送っても重くならない。
		saved := player.NormalizePosition(pos)
		a.emit("playback:progress", PlaybackEvent{Path: path, PositionMs: saved, DurationMs: dur})

		// DB への保存(アプリが落ちても続きから再開できるように)は、progressSaveInterval に
		// 1回だけにする(書き込み自体は軽いが、間隔を空けても実害が無いため)。最後に分かっていた
		// 位置は Launcher 側が覚えているので、ここで間引いても、再生終了時の保存
		// (onPlaybackEnded)は正確な値のまま行われる。
		now := time.Now()
		if !shouldSaveProgress(now, lastSaved) {
			return
		}
		lastSaved = now
		// watched=false でも、既存の Watched を false に戻すことはない。
		if err := a.store.UpdatePlaybackResult(path, saved, false); err != nil {
			a.logger.Printf("再生位置を保存できません: %v", err)
		}
	}
	onExit = func(pos, dur int64) { a.onPlaybackEnded(path, pos, dur, time.Since(started)) }
	return onProgress, onExit
}

// resolveManualSwitch は、このアプリを介さず(プレイヤー自体のプレイリスト・「次を開く」等の操作で)
// 別のファイルに切り替わったときに、Launcher から呼ばれる。path がライブラリに登録されていなければ、
// 何のファイルか分からないので tracked=false を返す(追跡できない)。登録されていれば、保存されている
// 位置(100% 再生し終えていれば 0)へシークしてから、このアプリで再生したときと同じように、
// 引き続きそのファイルの進捗・視聴状態を追えるようにする。
func (a *App) resolveManualSwitch(path string) (resumeMs int64, onProgress func(pos, dur int64), onExit func(pos, dur int64), tracked bool) {
	v, err := a.store.GetVideo(path)
	if err != nil || v == nil {
		return 0, nil, nil, false
	}
	if err := a.store.UpdatePlaybackResult(path, v.LastPositionMs, false); err != nil {
		a.logger.Printf("再生開始の記録に失敗: %v", err)
	}
	onProgress, onExit = a.playbackCallbacks(path)
	a.emit("playback:started", PlaybackEvent{Path: path})
	return resumePosition(*v), onProgress, onExit, true
}

// onPlaybackEnded は、プレイヤーの終了時に、視聴状態を保存して画面へ知らせる。
// pos / dur は最後に取れた再生位置・長さ(一度も取れなければ 0, 0)。elapsed はプレイヤーの起動時間。
func (a *App) onPlaybackEnded(path string, pos, dur int64, elapsed time.Duration) {
	watched, saved, known := player.Decide(pos, dur)
	if !known {
		// 位置が取れなかったので、視聴済みか途中かを判断できない。開いてすぐ閉じただけで
		// 視聴済みにしてしまわないよう、何も変えない(最終再生日時は再生開始時に更新済み)。
		a.logger.Printf("再生位置を取得できなかったため、視聴状態は更新しません(起動 %v): %s", elapsed.Round(time.Second), path)
		a.emit("playback:ended", PlaybackEvent{Path: path, NoInfo: elapsed >= noInfoNoticeAfter})
		return
	}
	if err := a.store.UpdatePlaybackResult(path, saved, watched); err != nil {
		a.logger.Printf("再生結果を保存できません: %v", err)
	}
	a.emit("playback:ended", PlaybackEvent{Path: path, PositionMs: saved, DurationMs: dur, Watched: watched})
}
