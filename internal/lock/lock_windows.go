//go:build windows

package lock

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"golang.org/x/sys/windows"
)

type windowsProvider struct{}

func NewProvider() Provider {
	return windowsProvider{}
}

type winLock struct {
	path string
	file *os.File
}

func (l *winLock) Path() string { return l.path }

func (l *winLock) Release() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (windowsProvider) Acquire(path string) (Lock, error) {
	return acquireWindows(path, true)
}

func (windowsProvider) TryAcquire(path string) (Lock, error) {
	return acquireWindows(path, false)
}

func acquireWindows(path string, blocking bool) (Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, schema.Conflict("lock_busy", fmt.Sprintf("resource is locked: %s", path), map[string]any{
			"lock": path,
		})
	}
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK)
	if !blocking {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	var ol windows.Overlapped
	err = windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &ol)
	if err != nil {
		_ = f.Close()
		return nil, schema.Conflict("lock_busy", fmt.Sprintf("resource is locked: %s", path), map[string]any{
			"lock": path,
		})
	}
	return &winLock{path: path, file: f}, nil
}
