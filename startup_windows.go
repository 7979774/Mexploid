//go:build windows

package main

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// runKeyPath は、ログイン時に自動で起動するものを登録する、ユーザーごとのレジストリキー。
const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// systemStartupRegistry は、HKCU の Run キーを使うスタートアップ登録。
// keyPath を空にすると、本物の Run キー(テストでは、別のキーに向ける)。
type systemStartupRegistry struct{ keyPath string }

func (r systemStartupRegistry) path() string {
	if r.keyPath != "" {
		return r.keyPath
	}
	return runKeyPath
}

func (systemStartupRegistry) Supported() bool { return true }

func (r systemStartupRegistry) Get(name string) (string, bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, r.path(), registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("open registry key: %w", err)
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read registry value: %w", err)
	}
	return v, true, nil
}

func (r systemStartupRegistry) Set(name, command string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, r.path(), registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open registry key: %w", err)
	}
	defer k.Close()
	if err := k.SetStringValue(name, command); err != nil {
		return fmt.Errorf("write registry value: %w", err)
	}
	return nil
}

func (r systemStartupRegistry) Delete(name string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, r.path(), registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open registry key: %w", err)
	}
	defer k.Close()
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("delete registry value: %w", err)
	}
	return nil
}
