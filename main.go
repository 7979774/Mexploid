package main

import (
	"embed"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

// プロセス開始に近い時刻(起動時間の計測用)。
var startTime = time.Now()

func main() {
	app := NewApp(startTime)

	// WebView2 が wails.localhost(127.0.0.1:80)へ先行接続しないよう、起動前にネットワーク予測を切る
	// (webview2prefs.go)。失敗しても画面は動くので、記録だけして起動を続ける。
	logger := newFileLogger(filepath.Join(app.dataDir, "error.log"))
	webviewDataPath := filepath.Join(app.dataDir, "WebView2Data")
	if _, err := disableWebView2NetworkPrediction(webviewDataPath); err != nil {
		logger.Printf("WebView2 のネットワーク予測を切れませんでした: %v", err)
	}

	err := wails.Run(&options.App{
		Title:     "Mexploid",
		Width:     1100,
		Height:    720,
		MinWidth:  720,
		MinHeight: 480,
		// スタートアップからの起動(--tray)のときは、ウィンドウを出さずに、トレイに入れて起動する。
		StartHidden: hasTrayArg(os.Args[1:]),
		// すでに起動している(トレイに隠れているときを含む)ときに、もう一度起動したら、新しく立ち上げずに、
		// 既存のウィンドウを前面に出す。データフォルダごとに別々に防ぐ(同じ DB を2つのプロセスで触らないため)。
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               singleInstanceID(app.dataDir),
			OnSecondInstanceLaunch: func(d options.SecondInstanceData) { app.onSecondInstance(d.Args) },
		},
		// タイトルバーは画面側(AppBar)で描く。ドラッグ・最小化・最大化・閉じるは、フロントから操作する。
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: http.HandlerFunc(app.serveThumb), // /thumb?p=... のサムネイル配信
		},
		BackgroundColour: &options.RGBA{R: 22, G: 31, B: 43, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		// 閉じるボタン(×)・Alt+F4 は、終了せずタスクトレイへ格納する(tray.go)。
		OnBeforeClose: app.onBeforeClose,
		Bind:          []interface{}{app},
		Windows: &windows.Options{
			Theme: windows.Dark, // ダークのタイトルバー
			// WebView2 のプロファイル/キャッシュは、既定の %APPDATA% ではなくデータフォルダに置く(portable 運用)。
			WebviewUserDataPath: webviewDataPath,
		},
	})
	// GUI のアプリなので、コンソールに出しても見えない。ログに残す。
	if err != nil {
		logger.Printf("起動できませんでした: %v", err)
	}
}
