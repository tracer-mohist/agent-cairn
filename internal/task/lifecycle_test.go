package task_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func setupWS(t *testing.T) (*root.Workspace, *task.Service) {
	t.Helper()
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(dir, "projects", "billing")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	return ws, &task.Service{WS: ws, Lock: lock.NewProvider()}
}

func TestLifecycleHappyPath(t *testing.T) {
	ws, svc := setupWS(t)
	loc, err := svc.Create("T-001", "", []string{"billing"})
	if err != nil {
		t.Fatal(err)
	}
	if loc.Meta.Status != schema.TaskActive {
		t.Fatalf("status=%s", loc.Meta.Status)
	}
	if _, err := svc.Join("T-001", "impl", "implementation"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Complete("T-001"); err == nil {
		t.Fatal("expected agents_joined conflict")
	}
	if _, err := svc.Leave("T-001", "impl", false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Complete("T-001"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Archive("T-001"); err != nil {
		t.Fatal(err)
	}
	loc, err = task.Find(ws.Root, "T-001")
	if err != nil {
		t.Fatal(err)
	}
	if !loc.Archived || loc.Meta.Status != schema.TaskCompleted {
		t.Fatalf("archived=%v status=%s", loc.Archived, loc.Meta.Status)
	}
	if _, err := svc.Restore("T-001"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reopen("T-001"); err != nil {
		t.Fatal(err)
	}
}

func TestNestedArchiveRestore(t *testing.T) {
	_, svc := setupWS(t)
	if _, err := svc.Create("parent", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create("child", "parent", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Complete("parent"); err == nil {
		t.Fatal("expected active children")
	}
	if _, err := svc.Cancel("child", "stop"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Complete("parent"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Archive("child"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Archive("parent"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Restore("child"); err == nil {
		t.Fatal("expected parent_archived/missing")
	}
	if _, err := svc.Restore("parent"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Restore("child"); err != nil {
		t.Fatal(err)
	}
}

func TestDuplicateCreateConflict(t *testing.T) {
	_, svc := setupWS(t)
	if _, err := svc.Create("T-1", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create("T-1", "", nil); err == nil {
		t.Fatal("expected conflict")
	}
}

func TestRoleConflict(t *testing.T) {
	_, svc := setupWS(t)
	if _, err := svc.Create("T-1", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-1", "a", "r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-1", "a", "r1"); err != nil {
		t.Fatal(err) // idempotent
	}
	if _, err := svc.Join("T-1", "a", "r2"); err == nil {
		t.Fatal("expected role conflict")
	}
}
