package task

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"agents-workspace/internal/fsx"
	"agents-workspace/internal/root"
	"agents-workspace/internal/schema"

	"github.com/pelletier/go-toml/v2"
)

type Meta struct {
	SchemaVersion int               `toml:"schema_version"`
	ID            string            `toml:"id"`
	Status        schema.TaskStatus `toml:"status"`
	Parent        string            `toml:"parent"`
	Projects      []string          `toml:"projects"`
	CreatedAt     string            `toml:"created_at"`
	UpdatedAt     string            `toml:"updated_at"`
	CompletedAt   string            `toml:"completed_at,omitempty"`
	CancelledAt   string            `toml:"cancelled_at,omitempty"`
	CancelReason  string            `toml:"cancel_reason,omitempty"`
}

type Location struct {
	ID       string
	AbsDir   string
	RelDir   string
	Archived bool
	Meta     Meta
}

func ReadMeta(dir string) (Meta, error) {
	b, err := os.ReadFile(filepath.Join(dir, schema.FileTask))
	if err != nil {
		return Meta{}, err
	}
	var m Meta
	if err := toml.Unmarshal(b, &m); err != nil {
		return Meta{}, schema.Validation("task_meta_invalid", err.Error(), map[string]any{"dir": dir})
	}
	if m.SchemaVersion != schema.SchemaVersion {
		return Meta{}, schema.Incompatible("schema_mismatch", "task schema_version mismatch", map[string]any{
			"got": m.SchemaVersion, "want": schema.SchemaVersion,
		})
	}
	return m, nil
}

func WriteMeta(dir string, m Meta) error {
	m.UpdatedAt = root.NowRFC3339()
	b, err := toml.Marshal(m)
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomic(filepath.Join(dir, schema.FileTask), b, 0o644)
}

func Scan(wsRoot string) ([]Location, error) {
	var out []Location
	for _, pair := range []struct {
		base     string
		archived bool
	}{
		{filepath.Join(wsRoot, schema.DirWork), false},
		{filepath.Join(wsRoot, schema.DirArchive), true},
	} {
		if !fsx.Exists(pair.base) {
			continue
		}
		err := filepath.WalkDir(pair.base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			metaPath := filepath.Join(path, schema.FileTask)
			if !fsx.Exists(metaPath) {
				return nil
			}
			m, err := ReadMeta(path)
			if err != nil {
				return nil // skip broken; check will report
			}
			rel := root.Rel(wsRoot, path)
			out = append(out, Location{ID: m.ID, AbsDir: path, RelDir: rel, Archived: pair.archived || filepath.Base(filepath.Dir(path)) == schema.DirArchive && filepath.Base(path) == m.ID && filepath.Dir(path) == filepath.Join(wsRoot, schema.DirArchive), Meta: m})
			// Mark archived by which tree we started from
			out[len(out)-1].Archived = pair.archived
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func Find(wsRoot, id string) (*Location, error) {
	if err := schema.ValidateID(id); err != nil {
		return nil, schema.Validation("invalid_id", err.Error(), nil)
	}
	all, err := Scan(wsRoot)
	if err != nil {
		return nil, err
	}
	fold := schema.FoldKey(id)
	var found *Location
	for i := range all {
		if all[i].ID == id || schema.FoldKey(all[i].ID) == fold {
			if found != nil && found.ID != all[i].ID {
				return nil, schema.Conflict("case_conflict", "multiple tasks collide under case-insensitive comparison", nil)
			}
			loc := all[i]
			found = &loc
		}
	}
	if found == nil {
		return nil, schema.Operational("task_not_found", fmt.Sprintf("task %q not found", id), map[string]any{"id": id})
	}
	return found, nil
}

func ActiveChildren(wsRoot, parentID string) ([]Location, error) {
	all, err := Scan(wsRoot)
	if err != nil {
		return nil, err
	}
	var out []Location
	for _, loc := range all {
		if loc.Meta.Parent == parentID && !loc.Archived && loc.Meta.Status == schema.TaskActive {
			out = append(out, loc)
		}
	}
	return out, nil
}

func AllDescendants(wsRoot, parentID string) ([]Location, error) {
	all, err := Scan(wsRoot)
	if err != nil {
		return nil, err
	}
	byParent := map[string][]Location{}
	for _, loc := range all {
		if loc.Meta.Parent != "" {
			byParent[loc.Meta.Parent] = append(byParent[loc.Meta.Parent], loc)
		}
	}
	var out []Location
	var walk func(string)
	walk = func(id string) {
		for _, c := range byParent[id] {
			out = append(out, c)
			walk(c.ID)
		}
	}
	walk(parentID)
	return out, nil
}

func TouchUpdated(m *Meta) {
	m.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
}
