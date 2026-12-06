package pattern

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"

	"github.com/pelletier/go-toml/v2"
)

//go:embed builtin/*.toml
var builtinFS embed.FS

type Entry struct {
	Path     string `toml:"path"`
	Kind     string `toml:"kind"` // file | dir | pattern
	Pattern  string `toml:"pattern,omitempty"`
	Optional bool   `toml:"optional,omitempty"`
	Deferred bool   `toml:"deferred,omitempty"`
}

type Pattern struct {
	Name          string  `toml:"name"`
	SchemaVersion int     `toml:"schema_version"`
	Description   string  `toml:"description"`
	Entries       []Entry `toml:"entries"`
	Source        string  `toml:"-"`
}

func LoadBuiltins() (map[string]*Pattern, error) {
	out := map[string]*Pattern{}
	for _, name := range []string{"workspace.toml", "task.toml", "agent.toml"} {
		b, err := builtinFS.ReadFile("builtin/" + name)
		if err != nil {
			return nil, err
		}
		var p Pattern
		if err := toml.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		p.Source = "builtin:" + name
		out[p.Name] = &p
	}
	return out, nil
}

func LoadAll(wsRoot string) (map[string]*Pattern, error) {
	out, err := LoadBuiltins()
	if err != nil {
		return nil, err
	}
	customDir := filepath.Join(wsRoot, schema.DirLayout, schema.DirPatterns)
	entries, err := os.ReadDir(customDir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".toml") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(customDir, e.Name()))
		if err != nil {
			return nil, err
		}
		var p Pattern
		if err := toml.Unmarshal(b, &p); err != nil {
			return nil, schema.Validation("pattern_invalid", fmt.Sprintf("invalid pattern file %s", e.Name()), map[string]any{"cause": err.Error()})
		}
		if p.Name == "" {
			return nil, schema.Validation("pattern_invalid", "pattern name required", map[string]any{"file": e.Name()})
		}
		p.Source = "custom:" + e.Name()
		out[p.Name] = &p
	}
	return out, nil
}

func ValidateAll(patterns map[string]*Pattern) []string {
	var errs []string
	for name, p := range patterns {
		if p.SchemaVersion == 0 {
			errs = append(errs, fmt.Sprintf("%s: schema_version required", name))
		}
		seen := map[string]struct{}{}
		for _, e := range p.Entries {
			if e.Path == "" {
				errs = append(errs, fmt.Sprintf("%s: empty path", name))
				continue
			}
			if _, ok := seen[e.Path]; ok {
				errs = append(errs, fmt.Sprintf("%s: duplicate path %s", name, e.Path))
			}
			seen[e.Path] = struct{}{}
			switch e.Kind {
			case "file", "dir":
			case "pattern":
				if e.Pattern == "" {
					errs = append(errs, fmt.Sprintf("%s: pattern entry %s missing pattern name", name, e.Path))
				} else if _, ok := patterns[e.Pattern]; !ok {
					errs = append(errs, fmt.Sprintf("%s: unresolved pattern ref %s", name, e.Pattern))
				}
				if !e.Deferred && !e.Optional {
					// eager pattern refs: detect cycles
					if hasEagerCycle(patterns, e.Pattern, map[string]bool{name: true}) {
						errs = append(errs, fmt.Sprintf("%s: eager cycle involving %s", name, e.Pattern))
					}
				}
			default:
				errs = append(errs, fmt.Sprintf("%s: unsupported kind %q at %s", name, e.Kind, e.Path))
			}
			if strings.Contains(e.Path, "..") {
				errs = append(errs, fmt.Sprintf("%s: unsafe path %s", name, e.Path))
			}
		}
	}
	return errs
}

func hasEagerCycle(patterns map[string]*Pattern, name string, stack map[string]bool) bool {
	if stack[name] {
		return true
	}
	p, ok := patterns[name]
	if !ok {
		return false
	}
	stack[name] = true
	defer delete(stack, name)
	for _, e := range p.Entries {
		if e.Kind != "pattern" || e.Deferred || e.Optional {
			continue
		}
		if hasEagerCycle(patterns, e.Pattern, stack) {
			return true
		}
	}
	return false
}

func Instantiate(ws *root.Workspace, dest string, name string, params map[string]string) error {
	patterns, err := LoadAll(ws.Root)
	if err != nil {
		return err
	}
	if errs := ValidateAll(patterns); len(errs) > 0 {
		return schema.Validation("pattern_invalid", strings.Join(errs, "; "), nil)
	}
	p, ok := patterns[name]
	if !ok {
		return schema.Validation("pattern_not_found", fmt.Sprintf("pattern %q not found", name), nil)
	}
	absDest, _, err := fsx.ResolveUnder(ws.Root, dest)
	if err != nil {
		// allow dest equal to root for workspace pattern
		if filepath.Clean(dest) == "." || dest == "" || filepath.Clean(dest) == ws.Root {
			absDest = ws.Root
		} else {
			return err
		}
	}
	return instantiatePattern(ws, patterns, p, absDest, params, false)
}

func instantiatePattern(ws *root.Workspace, patterns map[string]*Pattern, p *Pattern, dest string, params map[string]string, forceOptional bool) error {
	if err := fsx.EnsureDir(dest, 0o755); err != nil {
		return err
	}
	for _, e := range p.Entries {
		if e.Optional && !forceOptional {
			continue
		}
		if e.Deferred || (e.Kind == "pattern" && strings.Contains(e.Path, "{")) {
			continue
		}
		rel := applyParams(e.Path, params)
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if _, err := fsx.RelContained(ws.Root, target); err != nil {
			return err
		}
		switch e.Kind {
		case "dir":
			if !fsx.Exists(target) {
				if err := fsx.EnsureDir(target, 0o755); err != nil {
					return err
				}
			}
		case "file":
			if !fsx.Exists(target) {
				content := defaultFileContent(filepath.Base(target))
				if err := fsx.WriteFileAtomic(target, []byte(content), 0o644); err != nil {
					return err
				}
			}
		case "pattern":
			ref, ok := patterns[e.Pattern]
			if !ok {
				return schema.Validation("pattern_not_found", e.Pattern, nil)
			}
			if err := instantiatePattern(ws, patterns, ref, target, params, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyParams(path string, params map[string]string) string {
	out := path
	for k, v := range params {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

func defaultFileContent(base string) string {
	switch base {
	case schema.FileTaskMD:
		return "# Task\n\n## Objective\n\n## Scope\n\n## Constraints\n\n## Acceptance Criteria\n"
	case schema.FileAgentsMD:
		return "# AGENTS.md\n\nShared instructions for agents using this workspace.\n"
	case schema.FileConfig:
		return "schema_version = 1\n"
	case schema.FileTask:
		return ""
	case schema.FileAgent:
		return ""
	default:
		return ""
	}
}

func ListNames(wsRoot string) ([]map[string]any, error) {
	patterns, err := LoadAll(wsRoot)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, name := range []string{"workspace", "task", "agent"} {
		if p, ok := patterns[name]; ok {
			out = append(out, map[string]any{
				"name":        p.Name,
				"source":      p.Source,
				"description": p.Description,
			})
			delete(patterns, name)
		}
	}
	for name, p := range patterns {
		out = append(out, map[string]any{
			"name":        name,
			"source":      p.Source,
			"description": p.Description,
		})
	}
	return out, nil
}
