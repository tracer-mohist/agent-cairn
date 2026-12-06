package recover_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/recover"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/tx"
)

func TestRecoverRefusesOutsideDest(t *testing.T) {
	wsDir := t.TempDir()
	ws, _, err := root.Init(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "outside-victim")
	if err := os.MkdirAll(victim, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(victim, "marker")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := map[string]any{
		"id":         "evil-outside",
		"op":         "task_create",
		"status":     "pending",
		"stage":      "dir_created",
		"created_at": "t",
		"updated_at": "t",
		"payload":    map[string]any{"id": "x", "dest": victim},
	}
	b, _ := json.Marshal(rec)
	txDir := filepath.Join(wsDir, schema.DirLayout, schema.DirTx)
	if err := os.MkdirAll(txDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(txDir, "evil-outside.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	data, err := recover.Run(ws, false)
	if err != nil {
		t.Fatal(err)
	}
	actions := data["actions"].([]map[string]any)
	if len(actions) != 1 {
		t.Fatalf("actions=%v", actions)
	}
	if actions[0]["decision"] != "stop_ambiguous" {
		t.Fatalf("decision=%v want stop_ambiguous", actions[0]["decision"])
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("outside victim must survive recover: %v", err)
	}
	pending, err := tx.ListPending(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending should remain until manual resolution, got %d", len(pending))
	}
}

func TestRecoverAgentJoinOrphan(t *testing.T) {
	wsDir := t.TempDir()
	ws, _, err := root.Init(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(wsDir, "work", "T1")
	agentDir := filepath.Join(taskDir, "agents", "bot")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec, err := tx.Begin(wsDir, "agent_join", map[string]any{
		"task":  "T1",
		"agent": "bot",
		"dest":  agentDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.SetStage(wsDir, rec, "agents_dir")
	data, err := recover.Run(ws, false)
	if err != nil {
		t.Fatal(err)
	}
	actions := data["actions"].([]map[string]any)
	if len(actions) != 1 || actions[0]["decision"] != "rollback_remove_dir" {
		t.Fatalf("actions=%v", actions)
	}
	if _, err := os.Stat(agentDir); !os.IsNotExist(err) {
		t.Fatal("orphan agent dir should be removed")
	}
	pending, err := tx.ListPending(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending left: %d", len(pending))
	}
}

func TestRecoverAgentJoinCommitsWhenMetaPresent(t *testing.T) {
	wsDir := t.TempDir()
	ws, _, err := root.Init(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	agentDir := filepath.Join(wsDir, "work", "T1", "agents", "bot")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := "schema_version = 1\nid = \"bot\"\nrole = \"member\"\nstatus = \"joined\"\njoined_at = \"t\"\n"
	if err := os.WriteFile(filepath.Join(agentDir, schema.FileAgent), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	rec, err := tx.Begin(wsDir, "agent_join", map[string]any{
		"task":  "T1",
		"agent": "bot",
		"dest":  agentDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.SetStage(wsDir, rec, "agents_dir")
	data, err := recover.Run(ws, false)
	if err != nil {
		t.Fatal(err)
	}
	actions := data["actions"].([]map[string]any)
	if len(actions) != 1 || actions[0]["decision"] != "commit" {
		t.Fatalf("actions=%v", actions)
	}
	if _, err := os.Stat(filepath.Join(agentDir, schema.FileAgent)); err != nil {
		t.Fatal("agent meta must survive commit recovery")
	}
	pending, err := tx.ListPending(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending left: %d", len(pending))
	}
}

func TestRecoverStillRemovesInWorkspaceOrphan(t *testing.T) {
	wsDir := t.TempDir()
	ws, _, err := root.Init(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(wsDir, "work", "orphan")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	rec, err := tx.Begin(wsDir, "task_create", map[string]any{"id": "orphan", "dest": dest})
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.SetStage(wsDir, rec, "dir_created")
	if _, err := recover.Run(ws, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("in-workspace orphan should still be removed")
	}
}
