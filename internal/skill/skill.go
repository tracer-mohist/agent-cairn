// Package skill renders the static agents-workspace decision guide.
// The text is embedded in the binary. It does not read a workspace.
package skill

import (
	"bytes"
	"embed"
	"fmt"
	"strings"
	"text/template"

	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

//go:embed builtin/SKILL.md.tmpl
var templateFS embed.FS

const (
	FormatSkill   = "skill"
	FormatSnippet = "snippet"
)

// Facts are the values injected into the embedded guide.
type Facts struct {
	Version       string
	SchemaVersion int
	Commands      []Command
	Env           []EnvBinding
	Exits         []Exit
}

type view struct {
	Version       string
	SchemaVersion int
	EnvTable      string
	ExitTable     string
	CommandTable  string
}

// ValidFormat reports whether format is a supported skill output.
func ValidFormat(format string) bool {
	return format == FormatSkill || format == FormatSnippet
}

// DefaultFacts stamps the guide with the CLI version and the schema
// constants this binary was built with.
func DefaultFacts(cliVersion string) Facts {
	return Facts{
		Version:       cliVersion,
		SchemaVersion: schema.SchemaVersion,
		Commands:      Commands(),
		Env:           Env(),
		Exits:         Exits(),
	}
}

// Render returns the guide in the requested format.
// FormatSkill is a SKILL.md document (YAML header plus body).
// FormatSnippet is the body only, for AGENTS.md or a system prompt.
// The result ends with a single trailing newline.
func Render(format string, facts Facts) (string, error) {
	if !ValidFormat(format) {
		return "", fmt.Errorf("unknown skill format %q", format)
	}
	if err := validateFacts(facts); err != nil {
		return "", err
	}
	raw, err := templateFS.ReadFile("builtin/SKILL.md.tmpl")
	if err != nil {
		return "", err
	}
	tmpl, err := template.New("SKILL.md").Option("missingkey=error").Parse(string(raw))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, view{
		Version:       facts.Version,
		SchemaVersion: facts.SchemaVersion,
		EnvTable:      envTable(facts.Env),
		ExitTable:     exitTable(facts.Exits),
		CommandTable:  commandTable(facts.Commands),
	}); err != nil {
		return "", err
	}
	doc := buf.String()
	if !strings.HasPrefix(doc, "---\n") {
		return "", fmt.Errorf("skill template missing YAML header")
	}
	if format == FormatSnippet {
		body, err := stripHeader(doc)
		if err != nil {
			return "", err
		}
		doc = body
	}
	if !strings.HasSuffix(doc, "\n") {
		doc += "\n"
	}
	return doc, nil
}

func validateFacts(facts Facts) error {
	if facts.Version == "" || facts.SchemaVersion <= 0 {
		return fmt.Errorf("skill facts missing version")
	}
	if len(facts.Commands) == 0 || len(facts.Env) == 0 || len(facts.Exits) == 0 {
		return fmt.Errorf("skill facts missing surface")
	}
	return nil
}

func stripHeader(doc string) (string, error) {
	rest := strings.TrimPrefix(doc, "---\n")
	i := strings.Index(rest, "\n---\n")
	if i < 0 {
		return "", fmt.Errorf("skill template unclosed YAML header")
	}
	body := strings.TrimLeft(rest[i+len("\n---\n"):], "\n")
	if body == "" {
		return "", fmt.Errorf("skill template empty body")
	}
	return body, nil
}

func envTable(envs []EnvBinding) string {
	lines := []string{
		"| Flag | Environment | Meaning |",
		"|------|-------------|--------|",
	}
	for _, e := range envs {
		name := "-"
		if e.Name != "" {
			name = "`" + e.Name + "`"
		}
		lines = append(lines, fmt.Sprintf("| `%s` | %s | %s |", e.Flag, name, e.Meaning))
	}
	return strings.Join(lines, "\n")
}

func exitTable(exits []Exit) string {
	lines := []string{
		"| Code | Name | Retryable | What to do |",
		"|------|------|-----------|------------|",
	}
	for _, e := range exits {
		retry := "no"
		if e.Retryable {
			retry = "yes"
		}
		lines = append(lines, fmt.Sprintf("| %d | %s | %s | %s |", e.Code, e.Name, retry, e.Action))
	}
	return strings.Join(lines, "\n")
}

func commandTable(cmds []Command) string {
	lines := []string{
		"| Command | What it is for |",
		"|---------|----------------|",
	}
	for _, c := range cmds {
		summary := c.Summary
		if len(c.Verbs) > 0 {
			summary += ": " + strings.Join(c.Verbs, ", ")
		}
		lines = append(lines, fmt.Sprintf("| `%s` | %s |", c.Name, summary))
	}
	return strings.Join(lines, "\n")
}
