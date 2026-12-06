package task

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/event"
	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/inbox"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/tx"
)

type Service struct {
	WS   *root.Workspace
	Lock lock.Provider
	// lastWarnings holds event_note_failed strings from the most recent mutating call.
	warnMu       sync.Mutex
	lastWarnings []string
}

// TakeWarnings returns and clears non-fatal warnings from the last mutation (event note failures).
func (s *Service) TakeWarnings() []string {
	s.warnMu.Lock()
	defer s.warnMu.Unlock()
	w := s.lastWarnings
	s.lastWarnings = nil
	return w
}

func (s *Service) clearWarnings() {
	s.warnMu.Lock()
	s.lastWarnings = nil
	s.warnMu.Unlock()
}

func (s *Service) note(d event.Draft) {
	w := event.TryEmit(s.WS.Root, s.Lock, d)
	if len(w) == 0 {
		return
	}
	s.warnMu.Lock()
	s.lastWarnings = append(s.lastWarnings, w...)
	s.warnMu.Unlock()
}

func (s *Service) Create(id, parent string, projects []string) (*Location, error) {
	if err := schema.ValidateID(id); err != nil {
		return nil, schema.Validation("invalid_id", err.Error(), nil)
	}
	for _, p := range projects {
		if err := fsx.ValidateRelProjectPath(p); err != nil {
			return nil, err
		}
		proj := filepath.Join(s.WS.Root, schema.DirProjects, filepath.FromSlash(p))
		if !fsx.Exists(proj) {
			return nil, schema.Validation("project_not_found", fmt.Sprintf("project %q not found", p), map[string]any{"project": p})
		}
	}

	locks := []string{lock.IDLock(s.WS.Root, id), lock.TaskLock(s.WS.Root, id)}
	var parentLoc *Location
	if parent != "" {
		var err error
		parentLoc, err = Find(s.WS.Root, parent)
		if err != nil {
			return nil, err
		}
		if parentLoc.Archived {
			return nil, schema.Conflict("parent_archived", "cannot create child under archived task", map[string]any{"parent": parent})
		}
		if parentLoc.Meta.Status != schema.TaskActive {
			return nil, schema.Conflict("parent_not_active", "parent task is not active", map[string]any{"parent": parent, "status": parentLoc.Meta.Status})
		}
		locks = append(locks, lock.TaskLock(s.WS.Root, parent))
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(locks...); err != nil {
		return nil, err
	}
	defer multi.Release()

	if existing, err := Find(s.WS.Root, id); err == nil {
		return nil, schema.Conflict("task_exists", fmt.Sprintf("task %q already exists", id), map[string]any{"path": existing.RelDir})
	} else if e := schema.AsError(err); e == nil || e.Code != "task_not_found" {
		if e != nil && e.Code != "task_not_found" {
			return nil, err
		}
	}

	var dest string
	if parentLoc != nil {
		children := filepath.Join(parentLoc.AbsDir, schema.DirChildren)
		if err := fsx.EnsureDir(children, 0o755); err != nil {
			return nil, err
		}
		dest = filepath.Join(children, id)
	} else {
		dest = filepath.Join(s.WS.Root, schema.DirWork, id)
	}

	rec, err := tx.Begin(s.WS.Root, "task_create", map[string]any{"id": id, "dest": dest})
	if err != nil {
		return nil, err
	}
	if err := fsx.MkdirNew(dest, 0o755); err != nil {
		_ = tx.Rollback(s.WS.Root, rec)
		return nil, err
	}
	_ = tx.SetStage(s.WS.Root, rec, "dir_created")
	meta := Meta{
		SchemaVersion: schema.SchemaVersion,
		ID:            id,
		Status:        schema.TaskActive,
		Parent:        parent,
		Projects:      append([]string{}, projects...),
		CreatedAt:     root.NowRFC3339(),
		UpdatedAt:     root.NowRFC3339(),
	}
	if err := WriteMeta(dest, meta); err != nil {
		_ = os.RemoveAll(dest)
		_ = tx.Rollback(s.WS.Root, rec)
		return nil, schema.WrapChanged(schema.AsError(err), true)
	}
	taskMD := filepath.Join(dest, schema.FileTaskMD)
	if !fsx.Exists(taskMD) {
		_ = fsx.WriteFileAtomic(taskMD, []byte("# Task\n\n## Objective\n\n## Scope\n\n## Constraints\n\n## Acceptance Criteria\n"), 0o644)
	}
	_ = tx.Commit(s.WS.Root, rec)
	s.clearWarnings()
	s.note(event.Draft{
		Kind:    event.KindTaskCreated,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: root.Rel(s.WS.Root, dest),
		Result:  "ok",
		Changes: []string{"status=active"},
		References: []string{
			filepath.ToSlash(filepath.Join(root.Rel(s.WS.Root, dest), schema.FileTask)),
		},
	})
	return &Location{ID: id, AbsDir: dest, RelDir: root.Rel(s.WS.Root, dest), Archived: false, Meta: meta}, nil
}

func (s *Service) requireWritable(loc *Location) error {
	if loc.Archived {
		return schema.Conflict("task_archived", "task is archived; restore before mutating", map[string]any{"id": loc.ID})
	}
	return nil
}

func (s *Service) Complete(id string) (*Location, error) {
	return s.finish(id, schema.TaskCompleted, "")
}

func (s *Service) Cancel(id, reason string) (*Location, error) {
	return s.finish(id, schema.TaskCancelled, reason)
}

func (s *Service) finish(id string, status schema.TaskStatus, reason string) (*Location, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(lock.TaskLock(s.WS.Root, id)); err != nil {
		return nil, err
	}
	defer multi.Release()

	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if loc.Meta.Status != schema.TaskActive {
		return nil, schema.Conflict("invalid_transition", fmt.Sprintf("cannot transition from %s to %s", loc.Meta.Status, status), nil)
	}
	children, err := ActiveChildren(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if len(children) > 0 {
		ids := make([]string, len(children))
		for i, c := range children {
			ids[i] = c.ID
		}
		return nil, schema.Conflict("active_children", "active child tasks must be completed or cancelled first", map[string]any{"children": ids})
	}
	joined, err := agent.Joined(loc.AbsDir)
	if err != nil {
		return nil, err
	}
	if len(joined) > 0 {
		ids := make([]string, len(joined))
		for i, a := range joined {
			ids[i] = a.ID
		}
		return nil, schema.Conflict("agents_joined", "joined agents must leave before completing/cancelling", map[string]any{"agents": ids})
	}
	// Orphan guard: refuse if any agent.toml still has active/stale uses (e.g. hand-edited left agents).
	if holders, err := agentsWithBlockingUses(loc.AbsDir); err != nil {
		return nil, err
	} else if len(holders) > 0 {
		return nil, schema.Conflict("uses_active", "agents still hold resource uses; release before complete/cancel", map[string]any{"agents": holders})
	}
	loc.Meta.Status = status
	now := root.NowRFC3339()
	if status == schema.TaskCompleted {
		loc.Meta.CompletedAt = now
	} else {
		loc.Meta.CancelledAt = now
		loc.Meta.CancelReason = reason
	}
	if err := WriteMeta(loc.AbsDir, loc.Meta); err != nil {
		return nil, err
	}
	s.clearWarnings()
	kind := event.KindTaskCompleted
	if status == schema.TaskCancelled {
		kind = event.KindTaskCancelled
	}
	s.note(event.Draft{
		Kind:    kind,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: loc.RelDir,
		Result:  "ok",
		Reason:  reason,
		Changes: []string{"status=" + string(status)},
	})
	return loc, nil
}

func (s *Service) Reopen(id string) (*Location, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if loc.Archived {
		return nil, schema.Conflict("task_archived", "restore archived task before reopen", map[string]any{"id": id})
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(lock.TaskLock(s.WS.Root, id)); err != nil {
		return nil, err
	}
	defer multi.Release()
	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if loc.Meta.Status == schema.TaskActive {
		s.clearWarnings()
		return loc, nil // idempotent: no note
	}
	if loc.Meta.Status != schema.TaskCompleted && loc.Meta.Status != schema.TaskCancelled {
		return nil, schema.Conflict("invalid_transition", "only completed or cancelled tasks can be reopened", nil)
	}
	loc.Meta.Status = schema.TaskActive
	loc.Meta.CompletedAt = ""
	loc.Meta.CancelledAt = ""
	loc.Meta.CancelReason = ""
	if err := WriteMeta(loc.AbsDir, loc.Meta); err != nil {
		return nil, err
	}
	s.clearWarnings()
	s.note(event.Draft{
		Kind:    event.KindTaskReopened,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: loc.RelDir,
		Result:  "ok",
		Changes: []string{"status=active"},
	})
	return loc, nil
}

func (s *Service) Archive(id string) (*Location, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if loc.Archived {
		s.clearWarnings()
		return loc, nil // idempotent: no note
	}
	if err := archivePrecheck(s.WS.Root, loc); err != nil {
		return nil, err
	}

	locks := []string{lock.TaskLock(s.WS.Root, id)}
	if loc.Meta.Parent != "" {
		locks = append(locks, lock.TaskLock(s.WS.Root, loc.Meta.Parent))
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(locks...); err != nil {
		return nil, err
	}
	defer multi.Release()

	// Re-read under lock: location/status/nesting may have changed (M2).
	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if loc.Archived {
		s.clearWarnings()
		return loc, nil // idempotent: no note
	}
	if err := archivePrecheck(s.WS.Root, loc); err != nil {
		return nil, err
	}

	dest := filepath.Join(s.WS.Root, schema.DirArchive, id)
	if err := fsx.RenameNoReplace(loc.AbsDir, dest); err != nil {
		return nil, err
	}
	loc.AbsDir = dest
	loc.RelDir = root.Rel(s.WS.Root, dest)
	loc.Archived = true
	s.clearWarnings()
	s.note(event.Draft{
		Kind:    event.KindTaskArchived,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: loc.RelDir,
		Result:  "ok",
		Changes: []string{"location=archive"},
	})
	return loc, nil
}

func archivePrecheck(wsRoot string, loc *Location) error {
	if loc.Meta.Status != schema.TaskCompleted && loc.Meta.Status != schema.TaskCancelled {
		return schema.Conflict("not_finished", "only completed or cancelled tasks can be archived", map[string]any{"status": loc.Meta.Status})
	}
	if holders, err := agentsWithBlockingUses(loc.AbsDir); err != nil {
		return err
	} else if len(holders) > 0 {
		return schema.Conflict("uses_active", "agents still hold resource uses; release before archive", map[string]any{"agents": holders})
	}
	desc, err := AllDescendants(wsRoot, loc.ID)
	if err != nil {
		return err
	}
	var active []string
	var nested []string
	for _, d := range desc {
		if d.Archived {
			continue
		}
		if d.Meta.Status == schema.TaskActive {
			active = append(active, d.ID)
		}
		// Keep archive/<id>/ flat: refuse while any descendant still lives under the parent tree.
		nested = append(nested, d.ID)
	}
	if len(active) > 0 {
		return schema.Conflict("active_descendants", "archive descendants first or finish them", map[string]any{"active": active})
	}
	if len(nested) > 0 {
		return schema.Conflict("nested_descendants", "archive or move nested descendants before archiving parent (keeps archive/<id>/ flat)", map[string]any{"descendants": nested})
	}
	return nil
}

func (s *Service) Restore(id string) (*Location, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if !loc.Archived {
		s.clearWarnings()
		return loc, nil // idempotent: no note
	}
	locks := []string{lock.TaskLock(s.WS.Root, id)}
	if loc.Meta.Parent != "" {
		locks = append(locks, lock.TaskLock(s.WS.Root, loc.Meta.Parent))
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(locks...); err != nil {
		return nil, err
	}
	defer multi.Release()

	// Re-read under lock: archive location / parent may have changed (M2).
	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if !loc.Archived {
		s.clearWarnings()
		return loc, nil // idempotent: no note
	}
	var dest string
	if loc.Meta.Parent != "" {
		parent, err := Find(s.WS.Root, loc.Meta.Parent)
		if err != nil {
			return nil, schema.Conflict("parent_missing", "parent task must be restored before child", map[string]any{"parent": loc.Meta.Parent})
		}
		if parent.Archived {
			return nil, schema.Conflict("parent_archived", "parent task must be restored before child", map[string]any{"parent": loc.Meta.Parent})
		}
		dest = filepath.Join(parent.AbsDir, schema.DirChildren, id)
		if err := fsx.EnsureDir(filepath.Dir(dest), 0o755); err != nil {
			return nil, err
		}
	} else {
		dest = filepath.Join(s.WS.Root, schema.DirWork, id)
	}
	if err := fsx.RenameNoReplace(loc.AbsDir, dest); err != nil {
		return nil, err
	}
	loc.AbsDir = dest
	loc.RelDir = root.Rel(s.WS.Root, dest)
	loc.Archived = false
	s.clearWarnings()
	s.note(event.Draft{
		Kind:    event.KindTaskRestored,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: loc.RelDir,
		Result:  "ok",
		Changes: []string{"location=work"},
	})
	return loc, nil
}

func (s *Service) Link(id, project string) (*Location, error) {
	if err := fsx.ValidateRelProjectPath(project); err != nil {
		return nil, err
	}
	proj := filepath.Join(s.WS.Root, schema.DirProjects, filepath.FromSlash(project))
	if !fsx.Exists(proj) {
		return nil, schema.Validation("project_not_found", fmt.Sprintf("project %q not found", project), nil)
	}
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(lock.TaskLock(s.WS.Root, id)); err != nil {
		return nil, err
	}
	defer multi.Release()
	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	for _, p := range loc.Meta.Projects {
		if p == project {
			s.clearWarnings()
			return loc, nil // idempotent: no note
		}
	}
	loc.Meta.Projects = append(loc.Meta.Projects, project)
	if err := WriteMeta(loc.AbsDir, loc.Meta); err != nil {
		return nil, err
	}
	s.clearWarnings()
	s.note(event.Draft{
		Kind:    event.KindProjectLinked,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: project,
		Result:  "ok",
		Changes: []string{"project=" + project},
	})
	return loc, nil
}

func (s *Service) Unlink(id, project string) (*Location, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(lock.TaskLock(s.WS.Root, id)); err != nil {
		return nil, err
	}
	defer multi.Release()
	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	had := false
	filtered := loc.Meta.Projects[:0]
	for _, p := range loc.Meta.Projects {
		if p != project {
			filtered = append(filtered, p)
		} else {
			had = true
		}
	}
	loc.Meta.Projects = filtered
	if !had {
		s.clearWarnings()
		return loc, nil // idempotent: no note
	}
	if err := WriteMeta(loc.AbsDir, loc.Meta); err != nil {
		return nil, err
	}
	s.clearWarnings()
	s.note(event.Draft{
		Kind:    event.KindProjectUnlinked,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: project,
		Result:  "ok",
		Changes: []string{"project=" + project},
	})
	return loc, nil
}

func (s *Service) Import(id, item string, move bool) (map[string]any, error) {
	if err := inbox.ValidateItemName(item); err != nil {
		return nil, err
	}
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	if loc.Meta.Status != schema.TaskActive {
		return nil, schema.Conflict("task_not_active", "can only import into active tasks", nil)
	}
	src := filepath.Join(s.WS.Root, schema.DirInbox, item)
	if !fsx.Exists(src) {
		return nil, schema.Operational("inbox_item_missing", fmt.Sprintf("inbox item %q not found", item), nil)
	}
	if err := fsx.RejectSymlink(src); err != nil {
		return nil, err
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(lock.TaskLock(s.WS.Root, id), lock.PathLock(s.WS.Root, filepath.Join(schema.DirInbox, item))); err != nil {
		return nil, err
	}
	defer multi.Release()

	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	if loc.Meta.Status != schema.TaskActive {
		return nil, schema.Conflict("task_not_active", "can only import into active tasks", nil)
	}
	if !fsx.Exists(src) {
		return nil, schema.Operational("inbox_item_missing", fmt.Sprintf("inbox item %q not found", item), nil)
	}
	if err := fsx.RejectSymlink(src); err != nil {
		return nil, err
	}

	inputDir := filepath.Join(loc.AbsDir, schema.DirInput)
	if err := fsx.EnsureDir(inputDir, 0o755); err != nil {
		return nil, err
	}
	dest := filepath.Join(inputDir, item)
	if err := fsx.CopyTree(src, dest); err != nil {
		return nil, err
	}
	if move {
		if err := os.RemoveAll(src); err != nil {
			return map[string]any{"dest": root.Rel(s.WS.Root, dest), "moved": false}, schema.WrapChanged(schema.Operational("inbox_remove_failed", err.Error(), nil), true)
		}
	}
	s.clearWarnings()
	s.note(event.Draft{
		Kind:    event.KindTaskImported,
		Actor:   event.ActorWorkspace,
		Task:    id,
		Subject: root.Rel(s.WS.Root, dest),
		Result:  "ok",
		Changes: []string{"item=" + item, fmt.Sprintf("moved=%v", move)},
	})
	return map[string]any{
		"task":  id,
		"dest":  root.Rel(s.WS.Root, dest),
		"moved": move,
	}, nil
}

func (s *Service) Join(id, agentID, role string) (map[string]any, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	if loc.Meta.Status != schema.TaskActive {
		return nil, schema.Conflict("task_not_active", "cannot join a non-active task", nil)
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(lock.TaskLock(s.WS.Root, id), lock.AgentLock(s.WS.Root, id, agentID)); err != nil {
		return nil, err
	}
	defer multi.Release()

	loc, err = Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	if loc.Meta.Status != schema.TaskActive {
		return nil, schema.Conflict("task_not_active", "cannot join a non-active task", nil)
	}

	agentDir := agent.Dir(loc.AbsDir, agentID)
	rec, err := tx.Begin(s.WS.Root, "agent_join", map[string]any{
		"task":  id,
		"agent": agentID,
		"dest":  agentDir,
	})
	if err != nil {
		return nil, err
	}
	if err := fsx.EnsureDir(filepath.Join(loc.AbsDir, schema.DirAgents), 0o755); err != nil {
		_ = tx.Rollback(s.WS.Root, rec)
		return nil, err
	}
	_ = tx.SetStage(s.WS.Root, rec, "agents_dir")
	// Detect idempotent re-join (already joined, same role) before CreateNew mutates.
	preExisting, preErr := agent.Read(loc.AbsDir, agentID)
	alreadyJoinedSame := preErr == nil && preExisting.Status == schema.AgentJoined && preExisting.Role == role

	m, err := agent.CreateNew(loc.AbsDir, agentID, role)
	if err != nil {
		// Drop incomplete agent dir so Rollback does not leave an untracked orphan.
		if fsx.Exists(agentDir) && !fsx.Exists(filepath.Join(agentDir, schema.FileAgent)) {
			_ = os.RemoveAll(agentDir)
		}
		_ = tx.Rollback(s.WS.Root, rec)
		return nil, err
	}
	_ = tx.Commit(s.WS.Root, rec)
	s.clearWarnings()
	if !alreadyJoinedSame {
		s.note(event.Draft{
			Kind:    event.KindAgentJoined,
			Actor:   m.ID,
			Role:    m.Role,
			Task:    id,
			Subject: root.Rel(s.WS.Root, agent.Dir(loc.AbsDir, m.ID)),
			Result:  "ok",
			Changes: []string{"status=joined"},
			References: []string{
				filepath.ToSlash(filepath.Join(root.Rel(s.WS.Root, agent.Dir(loc.AbsDir, m.ID)), schema.FileAgent)),
			},
		})
	}
	return map[string]any{
		"task":   id,
		"agent":  m.ID,
		"role":   m.Role,
		"status": m.Status,
		"path":   root.Rel(s.WS.Root, agent.Dir(loc.AbsDir, m.ID)),
	}, nil
}

func (s *Service) Leave(id, agentID string, releaseUses bool) (map[string]any, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	multi := lock.NewMulti(s.Lock)
	locks := []string{lock.TaskLock(s.WS.Root, id), lock.AgentLock(s.WS.Root, id, agentID)}
	if releaseUses {
		locks = append(locks, lock.ResourcePath(s.WS.Root, "resource", "declarations"))
	}
	if err := multi.AcquireAll(locks...); err != nil {
		return nil, err
	}
	defer multi.Release()

	ag, err := agent.Read(loc.AbsDir, agentID)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, schema.Operational("agent_not_found", fmt.Sprintf("agent %q not found", agentID), nil)
		}
		return nil, err
	}
	now := time.Now().UTC()
	var released []string
	s.clearWarnings()
	if agentHasBlockingUses(ag.Uses, now) {
		if !releaseUses {
			return nil, schema.Conflict("uses_active", "agent still holds resource uses; pass --release-uses or resource release", map[string]any{
				"agent": agentID,
				"uses":  len(ag.Uses),
			})
		}
		for _, u := range ag.Uses {
			released = append(released, u.Path)
			s.note(event.Draft{
				Kind:    event.KindResourceReleased,
				Actor:   agentID,
				Role:    ag.Role,
				Task:    id,
				Subject: u.Path,
				Result:  "ok",
				Reason:  "leave --release-uses",
				Changes: []string{"mode=" + u.Mode},
				References: []string{
					filepath.ToSlash(filepath.Join(root.Rel(s.WS.Root, agent.Dir(loc.AbsDir, agentID)), schema.FileAgent)),
				},
			})
		}
		ag.Uses = nil
		if err := agent.Write(loc.AbsDir, ag); err != nil {
			return nil, err
		}
	}
	wasJoined := ag.Status == schema.AgentJoined
	m, err := agent.Leave(loc.AbsDir, agentID)
	if err != nil {
		return nil, err
	}
	if wasJoined {
		s.note(event.Draft{
			Kind:    event.KindAgentLeft,
			Actor:   m.ID,
			Role:    m.Role,
			Task:    id,
			Subject: root.Rel(s.WS.Root, agent.Dir(loc.AbsDir, m.ID)),
			Result:  "ok",
			Changes: []string{"status=left"},
		})
	}
	out := map[string]any{"task": id, "agent": m.ID, "status": m.Status}
	if released != nil {
		out["released_uses"] = released
	}
	return out, nil
}

func agentHasBlockingUses(uses []agent.Use, now time.Time) bool {
	_ = now
	for _, u := range uses {
		if u.State == "released" {
			continue
		}
		// Retained active or stale claims (including wall-clock expiry) block leave/complete/archive.
		return true
	}
	return false
}

func agentsWithBlockingUses(taskDir string) ([]string, error) {
	agents, err := agent.List(taskDir)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var holders []string
	for _, a := range agents {
		if agentHasBlockingUses(a.Uses, now) {
			holders = append(holders, a.ID)
		}
	}
	return holders, nil
}

func (s *Service) RoleSet(id, agentID, role string) (map[string]any, error) {
	loc, err := Find(s.WS.Root, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireWritable(loc); err != nil {
		return nil, err
	}
	multi := lock.NewMulti(s.Lock)
	if err := multi.AcquireAll(lock.TaskLock(s.WS.Root, id), lock.AgentLock(s.WS.Root, id, agentID)); err != nil {
		return nil, err
	}
	defer multi.Release()
	prev, err := agent.Read(loc.AbsDir, agentID)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, schema.Operational("agent_not_found", fmt.Sprintf("agent %q not found", agentID), nil)
		}
		return nil, err
	}
	m, err := agent.SetRole(loc.AbsDir, agentID, role)
	if err != nil {
		return nil, err
	}
	s.clearWarnings()
	if prev.Role != m.Role {
		s.note(event.Draft{
			Kind:    event.KindAgentRoleSet,
			Actor:   m.ID,
			Role:    m.Role,
			Task:    id,
			Subject: m.ID,
			Result:  "ok",
			Changes: []string{"role=" + m.Role, "previous_role=" + prev.Role},
		})
	}
	return map[string]any{"task": id, "agent": m.ID, "role": m.Role}, nil
}
