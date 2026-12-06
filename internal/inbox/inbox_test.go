package inbox_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/inbox"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func setupWS(t *testing.T) *root.Workspace {
	t.Helper()
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestValidateItemName(t *testing.T) {
	if err := inbox.ValidateItemName("brief.txt"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "../x"} {
		if err := inbox.ValidateItemName(bad); err == nil {
			t.Fatalf("expected invalid_item for %q", bad)
		} else if se := schema.AsError(err); se.Code != "invalid_item" {
			t.Fatalf("%q: want invalid_item got %s", bad, se.Code)
		}
	}
}

func TestIntakeListDiscard(t *testing.T) {
	ws := setupWS(t)
	lp := lock.NewProvider()
	src := filepath.Join(t.TempDir(), "brief.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := inbox.Intake(ws, src, "brief.txt", lp); err != nil {
		t.Fatal(err)
	}
	items, err := inbox.List(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0]["name"] != "brief.txt" {
		t.Fatalf("list=%v", items)
	}
	if _, err := inbox.Discard(ws, "a/b", lp); err == nil {
		t.Fatal("expected multi-segment discard rejection")
	}
	if _, err := inbox.Discard(ws, "brief.txt", lp); err != nil {
		t.Fatal(err)
	}
	if fsExists(filepath.Join(ws.Root, schema.DirInbox, "brief.txt")) {
		t.Fatal("expected discard to remove inbox item")
	}
	if _, err := inbox.Discard(ws, "brief.txt", lp); err == nil {
		t.Fatal("expected missing discard error")
	}
}

func fsExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
