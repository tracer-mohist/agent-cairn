package task_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/promote"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func TestConcurrentCreateSameID(t *testing.T) {
	ws, svc := setupWS(t)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Create("SAME", "", nil)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	var ok, fail int
	for err := range errs {
		if err == nil {
			ok++
		} else {
			fail++
		}
	}
	if ok != 1 || fail != 1 {
		t.Fatalf("ok=%d fail=%d", ok, fail)
	}
	if _, err := task.Find(ws.Root, "SAME"); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentPromoteSameDest(t *testing.T) {
	ws, svc := setupWS(t)
	if _, err := svc.Create("T-p", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-p", "a1", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-p", "a2", "r"); err != nil {
		t.Fatal(err)
	}
	art1 := filepath.Join(ws.Root, "work", "T-p", "agents", "a1", "artifacts", "x.txt")
	art2 := filepath.Join(ws.Root, "work", "T-p", "agents", "a2", "artifacts", "y.txt")
	if err := os.WriteFile(art1, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(art2, []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	lp := lock.NewProvider()
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	run := func(agent, src string) {
		defer wg.Done()
		_, err := promote.Run(ws, lp, "T-p", agent, src, "shared/out.txt", false)
		errs <- err
	}
	wg.Add(2)
	go run("a1", "x.txt")
	go run("a2", "y.txt")
	wg.Wait()
	close(errs)
	var ok, fail int
	for err := range errs {
		if err == nil {
			ok++
		} else {
			fail++
		}
	}
	if ok != 1 || fail != 1 {
		t.Fatalf("ok=%d fail=%d", ok, fail)
	}
	b, err := os.ReadFile(filepath.Join(ws.Root, "shared", "out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 {
		t.Fatal("empty dest")
	}
}

func TestLockBusySecondAcquire(t *testing.T) {
	ws, _ := setupWS(t)
	lockPath := lock.TaskLock(ws.Root, "held")
	lp := lock.NewProvider()
	l, err := lp.Acquire(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	if _, err := lp.TryAcquire(lockPath); err == nil {
		t.Fatal("expected lock_busy")
	}
}

func TestConcurrentJoinDifferentAgents(t *testing.T) {
	_, svc := setupWS(t)
	if _, err := svc.Create("T-j", "", nil); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, a := range []string{"x", "y"} {
		wg.Add(1)
		go func(agent string) {
			defer wg.Done()
			_, err := svc.Join("T-j", agent, "r")
			errs <- err
		}(a)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}
