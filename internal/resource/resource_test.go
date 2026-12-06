package resource_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/promote"
	"github.com/tracer-mohist/agent-cairn/internal/resource"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func setup(t *testing.T) (*root.Workspace, *task.Service, lock.Provider) {
	t.Helper()
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	lp := lock.NewProvider()
	svc := &task.Service{WS: ws, Lock: lp}
	if _, err := svc.Create("T-1", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-1", "a1", "impl"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-1", "a2", "impl"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "shared", "api.md"), []byte("api"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "shared", "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "shared", "docs", "x.md"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "shared", "ab"), []byte("ab"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "shared", "a"), []byte("a"), 0o644)
	return ws, svc, lp
}

func mustUse(t *testing.T, ws *root.Workspace, lp lock.Provider, agent, path, mode string) {
	t.Helper()
	_, err := resource.Use(ws, lp, "T-1", agent, path, resource.UseOpts{Mode: mode})
	if err != nil {
		t.Fatalf("use %s %s %s: %v", agent, mode, path, err)
	}
}

func codeOf(err error) string {
	if err == nil {
		return ""
	}
	return schema.AsError(err).Code
}

func TestR1TwoReadersOK(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeRead)
	mustUse(t, ws, lp, "a2", "shared/api.md", resource.ModeRead)
}

func TestR2ReadThenForeignExclusive(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeRead)
	_, err := resource.Use(ws, lp, "T-1", "a2", "shared/api.md", resource.UseOpts{Mode: resource.ModeExclusive})
	if codeOf(err) != "resource_conflict" {
		t.Fatalf("code=%s err=%v", codeOf(err), err)
	}
}

func TestR3ExclusiveThenForeign(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeExclusive)
	_, err := resource.Use(ws, lp, "T-1", "a2", "shared/api.md", resource.UseOpts{Mode: resource.ModeRead})
	if codeOf(err) != "resource_conflict" {
		t.Fatalf("code=%s", codeOf(err))
	}
}

func TestR4ParentExclusiveVsChildRead(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/docs", resource.ModeExclusive)
	_, err := resource.Use(ws, lp, "T-1", "a2", "shared/docs/x.md", resource.UseOpts{Mode: resource.ModeRead})
	if codeOf(err) != "resource_conflict" {
		t.Fatalf("code=%s", codeOf(err))
	}
	// reverse
	ws2, _, lp2 := setup(t)
	mustUse(t, ws2, lp2, "a1", "shared/docs/x.md", resource.ModeRead)
	_, err = resource.Use(ws2, lp2, "T-1", "a2", "shared/docs", resource.UseOpts{Mode: resource.ModeExclusive})
	if codeOf(err) != "resource_conflict" {
		t.Fatalf("reverse code=%s", codeOf(err))
	}
}

func TestR5SiblingPrefixNoConflict(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/ab", resource.ModeExclusive)
	mustUse(t, ws, lp, "a2", "shared/a", resource.ModeExclusive)
}

func TestR6ClaimLayoutRejected(t *testing.T) {
	ws, _, lp := setup(t)
	_, err := resource.Use(ws, lp, "T-1", "a1", ".layout/locks/x", resource.UseOpts{Mode: resource.ModeRead})
	if codeOf(err) != "resource_path_invalid" {
		t.Fatalf("code=%s", codeOf(err))
	}
}

func TestR7ClaimOutsideWorkspace(t *testing.T) {
	ws, _, lp := setup(t)
	_, err := resource.Use(ws, lp, "T-1", "a1", "/etc/passwd", resource.UseOpts{Mode: resource.ModeRead})
	if codeOf(err) != "resource_path_invalid" {
		t.Fatalf("code=%s", codeOf(err))
	}
}

func TestR8ExpireThenForeignExclusiveOK(t *testing.T) {
	ws, svc, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeExclusive)
	// Plant expired claim
	loc, err := task.Find(ws.Root, "T-1")
	if err != nil {
		t.Fatal(err)
	}
	ag, err := agent.Read(loc.AbsDir, "a1")
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	ag.Uses[0].ExpiresAt = past
	ag.Uses[0].State = resource.StateActive
	if err := agent.Write(loc.AbsDir, ag); err != nil {
		t.Fatal(err)
	}
	data, err := resource.List(ws, resource.ListFilters{AgentID: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := data["claims"].([]map[string]any)
	if !ok || len(raw) != 1 || raw[0]["state"] != resource.StateStale {
		t.Fatalf("claims=%v", data["claims"])
	}
	mustUse(t, ws, lp, "a2", "shared/api.md", resource.ModeExclusive)
	_ = svc
}

func TestR9StaleRenewWithForeignActive(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeExclusive)
	loc, _ := task.Find(ws.Root, "T-1")
	ag, _ := agent.Read(loc.AbsDir, "a1")
	ag.Uses[0].ExpiresAt = time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	_ = agent.Write(loc.AbsDir, ag)
	mustUse(t, ws, lp, "a2", "shared/api.md", resource.ModeExclusive)
	_, err := resource.Renew(ws, lp, "T-1", "a1", "shared/api.md", resource.UseOpts{})
	if codeOf(err) != "resource_conflict" {
		t.Fatalf("code=%s", codeOf(err))
	}
}

func TestR10RenewExtends(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeRead)
	loc, _ := task.Find(ws.Root, "T-1")
	before, _ := agent.Read(loc.AbsDir, "a1")
	oldExp := before.Uses[0].ExpiresAt
	time.Sleep(10 * time.Millisecond)
	data, err := resource.Renew(ws, lp, "T-1", "a1", "shared/api.md", resource.UseOpts{TTL: 5 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if data["expires_at"] == oldExp {
		t.Fatal("expires_at should change")
	}
	if data["renewed_at"] == "" {
		t.Fatal("renewed_at missing")
	}
}

func TestR11ReleaseThenLeave(t *testing.T) {
	ws, svc, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeExclusive)
	if _, err := resource.Release(ws, lp, "T-1", "a1", "shared/api.md", resource.ReleaseOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Leave("T-1", "a1", false); err != nil {
		t.Fatal(err)
	}
}

func TestR12LeaveWithUses(t *testing.T) {
	ws, svc, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeRead)
	_, err := svc.Leave("T-1", "a1", false)
	if codeOf(err) != "uses_active" {
		t.Fatalf("code=%s", codeOf(err))
	}
	if _, err := svc.Leave("T-1", "a1", true); err != nil {
		t.Fatal(err)
	}
	ag, _ := agent.Read(filepath.Join(ws.Root, "work", "T-1"), "a1")
	if len(ag.Uses) != 0 || ag.Status != schema.AgentLeft {
		t.Fatalf("after leave: %+v", ag)
	}
}

func TestR13R14PromoteForeignVsOwn(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a2", "shared/out.md", resource.ModeExclusive)
	art := filepath.Join(ws.Root, "work", "T-1", "agents", "a1", "artifacts", "doc.md")
	_ = os.WriteFile(art, []byte("doc"), 0o644)
	_, err := promote.Run(ws, lp, "T-1", "a1", "doc.md", "shared/out.md", false)
	if codeOf(err) != "resource_conflict" {
		t.Fatalf("foreign promote code=%s", codeOf(err))
	}
	art2 := filepath.Join(ws.Root, "work", "T-1", "agents", "a2", "artifacts", "doc.md")
	_ = os.WriteFile(art2, []byte("doc2"), 0o644)
	if _, err := promote.Run(ws, lp, "T-1", "a2", "doc.md", "shared/out.md", false); err != nil {
		t.Fatalf("own exclusive promote: %v", err)
	}
}

func TestR15ConcurrentClaims(t *testing.T) {
	ws, _, lp := setup(t)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, ag := range []string{"a1", "a2"} {
		wg.Add(1)
		go func(agentID string) {
			defer wg.Done()
			_, err := resource.Use(ws, lp, "T-1", agentID, "shared/api.md", resource.UseOpts{Mode: resource.ModeExclusive})
			errs <- err
		}(ag)
	}
	wg.Wait()
	close(errs)
	var ok, conflict int
	for err := range errs {
		if err == nil {
			ok++
		} else if codeOf(err) == "resource_conflict" {
			conflict++
		} else {
			t.Fatalf("unexpected err %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("ok=%d conflict=%d", ok, conflict)
	}
}

func TestR16CompleteWithOrphanUses(t *testing.T) {
	ws, svc, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeRead)
	// Force leave status while keeping uses (hand-plant orphan).
	loc, _ := task.Find(ws.Root, "T-1")
	ag, _ := agent.Read(loc.AbsDir, "a1")
	ag.Status = schema.AgentLeft
	ag.LeftAt = root.NowRFC3339()
	if err := agent.Write(loc.AbsDir, ag); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Leave("T-1", "a2", false); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Complete("T-1")
	if codeOf(err) != "uses_active" {
		t.Fatalf("code=%s err=%v", codeOf(err), err)
	}
	_ = lp
}

func TestR17CheckReportsConflict(t *testing.T) {
	ws, _, _ := setup(t)
	loc, _ := task.Find(ws.Root, "T-1")
	now := time.Now().UTC()
	exp := now.Add(time.Hour).Format(time.RFC3339)
	claimed := now.Format(time.RFC3339)
	for _, id := range []string{"a1", "a2"} {
		ag, _ := agent.Read(loc.AbsDir, id)
		ag.Uses = []agent.Use{{
			Path: "shared/api.md", Mode: resource.ModeExclusive,
			ClaimedAt: claimed, ExpiresAt: exp, State: resource.StateActive,
		}}
		_ = agent.Write(loc.AbsDir, ag)
	}
	// Import check package via running ScanClaims conflict detection path used by check
	claims, err := resource.ScanClaims(ws.Root, now)
	if err != nil {
		t.Fatal(err)
	}
	var conflicts int
	for i := 0; i < len(claims); i++ {
		for j := i + 1; j < len(claims); j++ {
			a, b := claims[i], claims[j]
			if a.Use.State == resource.StateActive && b.Use.State == resource.StateActive &&
				resource.Overlaps(a.Use.Path, b.Use.Path) && resource.ModesConflict(a.Use.Mode, b.Use.Mode) {
				conflicts++
			}
		}
	}
	if conflicts == 0 {
		t.Fatal("expected conflict among hand-planted dual exclusive")
	}
}

func TestSetRolePreservesUses(t *testing.T) {
	ws, svc, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeRead)
	if _, err := svc.RoleSet("T-1", "a1", "owner"); err != nil {
		t.Fatal(err)
	}
	ag, err := agent.Read(filepath.Join(ws.Root, "work", "T-1"), "a1")
	if err != nil {
		t.Fatal(err)
	}
	if len(ag.Uses) != 1 || ag.Role != "owner" {
		t.Fatalf("uses not preserved: %+v", ag)
	}
}

func TestForceReleaseRequiresReason(t *testing.T) {
	ws, _, lp := setup(t)
	mustUse(t, ws, lp, "a1", "shared/api.md", resource.ModeExclusive)
	_, err := resource.Release(ws, lp, "T-1", "a1", "shared/api.md", resource.ReleaseOpts{Force: true})
	if codeOf(err) != "missing_reason" {
		t.Fatalf("code=%s", codeOf(err))
	}
	if _, err := resource.Release(ws, lp, "T-1", "a1", "shared/api.md", resource.ReleaseOpts{
		Force: true, Reason: "coordinator override",
	}); err != nil {
		t.Fatal(err)
	}
}
