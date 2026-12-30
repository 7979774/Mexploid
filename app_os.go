package main

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"mexploid/internal/meta"
)

// ---- OS 連携 ----

// RevealInExplorer はエクスプローラーでファイルを選択した状態で開く。
func (a *App) RevealInExplorer(path string) error { return revealInExplorer(path) }

// ShowSystemMenu は、マウスカーソルの位置に、ウィンドウの標準のシステムメニュー(元に戻す・移動・
// サイズ変更・最小化・最大化・閉じる)を出す。タイトルバーは画面側で描いていて(フレームレス)、
// 右クリックを OS が処理しないので、画面側の右クリックから呼ぶ。メニューが閉じるまで戻らない。
func (a *App) ShowSystemMenu() error { return showSystemMenu() }

// PostNcRightClick は、最大化ボタンなど、画面側で描いている部分の右クリックを、標準のウィンドウと
// 同じ「非クライアント領域の右クリック」として、ウィンドウへ送る(Sizer など、それを見るツール向け)。
// hit はヒットテストの値(HTMAXBUTTON=9、HTLEFT=10 …)。
func (a *App) PostNcRightClick(hit int) error { return postNcRightClick(hit) }

// CopyText はテキストをクリップボードへコピーする。
func (a *App) CopyText(t string) error { return wruntime.ClipboardSetText(a.ctx, t) }

// StartupMs はプロセス開始からの経過時間(ミリ秒)を文字列で返す(起動時間の確認用)。
func (a *App) StartupMs() string {
	return strconv.FormatInt(time.Since(a.startTime).Milliseconds(), 10)
}

// ---- サムネイル配信 ----

// serveThumb は /thumb?p=<動画のパス> でサムネイル(JPEG)を返す。ライブラリに登録済みの動画だけを対象にする
// (任意のパスのファイルを読ませないため)。未登録・生成失敗は 404。
func (a *App) serveThumb(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/thumb" || a.store == nil || a.thumbs == nil {
		http.NotFound(w, r)
		return
	}
	p := r.URL.Query().Get("p")
	v, err := a.store.GetVideo(p)
	if err != nil || v == nil {
		http.NotFound(w, r)
		return
	}
	mod, err := time.Parse(time.RFC3339Nano, v.ModifiedAt)
	if err != nil {
		a.logger.Printf("サムネイル: 更新日時を読めません %s: %v", p, err)
		http.NotFound(w, r)
		return
	}
	out, err := a.thumbs.Get(r.Context(), v.Path, v.SizeBytes, mod, v.DurationMs)
	if err != nil {
		if !errors.Is(err, meta.ErrNoFfmpeg) && r.Context().Err() == nil {
			a.logger.Printf("サムネイル生成に失敗 %s: %v", p, err)
		}
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(out)
	if err != nil {
		a.logger.Printf("サムネイルを開けません %s: %v", out, err)
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	// ファイル名(内容のハッシュ入りキー)が変わらない限り中身は不変なので、長くキャッシュさせる。
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, f)
}
