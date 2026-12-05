package tx_test

import (
	"os"
	"path/filepath"
	"testing"

	"agents-workspace/internal/recover"
	"agents-workspace/internal/root"
	"agents-workspace/internal/tx"
)

func TestRecoverOrphanTaskDir(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "work", "orphan")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	rec, err := tx.Begin(dir, "task_create", map[string]any{"id": "orphan", "dest": dest})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.SetStage(dir, rec, "dir_created")
	data, err := recover.Run(ws, false)
	if err != nil {
		t.Fatal(err)
	}
	if data["pending"].(int) != 1 {
		// after recover pending should be processed; list pending again
	}
	pending, err := tx.ListPending(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending left: %d", len(pending))
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("orphan dir should be removed")
	}
}
