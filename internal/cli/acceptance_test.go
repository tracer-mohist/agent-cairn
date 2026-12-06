package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/cli"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestIllegalTransitionsAndJSONExits(t *testing.T) {
	dir := t.TempDir()
	runOK(t, "--json", "init", dir)
	_ = os.MkdirAll(filepath.Join(dir, "projects", "p"), 0o755)

	runOK(t, "--json", "--root", dir, "task", "create", "T-a")
	runOK(t, "--json", "--root", dir, "task", "join", "T-a", "--agent", "a1", "--role", "r")

	// complete while joined → conflict
	code, env := runJSON(t, dir, "task", "complete", "T-a")
	if code != schema.ExitConflict {
		t.Fatalf("complete with joined agent: code=%d env=%s", code, env)
	}

	runOK(t, "--json", "--root", dir, "task", "leave", "T-a", "--agent", "a1")
	runOK(t, "--json", "--root", dir, "task", "complete", "T-a")

	// join on completed → conflict
	code, _ = runJSON(t, dir, "task", "join", "T-a", "--agent", "a2", "--role", "r")
	if code != schema.ExitConflict {
		t.Fatalf("join completed: code=%d", code)
	}

	// archive active child blocking via nested
	runOK(t, "--json", "--root", dir, "task", "create", "parent2")
	runOK(t, "--json", "--root", dir, "task", "create", "child2", "--parent", "parent2")
	code, _ = runJSON(t, dir, "task", "complete", "parent2")
	if code != schema.ExitConflict {
		t.Fatalf("complete with active child: code=%d", code)
	}

	// missing project link
	code, _ = runJSON(t, dir, "task", "link", "parent2", "--project", "missing-proj")
	if code != schema.ExitValidation {
		t.Fatalf("missing project link unexpected code=%d", code)
	}
}

func TestJoinIdempotentAndMigrateDryRun(t *testing.T) {
	dir := t.TempDir()
	runOK(t, "--json", "init", dir)
	runOK(t, "--json", "--root", dir, "task", "create", "T-id")
	runOK(t, "--json", "--root", dir, "task", "join", "T-id", "--agent", "x", "--role", "r")
	runOK(t, "--json", "--root", dir, "task", "join", "T-id", "--agent", "x", "--role", "r") // idempotent

	code, env := runJSON(t, dir, "migrate", "--dry-run")
	if code != schema.ExitOK {
		t.Fatalf("migrate --dry-run: %d %s", code, env)
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(env), &envelope); err != nil {
		t.Fatal(err)
	}
	data, _ := envelope["data"].(map[string]any)
	if data["status"] != "noop" && data["dry_run"] != true {
		// dry_run true and noop or equivalent
		if data["dry_run"] != true {
			t.Fatalf("expected dry_run true: %v", data)
		}
	}
}

func TestPromoteProjectsIsFilesystemNotGit(t *testing.T) {
	dir := t.TempDir()
	runOK(t, "--json", "init", dir)
	proj := filepath.Join(dir, "projects", "lib")
	_ = os.MkdirAll(proj, 0o755)
	runOK(t, "--json", "--root", dir, "task", "create", "T-p")
	runOK(t, "--json", "--root", dir, "task", "join", "T-p", "--agent", "w", "--role", "r")
	art := filepath.Join(dir, "work", "T-p", "agents", "w", "artifacts", "f.txt")
	_ = os.WriteFile(art, []byte("x"), 0o644)
	runOK(t, "--json", "--root", dir, "--task", "T-p", "--agent", "w", "promote", "f.txt", "--to", "projects/lib/f.txt")
	if _, err := os.Stat(filepath.Join(proj, "f.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatal("promote must not create .git")
	}
	// conflict on second promote
	code, _ := runJSON(t, dir, "--task", "T-p", "--agent", "w", "promote", "f.txt", "--to", "projects/lib/f.txt")
	if code != schema.ExitConflict {
		t.Fatalf("expected conflict got %d", code)
	}
}

func runOK(t *testing.T, args ...string) {
	t.Helper()
	if code := cli.Main(args); code != schema.ExitOK {
		t.Fatalf("args %v code=%d", args, code)
	}
}

func runJSON(t *testing.T, root string, args ...string) (int, string) {
	t.Helper()
	bin := buildTestBinary(t)
	full := append([]string{"--json", "--root", root}, args...)
	cmd := exec.Command(bin, full...)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run: %v\n%s", err, out)
		}
	}
	return code, string(out)
}
