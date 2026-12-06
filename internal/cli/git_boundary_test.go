package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/cli"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

var (
	testBinOnce sync.Once
	testBinPath string
	testBinErr  error
)

func TestInitCreatesNoGitArtifacts(t *testing.T) {
	dir := t.TempDir()
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("init code=%d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatalf("init must not create .git: err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf("init must not write .gitignore: err=%v", err)
	}
	// Re-init still must not introduce git artifacts
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("re-init code=%d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatal("re-init must not create .git")
	}
}

func TestLifecycleWithoutGit(t *testing.T) {
	dir := t.TempDir()
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("init=%d", code)
	}
	proj := filepath.Join(dir, "projects", "app")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(proj, "README.md"), []byte("app"), 0o644)

	steps := [][]string{
		{"--json", "--root", dir, "task", "create", "T-gitfree", "--project", "app"},
		{"--json", "--root", dir, "task", "join", "T-gitfree", "--agent", "bot", "--role", "impl"},
		{"--json", "--root", dir, "task", "leave", "T-gitfree", "--agent", "bot"},
		{"--json", "--root", dir, "task", "complete", "T-gitfree"},
		{"--json", "--root", dir, "task", "archive", "T-gitfree"},
		{"--json", "--root", dir, "task", "restore", "T-gitfree"},
		{"--json", "--root", dir, "task", "reopen", "T-gitfree"},
		{"--json", "--root", dir, "check"},
	}
	for _, s := range steps {
		if code := cli.Main(s); code != schema.ExitOK {
			t.Fatalf("step %v code=%d", s, code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatal("lifecycle must not create .git")
	}
}

func TestCheckIgnoresDotGit(t *testing.T) {
	dir := t.TempDir()
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("init=%d", code)
	}
	// Simulate a user-owned .git at workspace root — must not fail check.
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)

	// Capture JSON via a subprocess so we can inspect stdout envelope.
	bin := buildTestBinary(t)
	cmd := exec.Command(bin, "--json", "--root", dir, "check")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("check failed: %v\n%s", err, out)
	}
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			OK     bool `json:"ok"`
			Errors int  `json:"errors"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &env); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if !env.OK || !env.Data.OK || env.Data.Errors != 0 {
		t.Fatalf("check must succeed with .git present: %+v\n%s", env, out)
	}
}

func buildTestBinary(t *testing.T) string {
	t.Helper()
	testBinOnce.Do(func() {
		dir, err := os.MkdirTemp("", "agents-workspace-testbin-*")
		if err != nil {
			testBinErr = err
			return
		}
		name := "agents-workspace"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		testBinPath = filepath.Join(dir, name)
		cmd := exec.Command("go", "build", "-o", testBinPath, "github.com/tracer-mohist/agent-cairn/cmd/agents-workspace")
		cmd.Dir = findModuleRoot(t)
		out, err := cmd.CombinedOutput()
		if err != nil {
			testBinErr = err
			t.Logf("build output: %s", out)
		}
	})
	if testBinErr != nil {
		t.Fatalf("build: %v", testBinErr)
	}
	return testBinPath
}

func findModuleRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
