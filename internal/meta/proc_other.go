//go:build !windows

package meta

import "os/exec"

func hideWindow(_ *exec.Cmd) {}
