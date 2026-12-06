package check_test

import (
	"testing"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/check"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/resource"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func TestCheckResourceConflictIssue(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := &task.Service{WS: ws, Lock: lock.NewProvider()}
	if _, err := svc.Create("T-chk", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-chk", "a1", "r"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-chk", "a2", "r"); err != nil {
		t.Fatal(err)
	}
	loc, _ := task.Find(ws.Root, "T-chk")
	now := time.Now().UTC()
	exp := now.Add(time.Hour).Format(time.RFC3339)
	claimed := now.Format(time.RFC3339)
	for _, id := range []string{"a1", "a2"} {
		ag, _ := agent.Read(loc.AbsDir, id)
		ag.Uses = []agent.Use{{
			Path: "shared/api.md", Mode: resource.ModeExclusive,
			ClaimedAt: claimed, ExpiresAt: exp, State: resource.StateActive,
		}}
		if err := agent.Write(loc.AbsDir, ag); err != nil {
			t.Fatal(err)
		}
	}
	data, err := check.Run(ws, "")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := data["ok"].(bool); ok {
		t.Fatal("expected check not ok due to resource_conflict")
	}
	issues, ok := data["issues"].([]check.Issue)
	if !ok {
		t.Fatalf("issues type %T", data["issues"])
	}
	found := false
	for _, iss := range issues {
		if iss.Code == "resource_conflict" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected resource_conflict; issues=%v", issues)
	}
}
