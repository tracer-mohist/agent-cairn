package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/fsx"
)

// RefsMode selects which local Git references to scan.
type RefsMode string

const (
	RefsAll     RefsMode = "all"
	RefsCurrent RefsMode = "current"
)

// FileChange describes how a commit touched a path.
type FileChange struct {
	Status     string // A, M, D, R, C, T, or similar git name-status codes
	Path       string
	OldPath    string // set for renames/copies
	Similarity int    // rename/copy similarity percent when present
}

// CommitRecord is a normalized Git commit touching the queried file lineage.
type CommitRecord struct {
	SHA            string
	Parents        []string
	AuthorName     string
	AuthorEmail    string
	AuthorTime     time.Time
	CommitterName  string
	CommitterEmail string
	CommitterTime  time.Time
	Subject        string
	Changes        []FileChange
	IsMerge        bool
}

// GitCollection is the Git-only collector result.
type GitCollection struct {
	RepoRoot        string
	RemoteURL       string
	Head            string
	HeadSHA         string
	QueriedRelPath  string
	HistoricalPaths []string
	Commits         []CommitRecord
	Branches        []string
	Tags            []string
	Shallow         bool
	Limitations     []string
	Status          string // complete | partial | empty | unavailable
}

// CollectGitHistory resolves the repository and collects read-only history for path.
// It never runs fetch, checkout, or other mutating Git operations.
func CollectGitHistory(inputPath string, refs RefsMode) (*GitCollection, error) {
	absInput, err := fsx.Canonicalize(inputPath)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}

	// Missing working-tree files are allowed (historical-only paths). Start Git
	// discovery from a directory that exists so rev-parse can chdir.
	startDir := absInput
	if fi, err := os.Stat(absInput); err == nil {
		if !fi.IsDir() {
			startDir = filepath.Dir(absInput)
		}
	} else if os.IsNotExist(err) {
		startDir = filepath.Dir(absInput)
	} else {
		return nil, fmt.Errorf("stat path: %w", err)
	}

	repoRoot, err := gitOutput(startDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("path is outside a Git repository or Git is unavailable: %w", err)
	}
	repoRoot, err = fsx.Canonicalize(strings.TrimSpace(repoRoot))
	if err != nil {
		return nil, fmt.Errorf("resolve repository root: %w", err)
	}

	relPath, err := filepath.Rel(repoRoot, absInput)
	if err != nil {
		return nil, fmt.Errorf("path relative to repository: %w", err)
	}
	relPath = filepath.ToSlash(relPath)
	if relPath == ".." || strings.HasPrefix(relPath, "../") {
		return nil, fmt.Errorf("path %q is outside repository root %q", absInput, repoRoot)
	}

	out := &GitCollection{
		RepoRoot:       repoRoot,
		QueriedRelPath: relPath,
		Status:         "complete",
	}

	if shallow, err := gitOutput(repoRoot, "rev-parse", "--is-shallow-repository"); err == nil {
		out.Shallow = strings.TrimSpace(shallow) == "true"
		if out.Shallow {
			out.Limitations = append(out.Limitations, "repository is shallow; ancestry and rename history may be incomplete")
			out.Status = "partial"
		}
	}

	if head, err := gitOutput(repoRoot, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		out.Head = strings.TrimSpace(head)
	}
	if sha, err := gitOutput(repoRoot, "rev-parse", "HEAD"); err == nil {
		out.HeadSHA = strings.TrimSpace(sha)
	}
	if remote, err := gitOutput(repoRoot, "config", "--get", "remote.origin.url"); err == nil {
		out.RemoteURL = strings.TrimSpace(remote)
	} else {
		out.Limitations = append(out.Limitations, "remote.origin.url is unavailable")
	}

	commitsBySHA := map[string]*CommitRecord{}
	pathSet := map[string]struct{}{relPath: {}}

	// Rename-aware walk from the current tip lineage. --follow is incomplete for
	// multi-ref merge history; we still use it to discover historical path names.
	followCommits, followPaths, followNotes, err := collectLog(repoRoot, relPath, true, refs)
	if err != nil {
		return nil, err
	}
	out.Limitations = append(out.Limitations, followNotes...)
	for _, c := range followCommits {
		mergeCommit(commitsBySHA, c)
	}
	for _, p := range followPaths {
		pathSet[p] = struct{}{}
	}

	// For refs=all (and as a completeness check), also scan each discovered path
	// without --follow so commits on other refs that touch those paths appear.
	if refs == RefsAll {
		paths := sortedKeys(pathSet)
		for _, p := range paths {
			more, morePaths, notes, err := collectLog(repoRoot, p, false, RefsAll)
			if err != nil {
				out.Limitations = append(out.Limitations, fmt.Sprintf("history scan failed for %q: %v", p, err))
				out.Status = "partial"
				continue
			}
			out.Limitations = append(out.Limitations, notes...)
			for _, c := range more {
				mergeCommit(commitsBySHA, c)
			}
			for _, mp := range morePaths {
				pathSet[mp] = struct{}{}
			}
		}
		out.Limitations = append(out.Limitations,
			"git log --follow alone is not treated as complete; scanned discovered paths with --all --full-history")
	} else {
		out.Limitations = append(out.Limitations,
			"refs=current limits history to the current HEAD lineage (with rename follow)")
	}

	out.HistoricalPaths = sortedKeys(pathSet)
	out.Commits = sortedCommits(commitsBySHA)

	if len(out.Commits) == 0 {
		out.Status = "empty"
		out.Limitations = append(out.Limitations, "no tracked history found for path")
		return out, nil
	}

	// Related local refs (best-effort; may be truncated for large repos).
	branches, tags, refNotes := collectContainingRefs(repoRoot, out.Commits)
	out.Branches = branches
	out.Tags = tags
	out.Limitations = append(out.Limitations, refNotes...)

	return out, nil
}

func mergeCommit(dst map[string]*CommitRecord, c CommitRecord) {
	if existing, ok := dst[c.SHA]; ok {
		existing.Changes = mergeChanges(existing.Changes, c.Changes)
		if len(existing.Parents) == 0 && len(c.Parents) > 0 {
			existing.Parents = append([]string(nil), c.Parents...)
			existing.IsMerge = len(existing.Parents) > 1
		}
		return
	}
	cp := c
	cp.Parents = append([]string(nil), c.Parents...)
	cp.Changes = append([]FileChange(nil), c.Changes...)
	dst[c.SHA] = &cp
}

func mergeChanges(a, b []FileChange) []FileChange {
	seen := map[string]struct{}{}
	var out []FileChange
	key := func(c FileChange) string {
		return c.Status + "\x00" + c.Path + "\x00" + c.OldPath
	}
	for _, c := range a {
		k := key(c)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, c)
	}
	for _, c := range b {
		k := key(c)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, c)
	}
	return out
}

func collectLog(repoRoot, relPath string, follow bool, refs RefsMode) ([]CommitRecord, []string, []string, error) {
	var notes []string
	args := []string{"log", "--name-status", "--date-order"}
	if refs == RefsAll && !follow {
		args = append(args, "--all", "--full-history")
	}
	if follow {
		args = append(args, "--follow")
		notes = append(notes, "rename discovery used git log --follow (incomplete across all refs/merges by itself)")
	}
	// Record separator RS (0x1e) avoids collisions with ordinary commit subjects.
	const rs = "\x1e"
	pretty := "format:" + rs + "%H" + rs + "%P" + rs + "%an" + rs + "%ae" + rs + "%at" + rs + "%cn" + rs + "%ce" + rs + "%ct" + rs + "%s"
	args = append(args, "--pretty="+pretty, "--", relPath)

	raw, err := gitOutput(repoRoot, args...)
	if err != nil {
		// Empty history for a path yields exit 0 with empty stdout from git log.
		// Other failures are real.
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 128 {
			return nil, nil, notes, fmt.Errorf("git log failed for %q: %w", relPath, err)
		}
		return nil, nil, notes, err
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil, notes, nil
	}

	commits, paths, parseNotes := parseGitLog(raw, relPath)
	notes = append(notes, parseNotes...)
	return commits, paths, notes, nil
}

func parseGitLog(raw, seedPath string) ([]CommitRecord, []string, []string) {
	var notes []string
	pathSet := map[string]struct{}{seedPath: {}}
	chunks := strings.Split(raw, "\x1e")
	var commits []CommitRecord

	i := 0
	// First split piece may be leading whitespace before the first RS.
	if i < len(chunks) && strings.TrimSpace(chunks[i]) == "" {
		i++
	}
	for i < len(chunks) {
		// Expect: H P an ae at cn ce ct s  then name-status block may follow in the subject chunk remainder.
		if i+8 >= len(chunks) {
			notes = append(notes, "truncated or malformed git log record encountered")
			break
		}
		sha := chunks[i]
		parentsRaw := chunks[i+1]
		authorName := chunks[i+2]
		authorEmail := chunks[i+3]
		authorTS := chunks[i+4]
		committerName := chunks[i+5]
		committerEmail := chunks[i+6]
		committerTS := chunks[i+7]
		rest := chunks[i+8]
		i += 9

		subject, nameStatus := splitSubjectAndNameStatus(rest)
		parents := fieldsNonEmpty(parentsRaw)
		c := CommitRecord{
			SHA:            sha,
			Parents:        parents,
			AuthorName:     authorName,
			AuthorEmail:    authorEmail,
			AuthorTime:     unixTime(authorTS),
			CommitterName:  committerName,
			CommitterEmail: committerEmail,
			CommitterTime:  unixTime(committerTS),
			Subject:        subject,
			IsMerge:        len(parents) > 1,
		}
		for _, line := range strings.Split(nameStatus, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			ch, ok := parseNameStatusLine(line)
			if !ok {
				notes = append(notes, fmt.Sprintf("unparsed name-status line in %s: %q", sha, line))
				continue
			}
			c.Changes = append(c.Changes, ch)
			if ch.Path != "" {
				pathSet[ch.Path] = struct{}{}
			}
			if ch.OldPath != "" {
				pathSet[ch.OldPath] = struct{}{}
			}
		}
		commits = append(commits, c)
	}
	return commits, sortedKeys(pathSet), notes
}

func splitSubjectAndNameStatus(rest string) (subject, nameStatus string) {
	// pretty format places %s then a newline then name-status lines before the next RS.
	rest = strings.TrimPrefix(rest, "\n")
	parts := strings.SplitN(rest, "\n", 2)
	subject = strings.TrimRight(parts[0], "\r")
	if len(parts) == 1 {
		return subject, ""
	}
	return subject, parts[1]
}

func parseNameStatusLine(line string) (FileChange, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return FileChange{}, false
	}
	code := fields[0]
	switch {
	case strings.HasPrefix(code, "R") || strings.HasPrefix(code, "C"):
		if len(fields) < 3 {
			return FileChange{}, false
		}
		sim := 0
		if len(code) > 1 {
			sim, _ = strconv.Atoi(code[1:])
		}
		status := "R"
		if strings.HasPrefix(code, "C") {
			status = "C"
		}
		return FileChange{
			Status:     status,
			OldPath:    filepath.ToSlash(fields[1]),
			Path:       filepath.ToSlash(fields[2]),
			Similarity: sim,
		}, true
	default:
		status := string(code[0])
		return FileChange{
			Status: status,
			Path:   filepath.ToSlash(fields[1]),
		}, true
	}
}

func collectContainingRefs(repoRoot string, commits []CommitRecord) (branches, tags, notes []string) {
	if len(commits) == 0 {
		return nil, nil, nil
	}
	// Use a bounded sample of tip-most commits to avoid O(commits * refs) blowups.
	sample := commits
	const maxSample = 20
	if len(sample) > maxSample {
		sample = sample[:maxSample]
		notes = append(notes, fmt.Sprintf("branch/tag containment checked for first %d commits only", maxSample))
	}
	branchSet := map[string]struct{}{}
	tagSet := map[string]struct{}{}
	for _, c := range sample {
		if out, err := gitOutput(repoRoot, "branch", "--contains", c.SHA); err == nil {
			for _, line := range strings.Split(out, "\n") {
				name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "* "))
				if name == "" || strings.HasPrefix(name, "(") {
					continue
				}
				branchSet[name] = struct{}{}
			}
		}
		if out, err := gitOutput(repoRoot, "tag", "--contains", c.SHA); err == nil {
			for _, line := range strings.Split(out, "\n") {
				name := strings.TrimSpace(line)
				if name == "" {
					continue
				}
				tagSet[name] = struct{}{}
			}
		}
	}
	return sortedKeys(branchSet), sortedKeys(tagSet), notes
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

func unixTime(s string) time.Time {
	sec, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

func fieldsNonEmpty(s string) []string {
	parts := strings.Fields(s)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedCommits(m map[string]*CommitRecord) []CommitRecord {
	out := make([]CommitRecord, 0, len(m))
	for _, c := range m {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CommitterTime.Equal(out[j].CommitterTime) {
			return out[i].CommitterTime.After(out[j].CommitterTime)
		}
		return out[i].SHA > out[j].SHA
	})
	return out
}
