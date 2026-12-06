//go:build unix

package lock

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"golang.org/x/sys/unix"
)

type unixProvider struct{}

func NewProvider() Provider {
	return unixProvider{}
}

type unixLock struct {
	path string
	file *os.File
}

func (l *unixLock) Path() string { return l.path }

func (l *unixLock) Release() error {
	if l.file == nil {
		return nil
	}
	_ = unix.Flock(int(l.file.Fd()), unix.LOCK_UN)
	err := l.file.Close()
	l.file = nil
	return err
}

func (unixProvider) Acquire(path string) (Lock, error) {
	return acquireUnix(path, true)
}

func (unixProvider) TryAcquire(path string) (Lock, error) {
	return acquireUnix(path, false)
}

func acquireUnix(path string, blocking bool) (Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	how := unix.LOCK_EX
	if !blocking {
		how |= unix.LOCK_NB
	}
	if err := unix.Flock(int(f.Fd()), how); err != nil {
		_ = f.Close()
		return nil, schema.Conflict("lock_busy", fmt.Sprintf("resource is locked: %s", path), map[string]any{
			"lock": path,
		})
	}
	return &unixLock{path: path, file: f}, nil
}
