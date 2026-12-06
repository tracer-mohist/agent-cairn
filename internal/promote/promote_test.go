package promote_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/promote"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func TestDryRunDoesNotCreateOutput(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := &task.Service{WS: ws, Lock: lock.NewProvider()}
	if _, err := svc.Create("T1", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T1", "a", "r"); err != nil {
		t.Fatal(err)
	}
	art := filepath.Join(dir, "work", "T1", "agents", "a", "artifacts", "x.txt")
	if err := os.WriteFile(art, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "work", "T1", "output")
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatal("output should not exist before dry-run")
	}
	_, err = promote.Run(ws, lock.NewProvider(), "T1", "a", "x.txt", "work/T1/output/x.txt", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatal("dry-run must not create output/")
	}
}
