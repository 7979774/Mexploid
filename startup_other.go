//go:build !windows

package main

import "errors"

// systemStartupRegistry は、Windows 以外では何もしない(スタートアップ登録は Windows の機能)。
type systemStartupRegistry struct{}

func (systemStartupRegistry) Supported() bool { return false }

func (systemStartupRegistry) Get(string) (string, bool, error) { return "", false, nil }

func (systemStartupRegistry) Set(string, string) error {
	return errors.New("startup registration is not supported on this OS")
}

func (systemStartupRegistry) Delete(string) error { return nil }
