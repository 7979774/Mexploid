//go:build windows

package scan

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
)

func TestScan_HiddenAttribute(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "visible.mp4"), 1)
	hidden := filepath.Join(root, "hidden.mp4")
	touch(t, hidden, 1)
	p, _ := syscall.UTF16PtrFromString(hidden)
	if err := syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}

	res, _ := Scan(context.Background(), []string{root}, Options{IncludeHidden: false}, nil)
	if got := names(res, root); len(got) != 1 || got[0] != "visible.mp4" {
		t.Fatalf("IncludeHidden=false: %v", got)
	}
	res, _ = Scan(context.Background(), []string{root}, Options{IncludeHidden: true}, nil)
	if got := names(res, root); len(got) != 2 {
		t.Fatalf("IncludeHidden=true: %v", got)
	}
}
