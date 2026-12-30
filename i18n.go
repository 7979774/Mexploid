package main

import (
	"fmt"
	"strings"
)

// 画面の言語の設定値。"auto" は OS の表示言語に合わせる(日本語なら日本語、それ以外は英語)。
const (
	langAuto = "auto"
	langJa   = "ja"
	langEn   = "en"
)

// validLanguage は、言語の設定値として受け付けるか。
func validLanguage(s string) bool { return s == langAuto || s == langJa || s == langEn }

// resolveLanguage は、設定値 setting を、実際に使う言語(ja / en)にする。osLang は OS の表示言語("ja-JP" など)。
func resolveLanguage(setting, osLang string) string {
	switch setting {
	case langJa, langEn:
		return setting
	}
	if strings.HasPrefix(strings.ToLower(osLang), "ja") {
		return langJa
	}
	return langEn
}

// languageSetting は、保存されている言語の設定値を返す(未設定・不正なら auto)。
func (a *App) languageSetting() string {
	v, _, _ := a.store.GetSetting(keyLanguage)
	if !validLanguage(v) {
		return langAuto
	}
	return v
}

// applyLanguage は、設定値から実際に使う言語を決めて、Go 側の文言(トレイ・ダイアログ・エラー)に反映する。
func (a *App) applyLanguage(setting string) {
	a.lang.Store(resolveLanguage(setting, osUILanguage()))
	a.updateTrayLabels()
}

// tr は、いまの言語に合わせて ja か en を返す。
func (a *App) tr(ja, en string) string {
	if l, _ := a.lang.Load().(string); l == langEn {
		return en
	}
	return ja
}

// SetLanguage は、画面の言語の設定("auto" / "ja" / "en")を保存して、Go 側の文言にも反映する。
func (a *App) SetLanguage(setting string) error {
	if !validLanguage(setting) {
		return fmt.Errorf("unknown language: %q", setting)
	}
	if err := a.store.SetSetting(keyLanguage, setting); err != nil {
		return err
	}
	a.applyLanguage(setting)
	return nil
}
