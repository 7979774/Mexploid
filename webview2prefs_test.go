package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func readPrefs(t *testing.T, dir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(webview2PrefsPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func writePrefs(t *testing.T, dir, body string) {
	t.Helper()
	p := webview2PrefsPath(dir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func predictionValue(m map[string]any) string {
	net, _ := m["net"].(map[string]any)
	if v, ok := net["network_prediction_options"].(json.Number); ok {
		return v.String()
	}
	return ""
}

// 初めての起動(ファイルが無い)ときは、このキーだけのファイルを作る。
func TestDisableWebView2NetworkPrediction_NewFile(t *testing.T) {
	dir := t.TempDir()
	wrote, err := disableWebView2NetworkPrediction(dir)
	if err != nil || !wrote {
		t.Fatalf("wrote=%v err=%v", wrote, err)
	}
	if got := predictionValue(readPrefs(t, dir)); got != "2" {
		t.Fatalf("got %q", got)
	}
}

// ほかの設定と大きな整数の桁を残したまま、キーだけを書き換える。
func TestDisableWebView2NetworkPrediction_KeepsOtherKeys(t *testing.T) {
	dir := t.TempDir()
	writePrefs(t, dir, `{"browser":{"x":1},"big":13412345678901234567,"net":{"other":"a","network_prediction_options":0}}`)
	wrote, err := disableWebView2NetworkPrediction(dir)
	if err != nil || !wrote {
		t.Fatalf("wrote=%v err=%v", wrote, err)
	}
	m := readPrefs(t, dir)
	if got := predictionValue(m); got != "2" {
		t.Fatalf("got %q", got)
	}
	if m["big"].(json.Number).String() != "13412345678901234567" {
		t.Fatalf("big = %v", m["big"])
	}
	if m["net"].(map[string]any)["other"] != "a" {
		t.Fatalf("net.other lost: %v", m["net"])
	}
	if _, ok := m["browser"].(map[string]any); !ok {
		t.Fatalf("browser lost")
	}
}

// すでに切ってあるときは書かない。
func TestDisableWebView2NetworkPrediction_AlreadyDisabled(t *testing.T) {
	dir := t.TempDir()
	writePrefs(t, dir, `{"net":{"network_prediction_options":2}}`)
	wrote, err := disableWebView2NetworkPrediction(dir)
	if err != nil || wrote {
		t.Fatalf("wrote=%v err=%v", wrote, err)
	}
}

// 壊れたファイルは触らずにエラーを返す。
func TestDisableWebView2NetworkPrediction_BrokenFile(t *testing.T) {
	dir := t.TempDir()
	writePrefs(t, dir, `{broken`)
	if _, err := disableWebView2NetworkPrediction(dir); err == nil {
		t.Fatal("expected error")
	}
	data, _ := os.ReadFile(webview2PrefsPath(dir))
	if string(data) != `{broken` {
		t.Fatalf("file changed: %q", data)
	}
}
