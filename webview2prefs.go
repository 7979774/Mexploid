package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// WebView2 の「ネットワーク予測」(DNS の先読み・TCP の先行接続)を切るための、プロファイル設定の値。
// Chromium の net.network_prediction_options: 0=標準、2=予測しない。
const networkPredictionDisabled = 2

// webview2PrefsPath は、WebView2 の既定のプロファイル(Default)の Preferences のパスを返す。
// userDataPath は Wails の WebviewUserDataPath(Data\WebView2Data)。その下に EBWebView\Default が作られる。
func webview2PrefsPath(userDataPath string) string {
	return filepath.Join(userDataPath, "EBWebView", "Default", "Preferences")
}

// disableWebView2NetworkPrediction は、WebView2 を起動する前に、プロファイル設定のネットワーク予測を切る。
//
// Wails v2 は画面を http://wails.localhost/ で開く。Chromium は *.localhost を 127.0.0.1 として扱うため、
// ネットワーク予測がこの宛先(127.0.0.1:80)に先行接続し、ファイアウォールの許可ダイアログが出る。
// 画面の読み込み自体はアプリの中で処理されるので、先行接続は不要。
// Wails は WebView2 に任意の起動引数を渡せないため、起動引数ではなくプロファイル設定で止める。
//
// ファイル内のほかの設定はそのまま残し、このキーだけを書き換える。変更が要らないときは書かない。
// 戻り値は、ファイルを書いたかどうか。
func disableWebView2NetworkPrediction(userDataPath string) (bool, error) {
	path := webview2PrefsPath(userDataPath)

	prefs := map[string]any{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		// 大きな整数(時刻など)の桁を落とさないよう、数値は json.Number のまま扱う。
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		if err := dec.Decode(&prefs); err != nil {
			// 壊れたファイルを上書きすると WebView2 側の復旧(Preferences.bak)を妨げるかもしれないので、触らない。
			return false, fmt.Errorf("parse Preferences (%s): %w", path, err)
		}
		if prefs == nil {
			prefs = map[string]any{}
		}
	case errors.Is(err, fs.ErrNotExist):
		// 初めての起動。このキーだけのファイルを作る(残りは WebView2 が足す)。
	default:
		return false, fmt.Errorf("open Preferences (%s): %w", path, err)
	}

	net, _ := prefs["net"].(map[string]any)
	if net == nil {
		if _, exists := prefs["net"]; exists {
			return false, fmt.Errorf("unexpected net value in Preferences (%s)", path)
		}
		net = map[string]any{}
	}
	if cur, ok := net["network_prediction_options"].(json.Number); ok && cur.String() == fmt.Sprint(networkPredictionDisabled) {
		return false, nil
	}
	net["network_prediction_options"] = networkPredictionDisabled
	prefs["net"] = net

	out, err := json.Marshal(prefs)
	if err != nil {
		return false, fmt.Errorf("encode Preferences: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("create profile folder: %w", err)
	}
	// 書きかけのファイルが残らないよう、一時ファイルに書いてから置き換える。
	tmp := path + ".mexploid-tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return false, fmt.Errorf("write temporary Preferences: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return false, fmt.Errorf("replace Preferences: %w", err)
	}
	return true, nil
}
