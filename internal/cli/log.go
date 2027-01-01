package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// logger mirrors user-facing messages to stderr and appends them to svm.log.
type logger struct {
	errOut io.Writer
	dir    string

	mu   sync.Mutex
	file *os.File
}

func newLogger(errOut io.Writer, dir string) *logger {
	if dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	return &logger{errOut: errOut, dir: dir}
}

func (l *logger) Logf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if l == nil {
		return
	}
	if l.errOut != nil {
		fmt.Fprint(l.errOut, msg)
	}
	if l.dir == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		f, err := os.OpenFile(filepath.Join(l.dir, "svm.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return
		}
		l.file = f
	}
	fmt.Fprintf(l.file, "%s %s", time.Now().Format(time.RFC3339), msg)
}
