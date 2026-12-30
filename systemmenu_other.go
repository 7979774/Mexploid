//go:build !windows

package main

// showSystemMenu は Windows 以外では何もしない(システムメニューは Windows の機能)。
func showSystemMenu() error { return nil }

// postNcRightClick は Windows 以外では何もしない。
func postNcRightClick(hit int) error { return nil }
