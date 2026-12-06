package task_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func TestAllDescendantsDetectsParentCycle(t *testing.T) {
	ws, _ := setupWS(t)
	a := filepath.Join(ws.Root, "work", "A")
	b := filepath.Join(ws.Root, "work", "B")
	if err := os.MkdirAll(a, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(b, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTaskMeta(t, a, task.Meta{
		SchemaVersion: schema.SchemaVersion,
		ID:            "A",
		Status:        schema.TaskActive,
		Parent:        "B",
		CreatedAt:     "t",
		UpdatedAt:     "t",
	})
	writeTaskMeta(t, b, task.Meta{
		SchemaVersion: schema.SchemaVersion,
		ID:            "B",
		Status:        schema.TaskActive,
		Parent:        "A",
		CreatedAt:     "t",
		UpdatedAt:     "t",
	})
	_, err := task.AllDescendants(ws.Root, "A")
	se, ok := err.(*schema.Error)
	if !ok || se.Code != "parent_cycle" {
		t.Fatalf("want parent_cycle, got %v", err)
	}
}

func TestParentCyclesReportsLoop(t *testing.T) {
	ws, _ := setupWS(t)
	a := filepath.Join(ws.Root, "work", "A")
	b := filepath.Join(ws.Root, "work", "B")
	if err := os.MkdirAll(a, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(b, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTaskMeta(t, a, task.Meta{
		SchemaVersion: schema.SchemaVersion,
		ID:            "A",
		Status:        schema.TaskActive,
		Parent:        "B",
		CreatedAt:     "t",
		UpdatedAt:     "t",
	})
	writeTaskMeta(t, b, task.Meta{
		SchemaVersion: schema.SchemaVersion,
		ID:            "B",
		Status:        schema.TaskActive,
		Parent:        "A",
		CreatedAt:     "t",
		UpdatedAt:     "t",
	})
	locs, err := task.Scan(ws.Root)
	if err != nil {
		t.Fatal(err)
	}
	cycles := task.ParentCycles(locs)
	if len(cycles) != 1 {
		t.Fatalf("cycles=%v", cycles)
	}
	if len(cycles[0]) < 3 {
		t.Fatalf("cycle too short: %v", cycles[0])
	}
}

func writeTaskMeta(t *testing.T, dir string, m task.Meta) {
	t.Helper()
	if err := task.WriteMeta(dir, m); err != nil {
		t.Fatal(err)
	}
}
