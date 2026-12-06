package inbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tracer-mohist/agent-cairn/internal/event"
	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
)

func Intake(ws *root.Workspace, source, asName string, lp lock.Provider) (map[string]any, error) {
	absSrc, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	if !fsx.Exists(absSrc) {
		return nil, schema.Operational("source_missing", fmt.Sprintf("source not found: %s", source), nil)
	}
	if err := fsx.RejectSymlink(absSrc); err != nil {
		return nil, err
	}
	name := asName
	if name == "" {
		name = filepath.Base(absSrc)
	}
	if err := fsx.ValidatePathSegment(name); err != nil {
		return nil, err
	}
	dest := filepath.Join(ws.Root, schema.DirInbox, name)
	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(lock.PathLock(ws.Root, filepath.Join(schema.DirInbox, name))); err != nil {
		return nil, err
	}
	defer multi.Release()
	if err := fsx.CopyTree(absSrc, dest); err != nil {
		return nil, err
	}
	destRel := root.Rel(ws.Root, dest)
	warns := event.TryEmit(ws.Root, lp, event.Draft{
		Kind:    event.KindIntakeReceived,
		Actor:   event.ActorWorkspace,
		Subject: destRel,
		Result:  "ok",
		Changes: []string{"name=" + name},
	})
	return event.WithWarnings(map[string]any{
		"source": absSrc,
		"dest":   destRel,
	}, warns), nil
}

func List(ws *root.Workspace) ([]map[string]any, error) {
	dir := filepath.Join(ws.Root, schema.DirInbox)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		kind := "file"
		if e.IsDir() {
			kind = "dir"
		}
		out = append(out, map[string]any{
			"name": e.Name(),
			"kind": kind,
			"size": info.Size(),
		})
	}
	return out, nil
}

// ValidateItemName requires a single inbox entry name (no path separators or ".."/".").
// Shared by discard and task import so UX stays consistent across platforms
// (reject both / and \ even when the host OS treats only one as a separator).
func ValidateItemName(item string) error {
	if item == "" || item == "." || item == ".." || strings.ContainsAny(item, `\/`) || filepath.Base(item) != item {
		return schema.Validation("invalid_item", "item must be a single inbox name", nil)
	}
	return nil
}

func Discard(ws *root.Workspace, item string, lp lock.Provider) (map[string]any, error) {
	if err := ValidateItemName(item); err != nil {
		return nil, err
	}
	path := filepath.Join(ws.Root, schema.DirInbox, item)
	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(lock.PathLock(ws.Root, filepath.Join(schema.DirInbox, item))); err != nil {
		return nil, err
	}
	defer multi.Release()
	if !fsx.Exists(path) {
		return nil, schema.Operational("inbox_item_missing", fmt.Sprintf("inbox item %q not found", item), nil)
	}
	if err := os.RemoveAll(path); err != nil {
		return nil, schema.Operational("discard_failed", err.Error(), nil)
	}
	warns := event.TryEmit(ws.Root, lp, event.Draft{
		Kind:    event.KindInboxDiscarded,
		Actor:   event.ActorWorkspace,
		Subject: filepath.ToSlash(filepath.Join(schema.DirInbox, item)),
		Result:  "ok",
		Changes: []string{"item=" + item},
	})
	return event.WithWarnings(map[string]any{"discarded": item}, warns), nil
}
