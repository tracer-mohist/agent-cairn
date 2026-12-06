// Package resource implements cooperative path-use declarations on agent.toml.
package resource

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/event"
	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

const (
	ModeRead      = "read"
	ModeExclusive = "exclusive"

	StateActive   = "active"
	StateStale    = "stale"
	StateReleased = "released"

	DefaultTTL = 4 * time.Hour
	MaxTTL     = 72 * time.Hour
	PurposeMax = 200
)

// Claim is one [[uses]] row as persisted on agent.toml.
type Claim struct {
	TaskID    string
	AgentID   string
	AgentPath string // workspace-relative agent.toml dir
	Use       agent.Use
}

// UseOpts controls claim / renew expiry.
type UseOpts struct {
	Mode    string
	Purpose string
	TTL     time.Duration // if >0, expires_at = now+TTL
	Until   time.Time     // if set, overrides TTL
}

func DeclarationsLock(wsRoot string) string {
	return lock.ResourcePath(wsRoot, "resource", "declarations")
}

// NormalizePath resolves and validates a claimable workspace-relative path.
func NormalizePath(wsRoot, path string) (string, error) {
	if path == "" {
		return "", schema.Validation("resource_path_invalid", "path is required", nil)
	}
	_, rel, err := fsx.ResolveUnder(wsRoot, path)
	if err != nil {
		if e := schema.AsError(err); e != nil && e.Code == "path_escape" {
			return "", schema.Validation("resource_path_invalid", "path escapes workspace", map[string]any{"path": path})
		}
		return "", schema.Validation("resource_path_invalid", err.Error(), map[string]any{"path": path})
	}
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	if rel == "" || rel == "." {
		return "", schema.Validation("resource_path_invalid", "workspace root is not claimable", map[string]any{"path": path})
	}
	if err := validateClaimable(rel); err != nil {
		return "", err
	}
	return rel, nil
}

func validateClaimable(rel string) error {
	parts := strings.Split(rel, "/")
	if len(parts) == 0 {
		return schema.Validation("resource_path_invalid", "empty path", nil)
	}
	switch parts[0] {
	case schema.DirShared, schema.DirProjects:
		if len(parts) < 2 {
			return schema.Validation("resource_path_invalid", fmt.Sprintf("%s/ alone is not claimable; claim a path under it", parts[0]), map[string]any{"path": rel})
		}
		return nil
	case schema.DirWork:
		return validateWorkClaim(parts, rel)
	case schema.DirLayout, schema.DirInbox, schema.DirArchive:
		return schema.Validation("resource_path_invalid", fmt.Sprintf("%s/ is not claimable", parts[0]), map[string]any{"path": rel})
	default:
		return schema.Validation("resource_path_invalid", "path is not in a claimable area", map[string]any{"path": rel})
	}
}

// work/<task>/input|output/... or work/.../children/<id>/input|output/...
func validateWorkClaim(parts []string, rel string) error {
	// Need at least work/<id>/input|output
	if len(parts) < 3 {
		return schema.Validation("resource_path_invalid", "task resource path must be under input/ or output/", map[string]any{"path": rel})
	}
	i := 1
	for i < len(parts) {
		if i+1 >= len(parts) {
			return schema.Validation("resource_path_invalid", "task resource path must be under input/ or output/", map[string]any{"path": rel})
		}
		// skip task id
		i++
		switch parts[i] {
		case schema.DirInput, schema.DirOutput:
			if i+1 >= len(parts) {
				// claiming the input/ or output/ directory as a whole is OK
				return nil
			}
			return nil
		case schema.DirChildren:
			i++ // next must be child id
			if i >= len(parts) {
				return schema.Validation("resource_path_invalid", "incomplete children path", map[string]any{"path": rel})
			}
			continue
		case schema.DirAgents:
			return schema.Validation("resource_path_invalid", "agent scratch/artifacts are not claimable", map[string]any{"path": rel})
		default:
			return schema.Validation("resource_path_invalid", "task resource path must be under input/ or output/", map[string]any{"path": rel})
		}
	}
	return schema.Validation("resource_path_invalid", "task resource path must be under input/ or output/", map[string]any{"path": rel})
}

// Overlaps reports directory-component containment (not raw string prefix).
func Overlaps(a, b string) bool {
	a = strings.Trim(filepath.ToSlash(a), "/")
	b = strings.Trim(filepath.ToSlash(b), "/")
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	ap := strings.Split(a, "/")
	bp := strings.Split(b, "/")
	return componentsPrefix(ap, bp) || componentsPrefix(bp, ap)
}

func componentsPrefix(prefix, full []string) bool {
	if len(prefix) > len(full) {
		return false
	}
	for i := range prefix {
		if prefix[i] != full[i] {
			return false
		}
	}
	return true
}

func ModesConflict(existingMode, newMode string) bool {
	// read+read OK; anything involving exclusive conflicts; exclusive vs read conflicts both ways
	if existingMode == ModeRead && newMode == ModeRead {
		return false
	}
	return true
}

func EffectiveState(u agent.Use, now time.Time) string {
	if u.State == StateReleased {
		return StateReleased
	}
	exp, err := time.Parse(time.RFC3339, u.ExpiresAt)
	if err != nil {
		return StateStale
	}
	if !now.Before(exp) {
		return StateStale
	}
	if u.State == StateStale {
		return StateStale
	}
	return StateActive
}

func ParseExpiry(opts UseOpts, now time.Time) (time.Time, error) {
	if !opts.Until.IsZero() {
		if !opts.Until.After(now) {
			return time.Time{}, schema.Validation("resource_path_invalid", "--until must be in the future", nil)
		}
		if opts.Until.Sub(now) > MaxTTL {
			return time.Time{}, schema.Validation("resource_path_invalid", fmt.Sprintf("lease exceeds max %s", MaxTTL), nil)
		}
		return opts.Until.UTC(), nil
	}
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if ttl > MaxTTL {
		return time.Time{}, schema.Validation("resource_path_invalid", fmt.Sprintf("lease exceeds max %s", MaxTTL), nil)
	}
	return now.Add(ttl).UTC(), nil
}

func validateMode(mode string) error {
	if mode != ModeRead && mode != ModeExclusive {
		return schema.Usage("invalid_mode", `mode must be "read" or "exclusive"`, map[string]any{"mode": mode})
	}
	return nil
}

func truncatePurpose(p string) string {
	p = strings.TrimSpace(p)
	if len(p) > PurposeMax {
		return p[:PurposeMax]
	}
	return p
}

// ScanClaims walks all tasks' agents and returns claims (with computed effective state).
func ScanClaims(wsRoot string, now time.Time) ([]Claim, error) {
	locs, err := task.Scan(wsRoot)
	if err != nil {
		return nil, err
	}
	var out []Claim
	for _, loc := range locs {
		agents, err := agent.List(loc.AbsDir)
		if err != nil {
			continue
		}
		for _, a := range agents {
			for _, u := range a.Uses {
				cu := u
				cu.State = EffectiveState(u, now)
				out = append(out, Claim{
					TaskID:    loc.ID,
					AgentID:   a.ID,
					AgentPath: root.Rel(wsRoot, agent.Dir(loc.AbsDir, a.ID)),
					Use:       cu,
				})
			}
		}
	}
	return out, nil
}

func findActiveConflicts(claims []Claim, path, mode, selfTask, selfAgent string) *schema.Error {
	for _, c := range claims {
		if c.Use.State != StateActive {
			continue
		}
		if c.TaskID == selfTask && c.AgentID == selfAgent && c.Use.Path == path {
			continue // own same-path claim handled by replace rules
		}
		if !Overlaps(c.Use.Path, path) {
			continue
		}
		if !ModesConflict(c.Use.Mode, mode) {
			continue
		}
		// skip own other-path? no — own overlapping different path with exclusive still conflicts matrix;
		// same agent multiple non-overlapping OK; overlapping own claims: treat as replace only for exact path.
		if c.TaskID == selfTask && c.AgentID == selfAgent {
			if ModesConflict(c.Use.Mode, mode) && Overlaps(c.Use.Path, path) && c.Use.Path != path {
				return schema.Conflict("resource_conflict", "overlaps own active claim", map[string]any{
					"task": c.TaskID, "agent": c.AgentID, "path": c.Use.Path, "mode": c.Use.Mode, "expires_at": c.Use.ExpiresAt,
				})
			}
			continue
		}
		return schema.Conflict("resource_conflict", "overlapping active resource claim", map[string]any{
			"task":       c.TaskID,
			"agent":      c.AgentID,
			"path":       c.Use.Path,
			"mode":       c.Use.Mode,
			"expires_at": c.Use.ExpiresAt,
		})
	}
	return nil
}

func requireActor(ws *root.Workspace, taskID, agentID string) (*task.Location, agent.Meta, error) {
	if taskID == "" || agentID == "" {
		return nil, agent.Meta{}, schema.Usage("missing_identity", "--task and --agent are required", nil)
	}
	loc, err := task.Find(ws.Root, taskID)
	if err != nil {
		return nil, agent.Meta{}, err
	}
	if loc.Archived || loc.Meta.Status != schema.TaskActive {
		return nil, agent.Meta{}, schema.Conflict("task_not_active", "resource commands require an active, non-archived task", map[string]any{
			"task": taskID, "status": loc.Meta.Status, "archived": loc.Archived,
		})
	}
	ag, err := agent.Read(loc.AbsDir, agentID)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, agent.Meta{}, schema.Operational("agent_not_found", fmt.Sprintf("agent %q not found", agentID), nil)
		}
		return nil, agent.Meta{}, err
	}
	if ag.Status != schema.AgentJoined {
		return nil, agent.Meta{}, schema.Conflict("agent_not_joined", "agent must be joined", map[string]any{"agent": agentID})
	}
	return loc, ag, nil
}

// Use claims or replaces the actor's claim on path.
func Use(ws *root.Workspace, lp lock.Provider, taskID, agentID, path string, opts UseOpts) (map[string]any, error) {
	if err := validateMode(opts.Mode); err != nil {
		return nil, err
	}
	rel, err := NormalizePath(ws.Root, path)
	if err != nil {
		return nil, err
	}
	opts.Purpose = truncatePurpose(opts.Purpose)

	loc, _, err := requireActor(ws, taskID, agentID)
	if err != nil {
		return nil, err
	}

	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(
		DeclarationsLock(ws.Root),
		lock.AgentLock(ws.Root, taskID, agentID),
	); err != nil {
		return nil, err
	}
	defer multi.Release()

	now := time.Now().UTC()
	expires, err := ParseExpiry(opts, now)
	if err != nil {
		return nil, err
	}

	claims, err := ScanClaims(ws.Root, now)
	if err != nil {
		return nil, err
	}
	if cerr := findActiveConflicts(claims, rel, opts.Mode, taskID, agentID); cerr != nil {
		return nil, cerr
	}

	ag, err := agent.Read(loc.AbsDir, agentID)
	if err != nil {
		return nil, err
	}
	ag.Uses = lazyRewriteStates(ag.Uses, now)

	replaced := false
	newUse := agent.Use{
		Path:      rel,
		Mode:      opts.Mode,
		Purpose:   opts.Purpose,
		ClaimedAt: now.Format(time.RFC3339),
		ExpiresAt: expires.Format(time.RFC3339),
		State:     StateActive,
	}
	found := false
	for i, u := range ag.Uses {
		if u.Path == rel {
			found = true
			replaced = true
			// same path: replace atomically (mode switch allowed if no foreign conflict — already checked)
			newUse.ClaimedAt = u.ClaimedAt
			if newUse.ClaimedAt == "" {
				newUse.ClaimedAt = now.Format(time.RFC3339)
			}
			newUse.RenewedAt = now.Format(time.RFC3339)
			ag.Uses[i] = newUse
			break
		}
	}
	if !found {
		ag.Uses = append(ag.Uses, newUse)
	}
	if err := agent.Write(loc.AbsDir, ag); err != nil {
		return nil, err
	}
	warns := event.TryEmit(ws.Root, lp, event.Draft{
		Kind:    event.KindResourceClaimed,
		Actor:   agentID,
		Role:    ag.Role,
		Task:    taskID,
		Subject: rel,
		Result:  "ok",
		Changes: []string{"mode=" + opts.Mode, "expires_at=" + newUse.ExpiresAt},
		References: []string{
			filepath.ToSlash(filepath.Join(root.Rel(ws.Root, agent.Dir(loc.AbsDir, agentID)), schema.FileAgent)),
		},
	})
	out := map[string]any{
		"task":       taskID,
		"agent":      agentID,
		"path":       rel,
		"mode":       opts.Mode,
		"purpose":    opts.Purpose,
		"claimed_at": newUse.ClaimedAt,
		"expires_at": newUse.ExpiresAt,
		"state":      StateActive,
		"replaced":   replaced,
	}
	return event.WithWarnings(out, warns), nil
}

func lazyRewriteStates(uses []agent.Use, now time.Time) []agent.Use {
	out := make([]agent.Use, len(uses))
	for i, u := range uses {
		u.State = EffectiveState(u, now)
		out[i] = u
	}
	return out
}

// Renew extends expiry for an existing claim owned by the actor.
func Renew(ws *root.Workspace, lp lock.Provider, taskID, agentID, path string, opts UseOpts) (map[string]any, error) {
	rel, err := NormalizePath(ws.Root, path)
	if err != nil {
		return nil, err
	}
	loc, _, err := requireActor(ws, taskID, agentID)
	if err != nil {
		return nil, err
	}

	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(
		DeclarationsLock(ws.Root),
		lock.AgentLock(ws.Root, taskID, agentID),
	); err != nil {
		return nil, err
	}
	defer multi.Release()

	now := time.Now().UTC()
	expires, err := ParseExpiry(opts, now)
	if err != nil {
		return nil, err
	}

	ag, err := agent.Read(loc.AbsDir, agentID)
	if err != nil {
		return nil, err
	}
	ag.Uses = lazyRewriteStates(ag.Uses, now)

	idx := -1
	for i, u := range ag.Uses {
		if u.Path == rel {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, schema.Operational("resource_not_held", fmt.Sprintf("no claim on %q", rel), map[string]any{"path": rel})
	}
	cur := ag.Uses[idx]
	oldExp := cur.ExpiresAt
	eff := EffectiveState(cur, now)
	if eff == StateStale {
		claims, err := ScanClaims(ws.Root, now)
		if err != nil {
			return nil, err
		}
		if cerr := findActiveConflicts(claims, rel, cur.Mode, taskID, agentID); cerr != nil {
			return nil, cerr
		}
	}

	cur.RenewedAt = now.Format(time.RFC3339)
	cur.ExpiresAt = expires.Format(time.RFC3339)
	cur.State = StateActive
	ag.Uses[idx] = cur
	if err := agent.Write(loc.AbsDir, ag); err != nil {
		return nil, err
	}
	var warns []string
	if !event.ExpiryUnchanged(oldExp, cur.ExpiresAt) {
		warns = event.TryEmit(ws.Root, lp, event.Draft{
			Kind:    event.KindResourceRenewed,
			Actor:   agentID,
			Role:    ag.Role,
			Task:    taskID,
			Subject: rel,
			Result:  "ok",
			Changes: []string{"expires_at=" + cur.ExpiresAt, "renewed_at=" + cur.RenewedAt},
			References: []string{
				filepath.ToSlash(filepath.Join(root.Rel(ws.Root, agent.Dir(loc.AbsDir, agentID)), schema.FileAgent)),
			},
		})
	}
	out := map[string]any{
		"task":       taskID,
		"agent":      agentID,
		"path":       rel,
		"mode":       cur.Mode,
		"expires_at": cur.ExpiresAt,
		"renewed_at": cur.RenewedAt,
		"state":      StateActive,
	}
	return event.WithWarnings(out, warns), nil
}

// ReleaseOpts configures owner or force release.
type ReleaseOpts struct {
	Reason    string
	Force     bool
	AsAgent   string // target agent when force; defaults to actor agentID
	ActorTask string
	Actor     string // caller identity for notes/threat model; unused in P2 beyond validation
}

// Release removes a claim. Owner path: actor must hold it. Force: --force --reason required.
func Release(ws *root.Workspace, lp lock.Provider, taskID, agentID, path string, opts ReleaseOpts) (map[string]any, error) {
	rel, err := NormalizePath(ws.Root, path)
	if err != nil {
		return nil, err
	}
	targetAgent := agentID
	if opts.Force {
		if strings.TrimSpace(opts.Reason) == "" {
			return nil, schema.Usage("missing_reason", "--reason is required with --force", nil)
		}
		if opts.AsAgent != "" {
			targetAgent = opts.AsAgent
		}
		if taskID == "" || targetAgent == "" {
			return nil, schema.Usage("missing_identity", "--task and --agent are required for force release", nil)
		}
	} else {
		if _, _, err := requireActor(ws, taskID, agentID); err != nil {
			return nil, err
		}
		targetAgent = agentID
	}

	loc, err := task.Find(ws.Root, taskID)
	if err != nil {
		return nil, err
	}

	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(
		DeclarationsLock(ws.Root),
		lock.AgentLock(ws.Root, taskID, targetAgent),
	); err != nil {
		return nil, err
	}
	defer multi.Release()

	ag, err := agent.Read(loc.AbsDir, targetAgent)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, schema.Operational("agent_not_found", fmt.Sprintf("agent %q not found", targetAgent), nil)
		}
		return nil, err
	}
	now := time.Now().UTC()
	ag.Uses = lazyRewriteStates(ag.Uses, now)

	idx := -1
	for i, u := range ag.Uses {
		if u.Path == rel {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, schema.Operational("resource_not_held", fmt.Sprintf("no claim on %q", rel), map[string]any{"path": rel, "agent": targetAgent})
	}
	released := ag.Uses[idx]
	ag.Uses = append(ag.Uses[:idx], ag.Uses[idx+1:]...)
	if err := agent.Write(loc.AbsDir, ag); err != nil {
		return nil, err
	}
	actor := opts.Actor
	if actor == "" {
		actor = targetAgent
	}
	warns := event.TryEmit(ws.Root, lp, event.Draft{
		Kind:    event.KindResourceReleased,
		Actor:   actor,
		Role:    ag.Role,
		Task:    taskID,
		Subject: rel,
		Result:  "ok",
		Reason:  opts.Reason,
		Changes: []string{"mode=" + released.Mode, fmt.Sprintf("forced=%v", opts.Force)},
		References: []string{
			filepath.ToSlash(filepath.Join(root.Rel(ws.Root, agent.Dir(loc.AbsDir, targetAgent)), schema.FileAgent)),
		},
	})
	out := map[string]any{
		"task":   taskID,
		"agent":  targetAgent,
		"path":   rel,
		"forced": opts.Force,
		"reason": opts.Reason,
	}
	return event.WithWarnings(out, warns), nil
}

// ReleaseAll removes every use for the agent (used by leave --release-uses).
func ReleaseAll(ws *root.Workspace, lp lock.Provider, taskID, agentID string) ([]string, error) {
	loc, err := task.Find(ws.Root, taskID)
	if err != nil {
		return nil, err
	}
	multi := lock.NewMulti(lp)
	if err := multi.AcquireAll(
		DeclarationsLock(ws.Root),
		lock.AgentLock(ws.Root, taskID, agentID),
	); err != nil {
		return nil, err
	}
	defer multi.Release()

	ag, err := agent.Read(loc.AbsDir, agentID)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, u := range ag.Uses {
		paths = append(paths, u.Path)
	}
	ag.Uses = nil
	if err := agent.Write(loc.AbsDir, ag); err != nil {
		return nil, err
	}
	return paths, nil
}

// ListFilters optional filters for list.
type ListFilters struct {
	TaskID  string
	AgentID string
	Prefix  string
	Limit   int
}

// List returns claims (computed stale without write).
func List(ws *root.Workspace, f ListFilters) (map[string]any, error) {
	now := time.Now().UTC()
	claims, err := ScanClaims(ws.Root, now)
	if err != nil {
		return nil, err
	}
	prefix := strings.Trim(filepath.ToSlash(f.Prefix), "/")
	rows := make([]map[string]any, 0)
	for _, c := range claims {
		if f.TaskID != "" && c.TaskID != f.TaskID {
			continue
		}
		if f.AgentID != "" && c.AgentID != f.AgentID {
			continue
		}
		if prefix != "" {
			if c.Use.Path != prefix && !strings.HasPrefix(c.Use.Path, prefix+"/") && !Overlaps(c.Use.Path, prefix) {
				// path prefix filter: component-aware startswith on path string is OK for listing
				if !strings.HasPrefix(c.Use.Path, prefix) {
					continue
				}
			}
		}
		rows = append(rows, map[string]any{
			"task":       c.TaskID,
			"agent":      c.AgentID,
			"path":       c.Use.Path,
			"mode":       c.Use.Mode,
			"purpose":    c.Use.Purpose,
			"claimed_at": c.Use.ClaimedAt,
			"expires_at": c.Use.ExpiresAt,
			"renewed_at": c.Use.RenewedAt,
			"state":      c.Use.State,
		})
		if f.Limit > 0 && len(rows) >= f.Limit {
			break
		}
	}
	return map[string]any{"claims": rows, "count": len(rows)}, nil
}

// HasBlockingUses reports whether agent still has active or stale uses.
func HasBlockingUses(uses []agent.Use, now time.Time) bool {
	for _, u := range uses {
		st := EffectiveState(u, now)
		if st == StateActive || st == StateStale {
			return true
		}
	}
	return false
}

// TaskHasOrphanUses reports any agent under the task with active/stale uses.
func TaskHasOrphanUses(taskDir string, now time.Time) ([]string, error) {
	agents, err := agent.List(taskDir)
	if err != nil {
		return nil, err
	}
	var holders []string
	for _, a := range agents {
		if HasBlockingUses(a.Uses, now) {
			holders = append(holders, a.ID)
		}
	}
	return holders, nil
}

// CheckPromoteDest returns conflict if dest overlaps foreign active read or exclusive not owned by promoter.
func CheckPromoteDest(wsRoot, destRel, taskID, agentID string, now time.Time) error {
	destRel = strings.Trim(filepath.ToSlash(destRel), "/")
	claims, err := ScanClaims(wsRoot, now)
	if err != nil {
		return err
	}
	for _, c := range claims {
		if c.Use.State != StateActive {
			continue
		}
		if !Overlaps(c.Use.Path, destRel) {
			continue
		}
		own := c.TaskID == taskID && c.AgentID == agentID
		if own && c.Use.Mode == ModeExclusive {
			continue // owner may promote into own exclusive
		}
		// foreign active exclusive OR any active read (including own-only read? architecture:
		// refuse overlapping any active foreign read or any active exclusive not owned by promoter
		if c.Use.Mode == ModeExclusive && !own {
			return schema.Conflict("resource_conflict", "destination overlaps foreign exclusive claim", map[string]any{
				"task": c.TaskID, "agent": c.AgentID, "path": c.Use.Path, "mode": c.Use.Mode, "expires_at": c.Use.ExpiresAt,
			})
		}
		if c.Use.Mode == ModeRead && !own {
			return schema.Conflict("resource_conflict", "destination overlaps foreign read claim", map[string]any{
				"task": c.TaskID, "agent": c.AgentID, "path": c.Use.Path, "mode": c.Use.Mode, "expires_at": c.Use.ExpiresAt,
			})
		}
		if c.Use.Mode == ModeRead && own {
			// sole own read: still refuse per architecture ("refuse promote into path overlapping any active foreign read
			// or any active exclusive not owned") — own read alone is allowed? Decision says refuse foreign read.
			// Own-only read: promote may change content the promoter depends on — allowed (no foreign).
			continue
		}
	}
	return nil
}
