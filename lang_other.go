//go:build !windows

package main

import "os"

// osUILanguage は、環境変数 LANG("ja_JP.UTF-8" など)を返す。
func osUILanguage() string { return os.Getenv("LANG") }
