package lock_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestResourcePathHelpers(t *testing.T) {
	root := t.TempDir()
	task := lock.TaskLock(root, "T1")
	agent := lock.AgentLock(root, "T1", "a")
	path := lock.PathLock(root, filepath.Join("inbox", "brief.txt"))
	id := lock.IDLock(root, "T1")
	for _, p := range []string{task, agent, path, id} {
		if filepath.Ext(p) != ".lock" {
			t.Fatalf("expected .lock suffix: %s", p)
		}
		if !filepath.IsAbs(p) {
			t.Fatalf("expected abs lock path: %s", p)
		}
	}
}

func TestMultiAcquireSortedAndRelease(t *testing.T) {
	root := t.TempDir()
	lp := lock.NewProvider()
	a := lock.TaskLock(root, "B")
	b := lock.TaskLock(root, "A")
	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(a, b, a); err != nil {
		t.Fatal(err)
	}
	if err := multi.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestTryAcquireBusy(t *testing.T) {
	root := t.TempDir()
	lp := lock.NewProvider()
	path := lock.TaskLock(root, "busy")
	held, err := lp.Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()

	var wg sync.WaitGroup
	wg.Add(1)
	errCh := make(chan error, 1)
	go func() {
		defer wg.Done()
		_, err := lp.TryAcquire(path)
		errCh <- err
	}()
	wg.Wait()
	err = <-errCh
	if err == nil {
		t.Fatal("expected lock_busy")
	}
	if se := schema.AsError(err); se.Code != "lock_busy" {
		t.Fatalf("code=%s", se.Code)
	}
}
