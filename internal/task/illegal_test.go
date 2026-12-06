package task_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestNoJoinOnArchivedOrCompleted(t *testing.T) {
	_, svc := setupWS(t)
	if _, err := svc.Create("T-x", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Complete("T-x"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-x", "a", "r"); err == nil {
		t.Fatal("expected join on completed to fail")
	}
	if _, err := svc.Archive("T-x"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-x", "a", "r"); err == nil {
		t.Fatal("expected join on archived to fail")
	}
	if _, err := svc.Create("child", "T-x", nil); err == nil {
		t.Fatal("expected child create on archived parent to fail")
	}
}

func TestCancelRequiresLeave(t *testing.T) {
	_, svc := setupWS(t)
	if _, err := svc.Create("T-c", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-c", "bot", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cancel("T-c", "nope"); err == nil {
		t.Fatal("expected cancel blocked by joined agent")
	}
	if _, err := svc.Leave("T-c", "bot", false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cancel("T-c", "done"); err != nil {
		t.Fatal(err)
	}
}

func TestArchiveRequiresTerminalStatus(t *testing.T) {
	_, svc := setupWS(t)
	if _, err := svc.Create("T-act", "", nil); err != nil {
		t.Fatal(err)
	}
	err := mustErr(t, func() error {
		_, e := svc.Archive("T-act")
		return e
	})
	if se, ok := err.(*schema.Error); ok {
		if se.ExitCode != schema.ExitConflict && se.ExitCode != schema.ExitValidation {
			t.Fatalf("unexpected exit %d", se.ExitCode)
		}
	}
}

func TestParentArchiveRefusesNestedDescendants(t *testing.T) {
	ws, svc := setupWS(t)
	if _, err := svc.Create("P", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create("C", "P", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cancel("C", "done"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Complete("P"); err != nil {
		t.Fatal(err)
	}
	err := mustErr(t, func() error {
		_, e := svc.Archive("P")
		return e
	})
	se, ok := err.(*schema.Error)
	if !ok || se.Code != "nested_descendants" {
		t.Fatalf("want nested_descendants, got %v", err)
	}
	// After archiving child flat, parent archive succeeds.
	if _, err := svc.Archive("C"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Archive("P"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws.Root, "archive", "C", "task.toml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws.Root, "archive", "P", "task.toml")); err != nil {
		t.Fatal(err)
	}
}

func mustErr(t *testing.T, fn func() error) error {
	t.Helper()
	err := fn()
	if err == nil {
		t.Fatal("expected error")
	}
	return err
}
