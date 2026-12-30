package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// fileLogger は Data\error.log に追記するだけの簡単なロガー(例外・フォールバック時の原因追跡用)。
type fileLogger struct {
	mu   sync.Mutex
	path string
}

func newFileLogger(path string) *fileLogger { return &fileLogger{path: path} }

// Printf は時刻付きで1行(以上)を追記する。ログ出力自体の失敗は、これ以上できることがないため無視する。
func (l *fileLogger) Printf(format string, args ...any) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}
