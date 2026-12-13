package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/tracer-mohist/agent-cairn/internal/output"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/skill"
)

// skillPayload is the JSON data object for `skill`.
// Human mode prints Content directly so the guide stays pasteable.
type skillPayload struct {
	Version       string `json:"version"`
	SchemaVersion int    `json:"schema_version"`
	Format        string `json:"format"`
	Content       string `json:"content"`
}

func runSkill(g *Global, args []string) int {
	p := output.New(g.JSON, "skill")
	format, serr := parseSkillArgs(args)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	content, err := skill.Render(format, skill.DefaultFacts(Version))
	if err != nil {
		return p.Fail(schema.Internal("skill render failed", err), nil)
	}
	payload := skillPayload{
		Version:       Version,
		SchemaVersion: schema.SchemaVersion,
		Format:        format,
		Content:       content,
	}
	if g.JSON {
		return p.Success(payload, nil)
	}
	if _, err := fmt.Fprint(os.Stdout, content); err != nil {
		return p.Fail(schema.Internal("stdout write failed", err), nil)
	}
	return schema.ExitOK
}

func parseSkillArgs(args []string) (string, *schema.Error) {
	format := skill.FormatSkill
	seenFormat := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format" && i+1 < len(args):
			if seenFormat {
				return "", schema.Usage("duplicate_format", "usage: skill [--format skill|snippet]", nil)
			}
			i++
			format = args[i]
			seenFormat = true
		case strings.HasPrefix(a, "--format="):
			if seenFormat {
				return "", schema.Usage("duplicate_format", "usage: skill [--format skill|snippet]", nil)
			}
			format = strings.TrimPrefix(a, "--format=")
			seenFormat = true
		case a == "--format":
			return "", schema.Usage("missing_format", "usage: skill [--format skill|snippet]", nil)
		default:
			return "", schema.Usage("unexpected_arg", "usage: skill [--format skill|snippet]", map[string]any{"arg": a})
		}
	}
	if !skill.ValidFormat(format) {
		return "", schema.Usage("invalid_format", "usage: skill [--format skill|snippet]", map[string]any{"format": format})
	}
	return format, nil
}
