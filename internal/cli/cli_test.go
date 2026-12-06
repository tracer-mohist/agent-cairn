package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/cli"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestInitIdempotentAndMaterialFlow(t *testing.T) {
	dir := t.TempDir()
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("init code=%d", code)
	}
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("re-init code=%d", code)
	}
	proj := filepath.Join(dir, "projects", "app")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(proj, "package.json"), []byte(`{"name":"app"}`), 0o644)
	src := filepath.Join(t.TempDir(), "brief.txt")
	_ = os.WriteFile(src, []byte("brief"), 0o644)

	steps := [][]string{
		{"--json", "--root", dir, "task", "create", "T-flow"},
		{"--json", "--root", dir, "intake", src, "--as", "brief.txt"},
		{"--json", "--root", dir, "task", "import", "T-flow", "brief.txt"},
		{"--json", "--root", dir, "task", "join", "T-flow", "--agent", "writer", "--role", "author"},
		{"--json", "--root", dir, "task", "link", "T-flow", "--project", "app"},
	}
	for _, s := range steps {
		if code := cli.Main(s); code != schema.ExitOK {
			t.Fatalf("step %v code=%d", s, code)
		}
	}
	art := filepath.Join(dir, "work", "T-flow", "agents", "writer", "artifacts", "doc.md")
	_ = os.WriteFile(art, []byte("# doc"), 0o644)
	if code := cli.Main([]string{"--json", "--root", dir, "--task", "T-flow", "--agent", "writer", "promote", "doc.md", "--to", "shared/doc.md"}); code != schema.ExitOK {
		t.Fatalf("promote code=%d", code)
	}
	if code := cli.Main([]string{"--json", "--root", dir, "--task", "T-flow", "--agent", "writer", "promote", "doc.md", "--to", "shared/doc.md"}); code != schema.ExitConflict {
		t.Fatalf("expected conflict got %d", code)
	}
	// Next.js-like project untouched
	if _, err := os.Stat(filepath.Join(proj, "package.json")); err != nil {
		t.Fatal(err)
	}
}
