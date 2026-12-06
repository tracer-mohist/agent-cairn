package task_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/inbox"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestImportRequiresSingleInboxName(t *testing.T) {
	ws, svc := setupWS(t)
	if _, err := svc.Create("T-imp", "", nil); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "brief.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	lp := lock.NewProvider()
	if _, err := inbox.Intake(ws, src, "brief.txt", lp); err != nil {
		t.Fatal(err)
	}
	err := mustErr(t, func() error {
		_, e := svc.Import("T-imp", "nested/brief.txt", false)
		return e
	})
	if se := schema.AsError(err); se.Code != "invalid_item" {
		t.Fatalf("want invalid_item got %v", err)
	}
	data, err := svc.Import("T-imp", "brief.txt", true)
	if err != nil {
		t.Fatal(err)
	}
	if data["moved"] != true {
		t.Fatalf("data=%v", data)
	}
	dest := filepath.Join(ws.Root, "work", "T-imp", "input", "brief.txt")
	if _, err := os.Stat(dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws.Root, "inbox", "brief.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected inbox item moved away, err=%v", err)
	}
}
