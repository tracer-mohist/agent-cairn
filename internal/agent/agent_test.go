package agent_test

import (
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestCreateLeaveRejoinAndRole(t *testing.T) {
	taskDir := t.TempDir()
	m, err := agent.CreateNew(taskDir, "impl", "implementation")
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != schema.AgentJoined || m.Role != "implementation" {
		t.Fatalf("meta=%+v", m)
	}
	if !fsx.Exists(filepath.Join(agent.Dir(taskDir, "impl"), schema.DirArtifacts)) {
		t.Fatal("expected artifacts dir")
	}
	// Idempotent same role.
	again, err := agent.CreateNew(taskDir, "impl", "implementation")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != m.ID {
		t.Fatalf("idempotent id mismatch")
	}
	if _, err := agent.CreateNew(taskDir, "impl", "reviewer"); err == nil {
		t.Fatal("expected role_conflict")
	} else if se := schema.AsError(err); se.Code != "role_conflict" {
		t.Fatalf("code=%s", se.Code)
	}
	left, err := agent.Leave(taskDir, "impl")
	if err != nil {
		t.Fatal(err)
	}
	if left.Status != schema.AgentLeft || left.LeftAt == "" {
		t.Fatalf("left=%+v", left)
	}
	// Leave is idempotent.
	if _, err := agent.Leave(taskDir, "impl"); err != nil {
		t.Fatal(err)
	}
	rejoined, err := agent.CreateNew(taskDir, "impl", "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if rejoined.Status != schema.AgentJoined || rejoined.Role != "reviewer" || rejoined.LeftAt != "" {
		t.Fatalf("rejoin=%+v", rejoined)
	}
	updated, err := agent.SetRole(taskDir, "impl", "owner")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Role != "owner" {
		t.Fatalf("role=%s", updated.Role)
	}
	joined, err := agent.Joined(taskDir)
	if err != nil || len(joined) != 1 {
		t.Fatalf("joined=%v err=%v", joined, err)
	}
}

func TestCreateRejectsInvalidID(t *testing.T) {
	_, err := agent.CreateNew(t.TempDir(), "../evil", "r")
	if err == nil {
		t.Fatal("expected invalid id")
	}
	if se := schema.AsError(err); se.Code != "invalid_id" {
		t.Fatalf("code=%s", se.Code)
	}
}

func TestLeaveMissingAgent(t *testing.T) {
	_, err := agent.Leave(t.TempDir(), "missing")
	if err == nil {
		t.Fatal("expected agent_not_found")
	}
	if se := schema.AsError(err); se.Code != "agent_not_found" {
		t.Fatalf("code=%s", se.Code)
	}
}
