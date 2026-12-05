package recover

import (
	"os"
	"path/filepath"

	"agents-workspace/internal/fsx"
	"agents-workspace/internal/root"
	"agents-workspace/internal/tx"
)

func Run(ws *root.Workspace, dryRun bool) (map[string]any, error) {
	pending, err := tx.ListPending(ws.Root)
	if err != nil {
		return nil, err
	}
	actions := []map[string]any{}
	for _, rec := range pending {
		action := map[string]any{
			"id":    rec.ID,
			"op":    rec.Op,
			"stage": rec.Stage,
		}
		switch rec.Op {
		case "task_create":
			dest, _ := rec.Payload["dest"].(string)
			meta := filepath.Join(dest, "task.toml")
			if dest != "" && fsx.Exists(dest) && !fsx.Exists(meta) {
				action["decision"] = "rollback_remove_dir"
				if !dryRun {
					_ = os.RemoveAll(dest)
					_ = tx.Rollback(ws.Root, rec)
				}
			} else if dest != "" && fsx.Exists(meta) {
				action["decision"] = "commit"
				if !dryRun {
					_ = tx.Commit(ws.Root, rec)
				}
			} else {
				action["decision"] = "rollback_noop"
				if !dryRun {
					_ = tx.Rollback(ws.Root, rec)
				}
			}
		case "promote":
			dest, _ := rec.Payload["dest"].(string)
			abs := filepath.Join(ws.Root, filepath.FromSlash(dest))
			if dest != "" && fsx.Exists(abs) {
				action["decision"] = "commit"
				if !dryRun {
					_ = tx.Commit(ws.Root, rec)
				}
			} else {
				action["decision"] = "rollback_noop"
				if !dryRun {
					_ = tx.Rollback(ws.Root, rec)
				}
			}
		default:
			action["decision"] = "stop_ambiguous"
			action["note"] = "no safe automatic recovery rule"
		}
		actions = append(actions, action)
	}
	return map[string]any{
		"pending": len(pending),
		"dry_run": dryRun,
		"actions": actions,
	}, nil
}
