package recover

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
	"github.com/tracer-mohist/agent-cairn/internal/tx"
)

func Run(ws *root.Workspace, dryRun bool) (map[string]any, error) {
	pending, err := tx.ListPending(ws.Root)
	if err != nil {
		return nil, err
	}
	actions := []map[string]any{}
	applied := 0
	for _, rec := range pending {
		action := map[string]any{
			"id":    rec.ID,
			"op":    rec.Op,
			"stage": rec.Stage,
		}
		switch rec.Op {
		case "task_create":
			handleTaskCreate(ws, rec, dryRun, action)
		case "agent_join":
			handleAgentJoin(ws, rec, dryRun, action)
		case "promote":
			handlePromote(ws, rec, dryRun, action)
		default:
			action["decision"] = "stop_ambiguous"
			action["note"] = "no safe automatic recovery rule"
		}
		if !dryRun && decisionApplied(action) {
			applied++
		}
		actions = append(actions, action)
	}
	out := map[string]any{
		"pending": len(pending),
		"dry_run": dryRun,
		"actions": actions,
	}
	if applied > 0 && !dryRun {
		warns := event.TryEmit(ws.Root, lock.NewProvider(), event.Draft{
			Kind:    event.KindRecoverApplied,
			Actor:   event.ActorWorkspace,
			Result:  "ok",
			Changes: []string{fmt.Sprintf("actions=%d", applied)},
		})
		out = event.WithWarnings(out, warns)
	}
	return out, nil
}

func decisionApplied(action map[string]any) bool {
	d, _ := action["decision"].(string)
	switch d {
	case "commit", "rollback_remove_dir", "rollback_noop":
		return true
	default:
		return false
	}
}

func handleTaskCreate(ws *root.Workspace, rec *tx.Record, dryRun bool, action map[string]any) {
	dest, _ := rec.Payload["dest"].(string)
	if dest == "" {
		action["decision"] = "rollback_noop"
		if !dryRun {
			_ = tx.Rollback(ws.Root, rec)
		}
		return
	}
	abs, rel, err := resolveInsideWorkspace(ws.Root, dest)
	if err != nil {
		action["decision"] = "stop_ambiguous"
		action["note"] = "dest escapes workspace; refusing automatic delete"
		action["dest"] = dest
		return
	}
	meta := filepath.Join(abs, schema.FileTask)
	if fsx.Exists(abs) && !fsx.Exists(meta) {
		action["decision"] = "rollback_remove_dir"
		action["dest"] = rel
		if !dryRun {
			_ = os.RemoveAll(abs)
			_ = tx.Rollback(ws.Root, rec)
		}
		return
	}
	if fsx.Exists(meta) {
		action["decision"] = "commit"
		action["dest"] = rel
		if !dryRun {
			_ = tx.Commit(ws.Root, rec)
		}
		return
	}
	action["decision"] = "rollback_noop"
	action["dest"] = rel
	if !dryRun {
		_ = tx.Rollback(ws.Root, rec)
	}
}

func handleAgentJoin(ws *root.Workspace, rec *tx.Record, dryRun bool, action map[string]any) {
	dest, _ := rec.Payload["dest"].(string)
	if dest == "" {
		action["decision"] = "rollback_noop"
		if !dryRun {
			_ = tx.Rollback(ws.Root, rec)
		}
		return
	}
	abs, rel, err := resolveInsideWorkspace(ws.Root, dest)
	if err != nil {
		action["decision"] = "stop_ambiguous"
		action["note"] = "agent dest escapes workspace; refusing automatic delete"
		action["dest"] = dest
		return
	}
	meta := filepath.Join(abs, schema.FileAgent)
	if fsx.Exists(abs) && !fsx.Exists(meta) {
		action["decision"] = "rollback_remove_dir"
		action["dest"] = rel
		if !dryRun {
			_ = os.RemoveAll(abs)
			_ = tx.Rollback(ws.Root, rec)
		}
		return
	}
	if fsx.Exists(meta) {
		action["decision"] = "commit"
		action["dest"] = rel
		if !dryRun {
			_ = tx.Commit(ws.Root, rec)
		}
		return
	}
	action["decision"] = "rollback_noop"
	action["dest"] = rel
	if !dryRun {
		_ = tx.Rollback(ws.Root, rec)
	}
}

func handlePromote(ws *root.Workspace, rec *tx.Record, dryRun bool, action map[string]any) {
	dest, _ := rec.Payload["dest"].(string)
	if dest == "" {
		action["decision"] = "rollback_noop"
		if !dryRun {
			_ = tx.Rollback(ws.Root, rec)
		}
		return
	}
	abs, rel, err := resolveInsideWorkspace(ws.Root, dest)
	if err != nil {
		action["decision"] = "stop_ambiguous"
		action["note"] = "promote dest escapes workspace; refusing automatic recovery"
		action["dest"] = dest
		return
	}
	if fsx.Exists(abs) {
		action["decision"] = "commit"
		action["dest"] = rel
		if !dryRun {
			_ = tx.Commit(ws.Root, rec)
		}
		return
	}
	action["decision"] = "rollback_noop"
	action["dest"] = rel
	if !dryRun {
		_ = tx.Rollback(ws.Root, rec)
	}
}

// resolveInsideWorkspace accepts absolute or workspace-relative dest and
// requires the resolved path to stay inside the workspace root.
func resolveInsideWorkspace(rootPath, dest string) (abs, rel string, err error) {
	candidate := dest
	if !filepath.IsAbs(dest) {
		candidate = filepath.Join(rootPath, filepath.FromSlash(dest))
	}
	rel, err = fsx.RelContained(rootPath, candidate)
	if err != nil {
		return "", "", err
	}
	// Reject the workspace root itself as a delete target.
	if rel == "." || rel == "" {
		return "", "", schema.Validation("path_escape", "refusing workspace root as recover target", nil)
	}
	// Extra hardening: normalized slash path must not escape via prefix tricks.
	if strings.HasPrefix(rel, "../") || rel == ".." {
		return "", "", schema.Validation("path_escape", "path escapes workspace", nil)
	}
	abs = filepath.Join(rootPath, filepath.FromSlash(rel))
	return abs, filepath.ToSlash(rel), nil
}
