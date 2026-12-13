package root

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/schema"

	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	SchemaVersion int `toml:"schema_version"`
}

type Workspace struct {
	Root   string
	Config Config
}

// DefaultAgentsMD is the short shared-instructions file created with a workspace.
// The decision guide stays in `agents-workspace skill` so this file stays a pointer.
const DefaultAgentsMD = "# AGENTS.md\n\n" +
	"Shared instructions for agents using this workspace.\n\n" +
	"Use `agents-workspace` to manage tasks, agents, and material flow.\n" +
	"Run `agents-workspace skill` for the decision guide.\n"

func Find(explicit string) (*Workspace, error) {
	var start string
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return nil, err
		}
		return loadAt(abs)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	start = cwd
	dir := start
	for {
		cfg := filepath.Join(dir, schema.DirLayout, schema.FileConfig)
		if fsx.Exists(cfg) {
			return loadAt(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return nil, schema.Operational("workspace_not_found", "workspace root not found; pass --root or run from inside a workspace", map[string]any{
		"cwd": start,
	})
}

func loadAt(root string) (*Workspace, error) {
	cfgPath := filepath.Join(root, schema.DirLayout, schema.FileConfig)
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, schema.Operational("config_unreadable", err.Error(), map[string]any{"path": cfgPath})
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, schema.Validation("config_invalid", "invalid config.toml", map[string]any{"cause": err.Error()})
	}
	if cfg.SchemaVersion == 0 {
		return nil, schema.Validation("config_invalid", "schema_version missing", nil)
	}
	if cfg.SchemaVersion > schema.SchemaVersion {
		return nil, schema.Incompatible("schema_too_new", fmt.Sprintf("workspace schema_version %d is newer than CLI %d", cfg.SchemaVersion, schema.SchemaVersion), map[string]any{
			"workspace": cfg.SchemaVersion,
			"cli":       schema.SchemaVersion,
		})
	}
	return &Workspace{Root: root, Config: cfg}, nil
}

func (w *Workspace) RequireCurrentSchema() error {
	if w.Config.SchemaVersion < schema.SchemaVersion {
		return schema.Incompatible("schema_too_old", fmt.Sprintf("workspace schema_version %d requires migrate (CLI %d)", w.Config.SchemaVersion, schema.SchemaVersion), map[string]any{
			"workspace": w.Config.SchemaVersion,
			"cli":       schema.SchemaVersion,
		})
	}
	return nil
}

func Init(root string) (*Workspace, bool, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, false, err
	}
	cfgPath := filepath.Join(abs, schema.DirLayout, schema.FileConfig)
	created := false
	if !fsx.Exists(cfgPath) {
		if err := fsx.EnsureDir(filepath.Join(abs, schema.DirLayout, schema.DirPatterns), 0o755); err != nil {
			return nil, false, err
		}
		if err := fsx.EnsureDir(filepath.Join(abs, schema.DirLayout, schema.DirLocks), 0o755); err != nil {
			return nil, false, err
		}
		if err := fsx.EnsureDir(filepath.Join(abs, schema.DirLayout, schema.DirTx), 0o755); err != nil {
			return nil, false, err
		}
		cfg := Config{SchemaVersion: schema.SchemaVersion}
		b, err := toml.Marshal(cfg)
		if err != nil {
			return nil, false, err
		}
		if err := fsx.WriteFileAtomic(cfgPath, b, 0o644); err != nil {
			return nil, false, err
		}
		created = true
	} else {
		// Idempotent: verify readable/compatible, never overwrite.
		ws, err := loadAt(abs)
		if err != nil {
			return nil, false, err
		}
		_ = ws
	}

	for _, d := range []string{schema.DirShared, schema.DirProjects, schema.DirInbox, schema.DirWork, schema.DirArchive} {
		p := filepath.Join(abs, d)
		if !fsx.Exists(p) {
			if err := fsx.EnsureDir(p, 0o755); err != nil {
				return nil, created, err
			}
			created = true
		}
	}
	// Event notes control-plane dir (auxiliary history; empty until first emit).
	eventsDir := filepath.Join(abs, schema.DirLayout, "events")
	if !fsx.Exists(eventsDir) {
		if err := fsx.EnsureDir(eventsDir, 0o755); err != nil {
			return nil, created, err
		}
		created = true
	}
	agentsMD := filepath.Join(abs, schema.FileAgentsMD)
	if !fsx.Exists(agentsMD) {
		content := DefaultAgentsMD
		if err := fsx.WriteFileAtomic(agentsMD, []byte(content), 0o644); err != nil {
			return nil, created, err
		}
		created = true
	}
	ws, err := loadAt(abs)
	if err != nil {
		return nil, created, err
	}
	return ws, created, nil
}

func NowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func Rel(root, abs string) string {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(rel)
}
