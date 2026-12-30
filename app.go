package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/energye/systray"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"mexploid/internal/db"
	"mexploid/internal/meta"
	"mexploid/internal/player"
)

// 設定テーブルのキー。PlayerExePath は既存 DB の設定をそのまま引き継ぐ。
const (
	keyPlayerPath     = "PlayerExePath"
	keyFfmpegPath     = "FfmpegPath"
	keyFfprobePath    = "FfprobePath"
	keyViewSettings   = "ViewSettingsJson"
	keyIncludeHidden  = "ScanIncludeHidden"
	keyRespectNoMedia = "ScanRespectNoMedia"
	keyAutoScan       = "AutoScanOnStartup" // "0" のとき、起動時の自動スキャンをしない(未設定はオン)
	keyRootNames      = "RootNames"         // 登録フォルダに付けた名前。{フルパス: 名前} の JSON
	keyWebPort        = "PlayerWebPort"     // MPC-BE の Web Interface のポート(未設定・不正なら既定の 13579)
	keyLanguage       = "Language"          // 画面の言語("auto" / "ja" / "en"。未設定は auto)
)

// App は Wails にバインドされるアプリ本体。
//
// フロントに公開するメソッドは、関心事ごとにファイルを分けている:
//
//	app_scan.go     ライブラリのフォルダ管理・スキャン・フォルダの読み直し
//	app_schedule.go スキャンを実行するタイミング(起動中の定期スキャン・時刻指定の取りこぼしの補完)
//	app_startup.go  スタートアップ登録・トレイ起動・二重起動の防止
//	app_probe.go    ffprobe によるメタデータ取得
//	app_play.go     再生
//	app_settings.go 設定画面(プレイヤー・ffmpeg のパス、スキャンオプション、表示設定の保存)
//	app_os.go       OS 連携(エクスプローラー・システムメニュー・クリップボード)とサムネイル配信
//	tray.go         タスクトレイ(閉じるボタンで格納・「開く」「終了」)
type App struct {
	ctx       context.Context
	startTime time.Time
	dataDir   string
	logger    *fileLogger

	store    *db.Store
	launcher *player.Launcher
	thumbs   *meta.Thumbnailer

	mu          sync.Mutex // ffprobe のパスの読み書き
	ffprobePath string

	namesMu sync.Mutex // 登録フォルダの名前(RootNames)の読み書き

	lang atomic.Value // いまの言語(langJa / langEn。i18n.go)

	// タスクトレイのメニュー(言語を変えたら、表示を書き換える)。trayMu で守る。
	trayMu   sync.Mutex
	trayShow *systray.MenuItem
	trayQuit *systray.MenuItem

	// スキャンの実行タイミング(app_schedule.go)。schedMu で守る。
	schedMu       sync.Mutex
	schedule      ScanSchedule // 定期スキャンの設定
	lastFullScan  time.Time    // 最後に全スキャンが成功した時刻
	lastFire      time.Time    // 定期スキャンを最後に始めた時刻
	schedBase     time.Time    // 定期スキャンの数え始め(起動した時刻・設定を変えた時刻)
	schedStop     chan struct{}
	schedStopOnce sync.Once
	schedWG       sync.WaitGroup
	schedPoll     time.Duration    // 定期スキャンの時刻の確認間隔(0 なら既定。テストで短くする)
	nowFn         func() time.Time // 現在時刻(nil なら time.Now。テストで差し替える)

	// スタートアップ登録(app_startup.go)。nil なら、本物(Windows の Run キー・実行中の exe)を使う。
	startupRegistry startupRegistry
	exePath         func() (string, error)

	scanning   atomic.Bool
	probing    atomic.Bool
	probeAgain atomic.Bool // 取得の実行中に、もう一周を頼まれた(startProbe)
	// quitting は、タスクトレイの「終了」から、本当に終了しようとしているとき。閉じるボタン(×)は
	// これを立てずに Quit を呼ぶので、onBeforeClose がタスクトレイへ格納するだけに留められる。
	quitting atomic.Bool
	// inflight は、いま ffprobe を実行中の動画パス(優先取得とバックグラウンドの二重実行を防ぐ)。
	inflight sync.Map
	// readyOnce は、画面の準備完了(FrontendReady)を1回だけ処理する。
	readyOnce sync.Once
	// refreshing は、いま読み直し中のフォルダ(同じフォルダの二重実行を防ぐ)。
	refreshing sync.Map

	// emit は画面(フロント)へイベントを送る。本番では Wails のイベント、テストでは記録用の関数に差し替える。
	emit func(event string, data ...any)
}

// NewApp は dataDir(DB・ログ・キャッシュの置き場)を決めて App を作る。
func NewApp(start time.Time) *App {
	a := &App{startTime: start, dataDir: resolveDataDir()}
	a.emit = func(event string, data ...any) {
		if a.ctx != nil {
			wruntime.EventsEmit(a.ctx, event, data...)
		}
	}
	return a
}

// resolveDataDir は環境変数 MEXPLOID_DATA_DIR があればそれを、無ければ exe と同じフォルダの Data を使う
// (フォルダごと移動・コピーしてもデータが付いてくる portable 運用)。
func resolveDataDir() string {
	if d := os.Getenv("MEXPLOID_DATA_DIR"); d != "" {
		return d
	}
	exe, err := os.Executable()
	if err != nil {
		return "Data"
	}
	return filepath.Join(filepath.Dir(exe), "Data")
}

// startup は Wails の起動時に呼ばれる。
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := a.init(); err != nil {
		// DB が開けないので、言語の設定は読めない。OS の表示言語に合わせる。
		a.lang.Store(resolveLanguage(langAuto, osUILanguage()))
		_, _ = wruntime.MessageDialog(ctx, wruntime.MessageDialogOptions{
			Type:  wruntime.ErrorDialog,
			Title: a.tr("起動できません", "Cannot start"),
			Message: fmt.Sprintf(a.tr("データベースを開けませんでした。\n\n%v\n\nデータフォルダ: %s",
				"Could not open the database.\n\n%v\n\nData folder: %s"), err, a.dataDir),
		})
		wruntime.Quit(ctx)
		return
	}
	// タスクトレイは、二重起動の検査(Wails が OnStartup より前に行う)を通ってから出す。
	// 先に出すと、後から起動したほうが、終了するまでの間、アイコンを一瞬出してしまう。
	go a.startTray()
}

// init は DB・プレイヤー・ffmpeg を準備する(Wails に依存しないので、テストからも呼べる)。
func (a *App) init() error {
	a.logger = newFileLogger(filepath.Join(a.dataDir, "error.log"))
	store, err := db.Open(a.dataDir)
	if err != nil {
		a.logger.Printf("起動に失敗: %v", err)
		return err
	}
	a.store = store
	a.applyLanguage(a.languageSetting())
	a.loadScheduleState()
	a.initPlayer()
	a.initTools()
	a.startProbe()
	return nil
}

// shutdown は終了時に呼ばれる。
func (a *App) shutdown(_ context.Context) {
	stopTray()
	a.stopScheduler()
	if a.store != nil {
		_ = a.store.Close()
	}
}

// onBeforeClose は、閉じるボタン(×)・Alt+F4 などで、ウィンドウを閉じようとしたときに呼ばれる。
// タスクトレイの「終了」からの本当の終了でなければ、終了せずにウィンドウを隠す(タスクトレイへ格納する)。
// true を返すと、既定の「閉じる=終了」を止められる。
func (a *App) onBeforeClose(ctx context.Context) bool {
	if a.quitting.Load() {
		return false
	}
	wruntime.WindowHide(ctx)
	return true
}

// recoverPanic は、バックグラウンド処理の先頭で defer して、パニックでアプリごと落ちるのを防ぐ。
// onPanic は、パニックしたときだけ、記録の後に呼ぶ(画面の「実行中」の表示を戻すためなど)。
func (a *App) recoverPanic(what string, onPanic ...func()) {
	if r := recover(); r != nil {
		a.logger.Printf("%s で予期しないエラー: %v\n%s", what, r, debug.Stack())
		for _, f := range onPanic {
			f()
		}
	}
}

// currentFfprobePath は、いま設定されている ffprobe のパスを返す(排他制御込み)。
func (a *App) currentFfprobePath() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ffprobePath
}
