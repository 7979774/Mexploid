//go:build !windows

package scan

import (
	"io/fs"
	"strings"
)

// isHidden は Windows 以外ではドット始まりを隠しとみなす。
func isHidden(_ string, e fs.DirEntry) bool {
	return strings.HasPrefix(e.Name(), ".")
}
