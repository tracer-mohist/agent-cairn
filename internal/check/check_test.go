package check_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/check"
	"github.com/tracer-mohist/agent-cairn/internal/root"
)

func TestCheckReportsParentCycle(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"A", "B"} {
		d := filepath.Join(dir, "work", id)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	parent := map[string]string{"A": "B", "B": "A"}
	for id, p := range parent {
		body := "schema_version = 1\nid = \"" + id + "\"\nstatus = \"active\"\nparent = \"" + p + "\"\nprojects = []\ncreated_at = \"t\"\nupdated_at = \"t\"\n"
		if err := os.WriteFile(filepath.Join(dir, "work", id, "task.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := check.Run(ws, "")
	if err != nil {
		t.Fatal(err)
	}
	if data["ok"].(bool) {
		t.Fatal("expected check failure for parent cycle")
	}
	found := false
	for _, raw := range data["issues"].([]check.Issue) {
		if raw.Code == "parent_cycle" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("issues=%v missing parent_cycle", data["issues"])
	}
}

func TestCheckReportsCorruptTaskTOML(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "work", "BAD")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "task.toml"), []byte("{{{ not toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := check.Run(ws, "")
	if err != nil {
		t.Fatal(err)
	}
	if data["ok"].(bool) {
		t.Fatal("expected check failure for corrupt task.toml")
	}
	if data["errors"].(int) < 1 {
		t.Fatalf("errors=%v", data["errors"])
	}
	found := false
	for _, raw := range data["issues"].([]check.Issue) {
		if raw.Code == "task_meta_invalid" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("issues=%v missing task_meta_invalid", data["issues"])
	}
}
