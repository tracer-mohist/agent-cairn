package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectGitHistoryBasicAndRename(t *testing.T) {
	repo := initSyntheticRepo(t)
	writeCommit(t, repo, "alpha.txt", "one\n", "add alpha")
	writeCommit(t, repo, "alpha.txt", "two\n", "modify alpha")
	runGit(t, repo, "mv", "alpha.txt", "beta.txt")
	runGit(t, repo, "commit", "-m", "rename alpha to beta")

	path := filepath.Join(repo, "beta.txt")
	got, err := CollectGitHistory(path, RefsAll)
	if err != nil {
		t.Fatalf("CollectGitHistory: %v", err)
	}
	if got.Status != "complete" && got.Status != "partial" {
		t.Fatalf("status=%s", got.Status)
	}
	if len(got.Commits) < 3 {
		t.Fatalf("expected >=3 commits, got %d", len(got.Commits))
	}
	joined := strings.Join(got.HistoricalPaths, ",")
	if !strings.Contains(joined, "alpha.txt") || !strings.Contains(joined, "beta.txt") {
		t.Fatalf("historical paths missing rename lineage: %v", got.HistoricalPaths)
	}

	platform := CollectPlatformHistory(got, true, 1)
	if platform.Status != "skipped" {
		t.Fatalf("git-only platform status=%s", platform.Status)
	}
	rep := BuildReport(got, platform, path)
	if rep.SchemaVersion != SchemaVersion {
		t.Fatalf("schema_version=%s", rep.SchemaVersion)
	}
	if rep.Summary.CommitCount < 3 {
		t.Fatalf("summary commits=%d", rep.Summary.CommitCount)
	}

	var hasRename, hasModify, hasParent bool
	for _, e := range rep.Edges {
		switch e.Kind {
		case EdgeRenamesTo:
			hasRename = true
		case EdgeModifies:
			hasModify = true
		case EdgeParentOf:
			hasParent = true
		}
	}
	if !hasRename || !hasModify || !hasParent {
		t.Fatalf("missing edges rename=%v modify=%v parent=%v", hasRename, hasModify, hasParent)
	}
}

func TestCollectGitHistoryMergeParents(t *testing.T) {
	repo := initSyntheticRepo(t)
	writeCommit(t, repo, "shared.txt", "base\n", "base")
	runGit(t, repo, "checkout", "-b", "feature")
	writeCommit(t, repo, "feature-only.txt", "side\n", "feature add")
	runGit(t, repo, "checkout", "main")
	writeCommit(t, repo, "main-only.txt", "main\n", "main add")
	runGit(t, repo, "merge", "--no-ff", "-m", "merge feature", "feature")

	got, err := CollectGitHistory(filepath.Join(repo, "feature-only.txt"), RefsAll)
	if err != nil {
		t.Fatalf("CollectGitHistory: %v", err)
	}
	if len(got.Commits) == 0 {
		t.Fatal("expected history for feature-only.txt")
	}

	// Merge commit should be discoverable via git and carry two parents.
	mergeSHA := strings.TrimSpace(runGitOutput(t, repo, "rev-parse", "HEAD"))
	parents := strings.Fields(runGitOutput(t, repo, "rev-parse", "HEAD^1", "HEAD^2"))
	if len(parents) != 2 {
		t.Fatalf("expected merge with 2 parents, got %v", parents)
	}
	raw, err := gitOutput(repo, "log", "-1", "--pretty=%P", mergeSHA)
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Fields(raw)) != 2 {
		t.Fatalf("merge parents=%q", raw)
	}

	rep := BuildReport(got, CollectPlatformHistory(got, true, 1), "feature-only.txt")
	var sawParent bool
	for _, e := range rep.Edges {
		if e.Kind == EdgeParentOf {
			sawParent = true
			break
		}
	}
	if !sawParent {
		t.Fatal("expected parent_of edges from file history commits")
	}
}

func TestCollectGitHistoryMissingWorkingTreeFile(t *testing.T) {
	repo := initSyntheticRepo(t)
	writeCommit(t, repo, "gone.txt", "x\n", "add gone")
	runGit(t, repo, "rm", "gone.txt")
	runGit(t, repo, "commit", "-m", "delete gone")

	path := filepath.Join(repo, "gone.txt")
	got, err := CollectGitHistory(path, RefsCurrent)
	if err != nil {
		t.Fatalf("CollectGitHistory deleted path: %v", err)
	}
	if len(got.Commits) < 2 {
		t.Fatalf("expected create+delete history, got %d", len(got.Commits))
	}
}

func TestCollectGitHistoryEmpty(t *testing.T) {
	repo := initSyntheticRepo(t)
	writeCommit(t, repo, "keep.txt", "k\n", "keep")
	path := filepath.Join(repo, "never-tracked.txt")
	got, err := CollectGitHistory(path, RefsAll)
	if err != nil {
		t.Fatalf("CollectGitHistory: %v", err)
	}
	if got.Status != "empty" {
		t.Fatalf("status=%s want empty", got.Status)
	}
}

func TestCollectGitHistoryOutsideRepo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := CollectGitHistory(path, RefsAll)
	if err == nil {
		t.Fatal("expected error outside git repo")
	}
}

func TestGitOnlyJSONSchemaAndCLI(t *testing.T) {
	repo := initSyntheticRepo(t)
	writeCommit(t, repo, "docs/a file.txt", "hello\n", "add spaced path")

	path := filepath.Join(repo, "docs", "a file.txt")
	got, err := CollectGitHistory(path, RefsAll)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	rep := BuildReport(got, CollectPlatformHistory(got, true, 1), path)

	var buf bytes.Buffer
	if err := RenderJSON(&buf, rep); err != nil {
		t.Fatal(err)
	}
	var decoded Report
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("json: %v\n%s", err, buf.String())
	}
	if decoded.SchemaVersion != SchemaVersion {
		t.Fatalf("schema_version=%q", decoded.SchemaVersion)
	}
	if decoded.Completeness.PlatformStatus != "skipped" {
		t.Fatalf("platform_status=%s", decoded.Completeness.PlatformStatus)
	}
	if decoded.Summary.CommitCount < 1 {
		t.Fatal("expected commits in JSON summary")
	}

	var text bytes.Buffer
	if err := RenderText(&text, rep); err != nil {
		t.Fatal(err)
	}
	out := text.String()
	if !strings.Contains(out, "schema_version="+SchemaVersion) {
		t.Fatalf("text missing schema: %s", out)
	}
	if !strings.Contains(out, "completeness.platform_status: skipped") {
		t.Fatalf("text missing platform status: %s", out)
	}
}

func TestCLIUsageErrors(t *testing.T) {
	stderr := os.Stderr
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer devNull.Close()
	os.Stderr = devNull
	defer func() { os.Stderr = stderr }()

	if code := run(nil); code != 2 {
		t.Fatalf("no args exit=%d want 2", code)
	}
	if code := run([]string{"--refs", "nope", "x"}); code != 2 {
		t.Fatalf("bad refs exit=%d want 2", code)
	}
}

func TestWalkRelatedCycleSafe(t *testing.T) {
	edges := []Edge{
		{ID: "1", Kind: EdgeReferences, From: "a", To: "b"},
		{ID: "2", Kind: EdgeReferences, From: "b", To: "c"},
		{ID: "3", Kind: EdgeReferences, From: "c", To: "a"},
	}
	got := WalkRelated(edges, "a", 10)
	if len(got) != 3 {
		t.Fatalf("expected 3 unique nodes, got %v", got)
	}
}

func TestPlatformStubOriginHints(t *testing.T) {
	git := &GitCollection{RemoteURL: "https://origin.cursor.com/git/sha-dow/agent-cairn.git"}
	p := CollectPlatformHistory(git, false, 1)
	if p.Provider != "origin" || p.Status != "unavailable" {
		t.Fatalf("provider=%s status=%s", p.Provider, p.Status)
	}
	joined := strings.Join(p.Limitations, "\n")
	if !strings.Contains(joined, "no Issues API") {
		t.Fatalf("expected Issues unsupported note: %s", joined)
	}
	if strings.Contains(strings.ToLower(joined), "implementing github issues") {
		t.Fatal("must not invent GitHub Issues")
	}
}

func initSyntheticRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "checkout", "-b", "main")
	runGit(t, dir, "config", "user.email", "file-history@example.com")
	runGit(t, dir, "config", "user.name", "File History Test")
	return dir
}

func writeCommit(t *testing.T, repo, rel, content, msg string) {
	t.Helper()
	path := filepath.Join(repo, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", rel)
	runGit(t, repo, "commit", "-m", msg)
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	_ = runGitOutput(t, dir, args...)
}

func runGitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=File History Test",
		"GIT_AUTHOR_EMAIL=file-history@example.com",
		"GIT_COMMITTER_NAME=File History Test",
		"GIT_COMMITTER_EMAIL=file-history@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}
