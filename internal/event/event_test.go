package event_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/event"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/promote"
	"github.com/tracer-mohist/agent-cairn/internal/resource"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func TestInitCreatesEventsDir(t *testing.T) {
	dir := t.TempDir()
	ws, created, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created")
	}
	events := filepath.Join(ws.Root, schema.DirLayout, event.DirEvents)
	if st, err := os.Stat(events); err != nil || !st.IsDir() {
		t.Fatalf("events dir missing: %v", err)
	}
}

func TestE1TaskCreateEmitsNote(t *testing.T) {
	ws, svc := setupWS(t)
	loc, err := svc.Create("T-001", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	notes, err := event.List(ws.Root, event.ListFilters{Kind: event.KindTaskCreated, Task: "T-001"})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("expected 1 task.created note, got %d", len(notes))
	}
	n := notes[0]
	if n.Actor != event.ActorWorkspace || n.Result != "ok" || n.Subject != loc.RelDir {
		t.Fatalf("unexpected note: %+v", n)
	}
	shown, err := event.Show(ws.Root, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if shown.ID != n.ID || shown.Kind != event.KindTaskCreated {
		t.Fatalf("show mismatch: %+v", shown)
	}
}

func TestE2IdempotentLeaveNoNote(t *testing.T) {
	ws, svc := setupWS(t)
	if _, err := svc.Create("T-1", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-1", "bot", "r"); err != nil {
		t.Fatal(err)
	}
	svc.TakeWarnings()
	if _, err := svc.Leave("T-1", "bot", false); err != nil {
		t.Fatal(err)
	}
	before, err := event.List(ws.Root, event.ListFilters{Kind: event.KindAgentLeft, Task: "T-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 1 {
		t.Fatalf("expected 1 leave note, got %d", len(before))
	}
	if _, err := svc.Leave("T-1", "bot", false); err != nil {
		t.Fatal(err)
	}
	after, err := event.List(ws.Root, event.ListFilters{Kind: event.KindAgentLeft, Task: "T-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 {
		t.Fatalf("idempotent leave should not emit; got %d", len(after))
	}
}

func TestE3DryRunPromoteNoNote(t *testing.T) {
	ws, svc := setupWS(t)
	lp := lock.NewProvider()
	if _, err := svc.Create("T1", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T1", "a", "r"); err != nil {
		t.Fatal(err)
	}
	art := filepath.Join(ws.Root, "work", "T1", "agents", "a", "artifacts", "x.txt")
	if err := os.MkdirAll(filepath.Dir(art), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(art, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := event.List(ws.Root, event.ListFilters{Kind: event.KindPromotePublished})
	if _, err := promote.Run(ws, lp, "T1", "a", "x.txt", "work/T1/output/x.txt", true); err != nil {
		t.Fatal(err)
	}
	after, _ := event.List(ws.Root, event.ListFilters{Kind: event.KindPromotePublished})
	if len(after) != len(before) {
		t.Fatalf("dry-run must not emit promote note")
	}
	if _, err := os.Stat(filepath.Join(ws.Root, "work", "T1", "output", "x.txt")); !os.IsNotExist(err) {
		t.Fatalf("dry-run must not create dest: %v", err)
	}
}

func TestE4NoteWriteFailureWarning(t *testing.T) {
	ws, svc := setupWS(t)
	events := filepath.Join(ws.Root, schema.DirLayout, event.DirEvents)
	if err := os.RemoveAll(events); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(events, []byte("blocked"), 0o644); err != nil {
		t.Fatal(err)
	}
	loc, err := svc.Create("T-fail", "", nil)
	if err != nil {
		t.Fatalf("primary op must succeed: %v", err)
	}
	if loc.ID != "T-fail" {
		t.Fatal("task missing")
	}
	warns := svc.TakeWarnings()
	if len(warns) == 0 {
		t.Fatal("expected event_note_failed warning")
	}
	if !strings.HasPrefix(warns[0], "event_note_failed") {
		t.Fatalf("unexpected warning: %q", warns[0])
	}
}

func TestE5ParallelNoteCreatorsUniqueIDs(t *testing.T) {
	ws, _ := setupWS(t)
	lp := lock.NewProvider()
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	ids := make(chan string, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			note, err := event.Emit(ws.Root, lp, event.Draft{
				Kind:    event.KindTaskCreated,
				Actor:   event.ActorWorkspace,
				Subject: "parallel",
				Changes: []string{time.Now().Format(time.RFC3339Nano)},
			})
			if err != nil {
				errs <- err
				return
			}
			ids <- note.ID
		}()
	}
	wg.Wait()
	close(errs)
	close(ids)
	for err := range errs {
		t.Fatalf("emit failed: %v", err)
	}
	seen := map[string]struct{}{}
	for id := range ids {
		if _, ok := seen[id]; ok {
			t.Fatalf("duplicate id %s", id)
		}
		seen[id] = struct{}{}
	}
	if len(seen) != n {
		t.Fatalf("expected %d unique ids, got %d", n, len(seen))
	}
}

func TestE6PurposeCappedNoBodies(t *testing.T) {
	ws, svc := setupWS(t)
	lp := lock.NewProvider()
	if _, err := svc.Create("T-1", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join("T-1", "a1", "impl"); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 500)
	if err := os.MkdirAll(filepath.Join(ws.Root, "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws.Root, "shared", "api.md"), []byte("secret-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := resource.Use(ws, lp, "T-1", "a1", "shared/api.md", resource.UseOpts{
		Mode:    resource.ModeExclusive,
		Purpose: long,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = event.TakeWarnings(data)
	notes, err := event.List(ws.Root, event.ListFilters{Kind: event.KindResourceClaimed, Task: "T-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("expected claim note, got %d", len(notes))
	}
	raw, err := os.ReadFile(noteFilePath(ws.Root, notes[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if strings.Contains(body, "secret-body") {
		t.Fatal("note must not include file body")
	}
	if strings.Contains(body, long) {
		t.Fatal("note must not dump uncapped purpose")
	}
}

func setupWS(t *testing.T) (*root.Workspace, *task.Service) {
	t.Helper()
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	return ws, &task.Service{WS: ws, Lock: lock.NewProvider()}
}

func noteFilePath(wsRoot, id string) string {
	yyyymm := id[:6]
	year, month := yyyymm[:4], yyyymm[4:6]
	seq, _ := strconv.Atoi(id[7:])
	name := "event-" + strconv.FormatInt(int64(seq), 10) + ".note"
	if seq < 1000 {
		name = "event-" + pad3(seq) + ".note"
	}
	return filepath.Join(wsRoot, schema.DirLayout, event.DirEvents, year, month, name)
}

func pad3(seq int) string {
	s := strconv.Itoa(seq)
	for len(s) < 3 {
		s = "0" + s
	}
	return s
}
