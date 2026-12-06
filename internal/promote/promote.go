package promote

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/event"
	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/resource"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
	"github.com/tracer-mohist/agent-cairn/internal/tx"
)

func Run(ws *root.Workspace, lp lock.Provider, taskID, agentID, artifact, dest string, dryRun bool) (map[string]any, error) {
	if taskID == "" || agentID == "" {
		return nil, schema.Usage("missing_identity", "--task and --agent are required for promote", nil)
	}
	if artifact == "" || dest == "" {
		return nil, schema.Usage("missing_args", "artifact source and --to destination are required", nil)
	}
	loc, err := task.Find(ws.Root, taskID)
	if err != nil {
		return nil, err
	}
	if loc.Archived || loc.Meta.Status != schema.TaskActive {
		return nil, schema.Conflict("task_not_active", "promote requires an active, non-archived task", nil)
	}
	ag, err := agent.Read(loc.AbsDir, agentID)
	if err != nil {
		return nil, schema.Operational("agent_not_found", fmt.Sprintf("agent %q not found in task", agentID), nil)
	}
	if ag.Status != schema.AgentJoined {
		return nil, schema.Conflict("agent_not_joined", "agent must be joined to promote", nil)
	}

	artifactsRoot := filepath.Join(agent.Dir(loc.AbsDir, agentID), schema.DirArtifacts)
	srcAbs, srcRel, err := resolveArtifact(ws.Root, artifactsRoot, artifact)
	if err != nil {
		return nil, err
	}
	destAbs, destRel, err := resolveDest(ws, loc, dest)
	if err != nil {
		return nil, err
	}

	data := map[string]any{
		"source":  srcRel,
		"dest":    destRel,
		"dry_run": dryRun,
	}
	if err := resource.CheckPromoteDest(ws.Root, destRel, taskID, agentID, time.Now().UTC()); err != nil {
		return data, err
	}
	if dryRun {
		if fsx.Exists(destAbs) {
			return data, schema.Conflict("destination_exists", "destination already exists", map[string]any{"path": destRel})
		}
		data["ok"] = true
		return data, nil
	}

	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(
		lock.TaskLock(ws.Root, taskID),
		lock.AgentLock(ws.Root, taskID, agentID),
		lock.PathLock(ws.Root, destRel),
		resource.DeclarationsLock(ws.Root),
	); err != nil {
		return nil, err
	}
	defer multi.Release()

	// Re-validate under lock
	if err := resource.CheckPromoteDest(ws.Root, destRel, taskID, agentID, time.Now().UTC()); err != nil {
		return data, err
	}
	if !fsx.Exists(srcAbs) {
		return nil, schema.Operational("source_missing", "artifact disappeared before promote", nil)
	}
	if fsx.Exists(destAbs) {
		return nil, schema.Conflict("destination_exists", "destination already exists", map[string]any{"path": destRel})
	}
	// Create destination parents only on the real publish path (never during dry-run).
	if err := fsx.EnsureDir(filepath.Dir(destAbs), 0o755); err != nil {
		return nil, err
	}

	rec, err := tx.Begin(ws.Root, "promote", map[string]any{"source": srcRel, "dest": destRel})
	if err != nil {
		return nil, err
	}
	if err := fsx.CopyTree(srcAbs, destAbs); err != nil {
		_ = tx.Rollback(ws.Root, rec)
		return data, schema.WrapChanged(schema.AsError(err), false)
	}
	_ = tx.Commit(ws.Root, rec)
	data["ok"] = true
	data["source_retained"] = true
	warns := event.TryEmit(ws.Root, lp, event.Draft{
		Kind:       event.KindPromotePublished,
		Actor:      agentID,
		Role:       ag.Role,
		Task:       taskID,
		Subject:    destRel,
		Result:     "ok",
		Changes:    []string{"source=" + srcRel},
		References: []string{srcRel, destRel},
	})
	return event.WithWarnings(data, warns), nil
}

func resolveArtifact(wsRoot, artifactsRoot, artifact string) (abs, rel string, err error) {
	var cand string
	if filepath.IsAbs(artifact) {
		cand = artifact
	} else if strings.HasPrefix(filepath.ToSlash(artifact), "work/") || strings.Contains(artifact, string(filepath.Separator)+"artifacts"+string(filepath.Separator)) {
		cand = filepath.Join(wsRoot, artifact)
	} else {
		cand = filepath.Join(artifactsRoot, artifact)
	}
	if _, err := fsx.RelContained(artifactsRoot, cand); err != nil {
		return "", "", schema.Validation("promote_source_invalid", "promote source must be inside the current agent's artifacts/", map[string]any{
			"artifacts": root.Rel(wsRoot, artifactsRoot),
			"source":    artifact,
		})
	}
	if !fsx.Exists(cand) {
		return "", "", schema.Operational("source_missing", fmt.Sprintf("artifact not found: %s", artifact), nil)
	}
	if err := fsx.RejectSymlink(cand); err != nil {
		return "", "", err
	}
	return cand, root.Rel(wsRoot, cand), nil
}

func resolveDest(ws *root.Workspace, loc *task.Location, dest string) (abs, rel string, err error) {
	abs, rel, err = fsx.ResolveUnder(ws.Root, dest)
	if err != nil {
		return "", "", err
	}
	slash := filepath.ToSlash(rel)
	allowed := false
	outputPrefix := filepath.ToSlash(filepath.Join(loc.RelDir, schema.DirOutput))
	if slash == outputPrefix || strings.HasPrefix(slash, outputPrefix+"/") {
		allowed = true
	}
	if strings.HasPrefix(slash, schema.DirShared+"/") || slash == schema.DirShared {
		allowed = true
	}
	if strings.HasPrefix(slash, schema.DirProjects+"/") {
		allowed = true
	}
	if !allowed {
		return "", "", schema.Validation("promote_dest_forbidden", "destination must be under task output/, shared/, or projects/", map[string]any{"dest": rel})
	}
	if strings.HasPrefix(slash, schema.DirLayout+"/") || strings.HasPrefix(slash, schema.DirArchive+"/") {
		return "", "", schema.Validation("promote_dest_forbidden", "destination forbidden", map[string]any{"dest": rel})
	}
	return abs, rel, nil
}
