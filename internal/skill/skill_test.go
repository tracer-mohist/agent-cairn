package skill

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func TestRenderSkillAndSnippet(t *testing.T) {
	facts := DefaultFacts("1.2.3")
	full, err := Render(FormatSkill, facts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(full, "---\nname: agents-workspace\n") {
		t.Fatalf("skill header:\n%s", head(full))
	}
	header, body := splitHeader(t, full)
	lines := strings.Split(strings.TrimSuffix(header, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("header keys = %q", lines)
	}
	if !strings.HasPrefix(lines[0], "name: ") || !strings.HasPrefix(lines[1], "description: ") {
		t.Fatalf("header = %q", header)
	}
	snippet, err := Render(FormatSnippet, facts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(snippet, "\n---\n") || strings.HasPrefix(snippet, "---\n") {
		t.Fatal("snippet still has a YAML header")
	}
	if snippet != body {
		t.Fatal("snippet is not the skill body")
	}
	if !strings.HasSuffix(full, "\n") || strings.HasSuffix(full, "\n\n") {
		t.Fatal("skill trailing newline")
	}
	if !strings.HasSuffix(snippet, "\n") || strings.HasSuffix(snippet, "\n\n") {
		t.Fatal("snippet trailing newline")
	}
	again, err := Render(FormatSkill, facts)
	if err != nil {
		t.Fatal(err)
	}
	if again != full {
		t.Fatal("render is not deterministic")
	}
}

func TestGuideLength(t *testing.T) {
	full, err := Render(FormatSkill, DefaultFacts("1.2.3"))
	if err != nil {
		t.Fatal(err)
	}
	n := strings.Count(strings.TrimSuffix(full, "\n"), "\n") + 1
	if n < 100 || n > 150 {
		t.Fatalf("skill is %d lines, want 100–150", n)
	}
}

func TestInjectedVersionAndSurface(t *testing.T) {
	const version = "9.9.9-test"
	full, err := Render(FormatSkill, DefaultFacts(version))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(full, version) {
		t.Fatalf("missing CLI version %s", version)
	}
	if !strings.Contains(full, fmt.Sprintf("schema_version %d", schema.SchemaVersion)) {
		t.Fatalf("missing schema_version %d", schema.SchemaVersion)
	}
	for _, code := range []int{schema.ExitInternal, schema.ExitConflict, schema.ExitOperational, schema.ExitIncompatible} {
		if !strings.Contains(full, fmt.Sprintf("Exit %d", code)) {
			t.Errorf("prose missing Exit %d", code)
		}
	}
	for _, c := range Commands() {
		row := commandRow(t, full, c.Name)
		for _, verb := range c.Verbs {
			if !strings.Contains(row, verb) {
				t.Errorf("command %s row missing verb %s: %s", c.Name, verb, row)
			}
		}
	}
	found := map[string]struct{}{}
	for _, name := range regexp.MustCompile(`AGENTS_WORKSPACE_[A-Z0-9_]+`).FindAllString(full, -1) {
		found[name] = struct{}{}
	}
	wantEnv := map[string]struct{}{
		schema.EnvRoot:  {},
		schema.EnvTask:  {},
		schema.EnvAgent: {},
	}
	if len(found) != len(wantEnv) {
		t.Fatalf("env names = %v, want %v", found, wantEnv)
	}
	for name := range wantEnv {
		if _, ok := found[name]; !ok {
			t.Errorf("missing env %s", name)
		}
	}
}

func TestExitTableMatchesConstructors(t *testing.T) {
	full, err := Render(FormatSnippet, DefaultFacts("1.2.3"))
	if err != nil {
		t.Fatal(err)
	}
	rows := parseExitTable(t, full)
	wantNames := map[int]string{
		schema.ExitOK:           "success",
		schema.ExitInternal:     "internal",
		schema.ExitUsage:        "usage",
		schema.ExitValidation:   "validation",
		schema.ExitConflict:     "conflict",
		schema.ExitOperational:  "operational",
		schema.ExitIncompatible: "incompatible",
	}
	if len(rows) != len(wantNames) {
		t.Fatalf("exit rows = %d, want %d", len(rows), len(wantNames))
	}
	for code, name := range wantNames {
		row, ok := rows[code]
		if !ok {
			t.Errorf("missing exit %d", code)
			continue
		}
		if row.name != name {
			t.Errorf("exit %d name = %s, want %s", code, row.name, name)
		}
	}
	samples := []*schema.Error{
		schema.Internal("m", nil),
		schema.Usage("c", "m", nil),
		schema.Validation("c", "m", nil),
		schema.Conflict("c", "m", nil),
		schema.Operational("c", "m", nil),
		schema.Incompatible("c", "m", nil),
	}
	if rows[schema.ExitOK].retryable {
		t.Fatal("success marked retryable")
	}
	for _, sample := range samples {
		row, ok := rows[sample.ExitCode]
		if !ok {
			t.Errorf("no row for constructor exit %d", sample.ExitCode)
			continue
		}
		if row.retryable != sample.Retryable {
			t.Errorf("exit %d retryable = %v, constructor = %v", sample.ExitCode, row.retryable, sample.Retryable)
		}
	}
}

func TestNoVendorPaths(t *testing.T) {
	full, err := Render(FormatSkill, DefaultFacts("1.2.3"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("builtin/SKILL.md.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	blob := full + "\n" + string(raw)
	for _, banned := range []string{".claude", ".cursor", ".windsurf", "copilot", ".codex"} {
		if strings.Contains(strings.ToLower(blob), banned) {
			t.Errorf("guide mentions vendor path %q", banned)
		}
	}
}

func TestRejectsBadFactsAndFormat(t *testing.T) {
	if _, err := Render("html", DefaultFacts("1.2.3")); err == nil {
		t.Fatal("expected unknown format")
	}
	facts := DefaultFacts("")
	if _, err := Render(FormatSkill, facts); err == nil {
		t.Fatal("expected missing version")
	}
	facts = DefaultFacts("1.2.3")
	facts.Commands = nil
	if _, err := Render(FormatSkill, facts); err == nil {
		t.Fatal("expected missing commands")
	}
}

func TestSurfaceUnique(t *testing.T) {
	seen := map[string]struct{}{}
	for _, c := range Commands() {
		if c.Name == "" {
			t.Fatal("empty command name")
		}
		if strings.Contains(c.Summary, "|") {
			t.Errorf("%s summary contains a table pipe", c.Name)
		}
		if _, ok := seen[c.Name]; ok {
			t.Errorf("duplicate command %s", c.Name)
		}
		seen[c.Name] = struct{}{}
		verbs := map[string]struct{}{}
		for _, v := range c.Verbs {
			if _, ok := verbs[v]; ok {
				t.Errorf("duplicate verb %s %s", c.Name, v)
			}
			verbs[v] = struct{}{}
		}
	}
	codes := map[int]struct{}{}
	for _, e := range Exits() {
		if _, ok := codes[e.Code]; ok {
			t.Errorf("duplicate exit %d", e.Code)
		}
		codes[e.Code] = struct{}{}
	}
}

type exitRow struct {
	name      string
	retryable bool
}

func parseExitTable(t *testing.T, content string) map[int]exitRow {
	t.Helper()
	section := between(t, content, "## Exit codes\n", "\n## Commands\n")
	rows := map[int]exitRow{}
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Code") || strings.HasPrefix(line, "|---") {
			continue
		}
		cells := splitRow(line)
		if len(cells) != 4 {
			t.Fatalf("exit row %q", line)
		}
		code, err := strconv.Atoi(cells[0])
		if err != nil {
			t.Fatal(err)
		}
		rows[code] = exitRow{name: cells[1], retryable: cells[2] == "yes"}
	}
	if len(rows) == 0 {
		t.Fatal("no exit rows")
	}
	return rows
}

func commandRow(t *testing.T, content, name string) string {
	t.Helper()
	needle := "| `" + name + "` |"
	i := strings.Index(content, needle)
	if i < 0 {
		t.Fatalf("missing command row %s", name)
	}
	rest := content[i:]
	j := strings.Index(rest, "\n")
	if j < 0 {
		t.Fatalf("unterminated command row %s", name)
	}
	return rest[:j]
}

func splitHeader(t *testing.T, doc string) (string, string) {
	t.Helper()
	if !strings.HasPrefix(doc, "---\n") {
		t.Fatal("missing header open")
	}
	rest := strings.TrimPrefix(doc, "---\n")
	i := strings.Index(rest, "\n---\n")
	if i < 0 {
		t.Fatal("missing header close")
	}
	header := rest[:i]
	body := strings.TrimLeft(rest[i+len("\n---\n"):], "\n")
	return header, body
}

func between(t *testing.T, content, start, end string) string {
	t.Helper()
	i := strings.Index(content, start)
	if i < 0 {
		t.Fatalf("missing %q", start)
	}
	rest := content[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		t.Fatalf("missing %q", end)
	}
	return rest[:j]
}

func splitRow(line string) []string {
	parts := strings.Split(line, "|")
	var cells []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		cells = append(cells, p)
	}
	return cells
}

func head(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
