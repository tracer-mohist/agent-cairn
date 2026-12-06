package migrate_test

import (
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/migrate"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestMigrateNoopDryRun(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := migrate.Run(ws, true)
	if err != nil {
		t.Fatal(err)
	}
	if data["status"] != "noop" || data["dry_run"] != true {
		t.Fatalf("%v", data)
	}
}

func TestMigrateUnsupportedOlder(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Fabricate an older schema_version; v1 has no historical migrator.
	old := &root.Workspace{Root: ws.Root, Config: root.Config{SchemaVersion: 0}}
	_, err = migrate.Run(old, true)
	if err == nil {
		t.Fatal("expected migrate_unsupported")
	}
	se := schema.AsError(err)
	if se.ExitCode != schema.ExitIncompatible || se.Code != "migrate_unsupported" {
		t.Fatalf("exit=%d code=%s", se.ExitCode, se.Code)
	}
}

func TestMigrateRefuseNewer(t *testing.T) {
	dir := t.TempDir()
	ws, _, err := root.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	newer := &root.Workspace{Root: ws.Root, Config: root.Config{SchemaVersion: schema.SchemaVersion + 1}}
	_, err = migrate.Run(newer, false)
	if err == nil {
		t.Fatal("expected schema_too_new")
	}
	se := schema.AsError(err)
	if se.Code != "schema_too_new" {
		t.Fatalf("code=%s", se.Code)
	}
}
