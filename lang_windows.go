//go:build windows

package main

import "golang.org/x/sys/windows"

// osUILanguage は、Windows の表示言語("ja-JP" など)を返す。取れなければ空文字。
func osUILanguage() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return ""
	}
	return langs[0]
}
