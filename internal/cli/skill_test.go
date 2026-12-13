package cli_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tracer-mohist/agent-cairn/internal/cli"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/skill"
)

func TestExecCLIHelper(_ *testing.T) {
	if os.Getenv("BE_CLI") != "1" {
		return
	}
	raw := os.Getenv("CLI_ARGS")
	var args []string
	if raw != "" {
		args = strings.Split(raw, "\x1f")
	}
	os.Exit(cli.Main(args))
}

func TestSkillDoesNotTouchWorkspace(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "no-such-workspace")
	code, stdout, stderr := execCLI(t, dir, []string{"AGENTS_WORKSPACE_ROOT=" + missing}, "skill")
	if code != schema.ExitOK {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
	if !strings.HasPrefix(stdout, "---\nname: agents-workspace\n") {
		t.Fatalf("stdout head = %q", stdout[:min(120, len(stdout))])
	}
	if !strings.Contains(stdout, cli.Version) {
		t.Fatal("stdout missing CLI version")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("skill created files: %v", entries)
	}

	code, stdoutEq, stderr := execCLI(t, dir, nil, "skill", "--format=snippet")
	if code != schema.ExitOK {
		t.Fatalf("equals form code=%d stderr=%s", code, stderr)
	}
	code, stdoutSp, stderr := execCLI(t, dir, nil, "skill", "--format", "snippet")
	if code != schema.ExitOK {
		t.Fatalf("spaced form code=%d stderr=%s", code, stderr)
	}
	if stdoutEq != stdoutSp {
		t.Fatal("--format=snippet and --format snippet differ")
	}
	if strings.HasPrefix(stdoutSp, "---") {
		t.Fatal("snippet kept the YAML header")
	}
	want, err := skill.Render(skill.FormatSnippet, skill.DefaultFacts(cli.Version))
	if err != nil {
		t.Fatal(err)
	}
	if stdoutSp != want {
		t.Fatal("snippet stdout != Render")
	}
}

func TestSkillJSONEnvelope(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := execCLI(t, dir, nil, "--json", "skill", "--format", "snippet")
	if code != schema.ExitOK {
		t.Fatalf("code=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var envelope struct {
		SchemaVersion int    `json:"schema_version"`
		OK            bool   `json:"ok"`
		Command       string `json:"command"`
		Data          struct {
			Version       string `json:"version"`
			SchemaVersion int    `json:"schema_version"`
			Format        string `json:"format"`
			Content       string `json:"content"`
		} `json:"data"`
		Warnings []string `json:"warnings"`
		Error    any      `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || envelope.Command != "skill" || envelope.Error != nil {
		t.Fatalf("envelope = %+v", envelope)
	}
	if envelope.SchemaVersion != schema.SchemaVersion {
		t.Fatalf("envelope schema = %d", envelope.SchemaVersion)
	}
	if envelope.Data.Version != cli.Version || envelope.Data.SchemaVersion != schema.SchemaVersion {
		t.Fatalf("data version = %+v", envelope.Data)
	}
	if envelope.Data.Format != skill.FormatSnippet {
		t.Fatalf("format = %s", envelope.Data.Format)
	}
	_, human, _ := execCLI(t, dir, nil, "skill", "--format", "snippet")
	if envelope.Data.Content != human {
		t.Fatal("json content != human stdout")
	}
	if len(envelope.Warnings) != 0 {
		t.Fatalf("warnings = %v", envelope.Warnings)
	}
}

func TestSkillUsageDoesNotWrite(t *testing.T) {
	dir := t.TempDir()
	code, stdout, _ := execCLI(t, dir, nil, "--json", "skill", "--format", "nope")
	if code != schema.ExitUsage {
		t.Fatalf("invalid format code=%d stdout=%s", code, stdout)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.OK || envelope.Error.Code != "invalid_format" {
		t.Fatalf("error = %+v", envelope)
	}
	code, _, _ = execCLI(t, dir, nil, "skill", "--output", "SKILL.md")
	if code != schema.ExitUsage {
		t.Fatalf("--output code=%d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); !os.IsNotExist(err) {
		t.Fatal("skill wrote SKILL.md")
	}
	code, stdout, _ = execCLI(t, dir, nil, "--json", "skill", "--format")
	if code != schema.ExitUsage {
		t.Fatalf("missing format code=%d", code)
	}
	if !strings.Contains(stdout, "missing_format") {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestDispatchMatchesSkillCommands(t *testing.T) {
	got := switchLiterals(t, "cli.go", "Main", "cmd")
	want := map[string]struct{}{}
	for _, c := range skill.Commands() {
		want[c.Name] = struct{}{}
	}
	if len(got) != len(want) {
		t.Fatalf("Main cases %v, catalog %v", keys(got), keys(want))
	}
	for name := range want {
		if _, ok := got[name]; !ok {
			t.Errorf("catalog command %s is not dispatched", name)
		}
	}
}

func TestSubcommandsMatchSkillVerbs(t *testing.T) {
	funcs := map[string]string{
		"task":     "runTask",
		"resource": "runResource",
		"pattern":  "runPattern",
		"inbox":    "runInbox",
		"note":     "runNote",
	}
	for command, fn := range funcs {
		got := switchLiterals(t, "cli.go", fn, "sub")
		verbs, ok := skill.Verbs(command)
		if !ok {
			t.Fatalf("catalog missing %s", command)
		}
		want := map[string]struct{}{}
		for _, v := range verbs {
			want[v] = struct{}{}
		}
		if len(got) != len(want) {
			t.Fatalf("%s cases %v, catalog %v", command, keys(got), keys(want))
		}
		for name := range want {
			if _, ok := got[name]; !ok {
				t.Errorf("%s verb %s is not dispatched", command, name)
			}
		}
	}
	src, err := os.ReadFile("cli.go")
	if err != nil {
		t.Fatal(err)
	}
	guide, err := skill.Render(skill.FormatSnippet, skill.DefaultFacts(cli.Version))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "task role set") && !strings.Contains(guide, "role set") {
		t.Fatal("skill dropped task role set")
	}
}

func TestHelpListsSkillCommands(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := execCLI(t, dir, nil, "help")
	if code != schema.ExitOK {
		t.Fatalf("help code=%d stderr=%s", code, stderr)
	}
	for _, c := range skill.Commands() {
		if !strings.Contains(stdout, "\n  "+c.Name+" ") && !strings.Contains(stdout, "\n  "+c.Name+"\n") {
			t.Errorf("help missing command %s", c.Name)
		}
	}
}

func TestSchemaConstantsMatchSkill(t *testing.T) {
	envConsts := constLiterals(t, filepath.Join("..", "schema", "schema.go"), func(name string) bool {
		return strings.HasPrefix(name, "Env")
	})
	guide, err := skill.Render(skill.FormatSkill, skill.DefaultFacts(cli.Version))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range envConsts {
		unquoted, err := strconv.Unquote(value)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(guide, unquoted) {
			t.Errorf("guide missing %s (%s)", name, unquoted)
		}
	}
	exitConsts := constLiterals(t, filepath.Join("..", "schema", "schema.go"), func(name string) bool {
		return strings.HasPrefix(name, "Exit")
	})
	rows := map[string]struct{}{}
	for _, line := range strings.Split(guide, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Code") || strings.HasPrefix(line, "|---") {
			continue
		}
		fields := strings.Split(line, "|")
		if len(fields) < 3 {
			continue
		}
		code := strings.TrimSpace(fields[1])
		if _, err := strconv.Atoi(code); err != nil {
			continue
		}
		rows[code] = struct{}{}
	}
	if len(exitConsts) != len(rows) {
		t.Fatalf("schema exits %v, guide rows %v", exitConsts, rows)
	}
	for name, value := range exitConsts {
		if _, ok := rows[value]; !ok {
			t.Errorf("guide missing exit %s=%s", name, value)
		}
	}
}

func TestInitAgentsMDPointsAtSkill(t *testing.T) {
	dir := t.TempDir()
	if code := cli.Main([]string{"--json", "init", dir}); code != schema.ExitOK {
		t.Fatalf("init code=%d", code)
	}
	got, err := os.ReadFile(filepath.Join(dir, schema.FileAgentsMD))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != root.DefaultAgentsMD {
		t.Fatalf("AGENTS.md = %q", got)
	}
	if !strings.Contains(string(got), "agents-workspace skill") {
		t.Fatal("missing skill pointer")
	}
	if strings.Count(string(got), "\n") > 8 {
		t.Fatalf("AGENTS.md is %d lines", strings.Count(string(got), "\n"))
	}
	if err := os.Remove(filepath.Join(dir, schema.FileAgentsMD)); err != nil {
		t.Fatal(err)
	}
	if code := cli.Main([]string{"--json", "--root", dir, "create", ".", "--pattern", "workspace"}); code != schema.ExitOK {
		t.Fatalf("create workspace code=%d", code)
	}
	got, err = os.ReadFile(filepath.Join(dir, schema.FileAgentsMD))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != root.DefaultAgentsMD {
		t.Fatalf("pattern AGENTS.md = %q", got)
	}
}

func execCLI(t *testing.T, dir string, extra []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestExecCLIHelper$")
	cmd.Dir = dir
	env := make([]string, 0, len(os.Environ())+len(extra)+2)
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "AGENTS_WORKSPACE_") || strings.HasPrefix(e, "BE_CLI=") || strings.HasPrefix(e, "CLI_ARGS=") {
			continue
		}
		env = append(env, e)
	}
	env = append(env, "BE_CLI=1", "CLI_ARGS="+strings.Join(args, "\x1f"))
	env = append(env, extra...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("exec: %v", err)
		}
		code = ee.ExitCode()
	}
	return code, stdout.String(), stderr.String()
}

func switchLiterals(t *testing.T, filename, funcName, tag string) map[string]struct{} {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var body *ast.BlockStmt
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == funcName && fn.Body != nil {
			body = fn.Body
			break
		}
	}
	if body == nil {
		t.Fatalf("func %s not found", funcName)
	}
	out := map[string]struct{}{}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		sw, ok := n.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		id, ok := sw.Tag.(*ast.Ident)
		if !ok || id.Name != tag {
			return true
		}
		found = true
		for _, stmt := range sw.Body.List {
			clause, ok := stmt.(*ast.CaseClause)
			if !ok {
				continue
			}
			for _, expr := range clause.List {
				lit, ok := expr.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				value, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasPrefix(value, "-") {
					continue
				}
				out[value] = struct{}{}
			}
		}
		return true
	})
	if !found {
		t.Fatalf("%s has no switch on %s", funcName, tag)
	}
	return out
}

func constLiterals(t *testing.T, filename string, pred func(string) bool) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range spec.Names {
			if !pred(name.Name) || i >= len(spec.Values) {
				continue
			}
			lit, ok := spec.Values[i].(*ast.BasicLit)
			if !ok {
				continue
			}
			out[name.Name] = lit.Value
		}
		return true
	})
	if len(out) == 0 {
		t.Fatal("no constants matched")
	}
	return out
}

func keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
