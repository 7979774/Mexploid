//go:build windows

package scan

import (
	"io/fs"
	"syscall"
)

// isHidden は Windows の隠し属性(FILE_ATTRIBUTE_HIDDEN)を見る。
func isHidden(path string, _ fs.DirEntry) bool {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := syscall.GetFileAttributes(p)
	if err != nil {
		return false
	}
	return attrs&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}
