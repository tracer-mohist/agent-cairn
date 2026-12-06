package check

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/fsx"
	"github.com/tracer-mohist/agent-cairn/internal/pattern"
	"github.com/tracer-mohist/agent-cairn/internal/resource"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

type Issue struct {
	Severity string `json:"severity"` // error | warning
	Code     string `json:"code"`
	Message  string `json:"message"`
	Path     string `json:"path,omitempty"`
}

func Run(ws *root.Workspace, rel string) (map[string]any, error) {
	var issues []Issue
	if !fsx.Exists(filepath.Join(ws.Root, schema.DirLayout, schema.FileConfig)) {
		issues = append(issues, Issue{Severity: "error", Code: "not_initialized", Message: "workspace config missing"})
	}
	for _, d := range []string{schema.DirShared, schema.DirProjects, schema.DirInbox, schema.DirWork, schema.DirArchive} {
		p := filepath.Join(ws.Root, d)
		if !fsx.Exists(p) {
			issues = append(issues, Issue{Severity: "warning", Code: "missing_dir", Message: "business directory missing", Path: d})
		} else if err := fsx.RejectSymlink(p); err != nil {
			issues = append(issues, Issue{Severity: "error", Code: "symlink_root_dir", Message: err.Error(), Path: d})
		}
	}

	patterns, err := pattern.LoadAll(ws.Root)
	if err != nil {
		issues = append(issues, Issue{Severity: "error", Code: "pattern_load", Message: err.Error()})
	} else if verrs := pattern.ValidateAll(patterns); len(verrs) > 0 {
		for _, v := range verrs {
			issues = append(issues, Issue{Severity: "error", Code: "pattern_invalid", Message: v})
		}
	}

	issues = append(issues, scanCorruptTaskMeta(ws.Root)...)

	locs, err := task.Scan(ws.Root)
	if err != nil {
		issues = append(issues, Issue{Severity: "error", Code: "task_scan", Message: err.Error()})
	}
	byID := map[string]task.Location{}
	fold := map[string]string{}
	for _, loc := range locs {
		if prev, ok := fold[schema.FoldKey(loc.ID)]; ok && prev != loc.ID {
			issues = append(issues, Issue{Severity: "error", Code: "id_case_conflict", Message: "task id case conflict", Path: loc.RelDir})
		}
		fold[schema.FoldKey(loc.ID)] = loc.ID
		if other, ok := byID[loc.ID]; ok {
			issues = append(issues, Issue{Severity: "error", Code: "duplicate_task_id", Message: "duplicate task id", Path: loc.RelDir + " and " + other.RelDir})
		}
		byID[loc.ID] = loc
		// Parent existence is checked after the full scan (parents may appear later).
		for _, p := range loc.Meta.Projects {
			proj := filepath.Join(ws.Root, schema.DirProjects, filepath.FromSlash(p))
			if !fsx.Exists(proj) {
				issues = append(issues, Issue{Severity: "error", Code: "missing_project", Message: "linked project missing", Path: loc.RelDir + " -> " + p})
			}
		}
		agents, _ := agent.List(loc.AbsDir)
		seenAgent := map[string]struct{}{}
		for _, a := range agents {
			if _, ok := seenAgent[schema.FoldKey(a.ID)]; ok {
				issues = append(issues, Issue{Severity: "error", Code: "agent_case_conflict", Message: "agent id case conflict", Path: loc.RelDir})
			}
			seenAgent[schema.FoldKey(a.ID)] = struct{}{}
			dir := agent.Dir(loc.AbsDir, a.ID)
			if a.ID != filepath.Base(dir) {
				issues = append(issues, Issue{Severity: "warning", Code: "agent_dir_mismatch", Message: "agent id and directory name differ", Path: root.Rel(ws.Root, dir)})
			}
		}
	}
	issues = append(issues, checkResourceClaims(ws.Root, locs)...)
	// parent existence
	for _, loc := range locs {
		if loc.Meta.Parent == "" {
			continue
		}
		if _, ok := byID[loc.Meta.Parent]; !ok {
			issues = append(issues, Issue{Severity: "error", Code: "missing_parent", Message: "parent task missing", Path: loc.RelDir})
		}
	}
	for _, cycle := range task.ParentCycles(locs) {
		issues = append(issues, Issue{
			Severity: "error",
			Code:     "parent_cycle",
			Message:  "task parent pointer cycle: " + strings.Join(cycle, " -> "),
		})
	}

	if rel != "" && rel != "." {
		abs, _, err := fsx.ResolveUnder(ws.Root, rel)
		if err != nil {
			issues = append(issues, Issue{Severity: "error", Code: "path_escape", Message: err.Error(), Path: rel})
		} else {
			_ = filepath.WalkDir(abs, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return nil //nolint:nilerr // diagnostic walk: keep scanning after per-entry errors
				}
				if d.Type()&os.ModeSymlink != 0 {
					target, _ := os.Readlink(path)
					if strings.Contains(target, "..") {
						issues = append(issues, Issue{Severity: "warning", Code: "symlink", Message: "symlink present", Path: root.Rel(ws.Root, path)})
					}
					if _, err := fsx.RelContained(ws.Root, path); err != nil {
						issues = append(issues, Issue{Severity: "error", Code: "symlink_escape", Message: "symlink escapes workspace", Path: root.Rel(ws.Root, path)})
					}
				}
				return nil
			})
		}
	}

	if issues == nil {
		issues = []Issue{}
	}
	errors, warnings := 0, 0
	for _, i := range issues {
		if i.Severity == "error" {
			errors++
		} else {
			warnings++
		}
	}
	return map[string]any{
		"ok":       errors == 0,
		"errors":   errors,
		"warnings": warnings,
		"issues":   issues,
	}, nil
}

func checkResourceClaims(wsRoot string, locs []task.Location) []Issue {
	now := time.Now().UTC()
	claims, err := resource.ScanClaims(wsRoot, now)
	if err != nil {
		return []Issue{{Severity: "error", Code: "resource_scan", Message: err.Error()}}
	}
	var issues []Issue
	locByID := map[string]task.Location{}
	for _, loc := range locs {
		locByID[loc.ID] = loc
	}
	// Pairwise active conflicts.
	for i := 0; i < len(claims); i++ {
		a := claims[i]
		agentRel := a.AgentPath
		if a.Use.State == resource.StateStale || a.Use.State == resource.StateActive {
			exp, perr := time.Parse(time.RFC3339, a.Use.ExpiresAt)
			if perr == nil && !now.Before(exp) {
				issues = append(issues, Issue{
					Severity: "warning",
					Code:     "resource_expired",
					Message:  "resource claim expired",
					Path:     agentRel + " -> " + a.Use.Path,
				})
			} else if a.Use.State == resource.StateStale {
				issues = append(issues, Issue{
					Severity: "warning",
					Code:     "resource_expired",
					Message:  "resource claim is stale",
					Path:     agentRel + " -> " + a.Use.Path,
				})
			}
		}
		if _, err := resource.NormalizePath(wsRoot, a.Use.Path); err != nil {
			issues = append(issues, Issue{
				Severity: "error",
				Code:     "resource_path_invalid",
				Message:  err.Error(),
				Path:     agentRel + " -> " + a.Use.Path,
			})
		} else {
			abs := filepath.Join(wsRoot, filepath.FromSlash(a.Use.Path))
			if !fsx.Exists(abs) {
				issues = append(issues, Issue{
					Severity: "warning",
					Code:     "resource_path_missing",
					Message:  "claimed path does not exist on disk",
					Path:     a.Use.Path,
				})
			}
		}
		loc, ok := locByID[a.TaskID]
		if ok {
			ag, rerr := agent.Read(loc.AbsDir, a.AgentID)
			orphan := false
			if rerr == nil && ag.Status == schema.AgentLeft && resource.HasBlockingUses([]agent.Use{a.Use}, now) {
				orphan = true
			}
			if (loc.Archived || loc.Meta.Status != schema.TaskActive) && resource.HasBlockingUses([]agent.Use{a.Use}, now) {
				orphan = true
			}
			if orphan {
				issues = append(issues, Issue{
					Severity: "warning",
					Code:     "resource_orphan",
					Message:  "resource uses present on left agent or non-active task",
					Path:     agentRel + " -> " + a.Use.Path,
				})
			}
		}
		if a.Use.State != resource.StateActive {
			continue
		}
		for j := i + 1; j < len(claims); j++ {
			b := claims[j]
			if b.Use.State != resource.StateActive {
				continue
			}
			if a.TaskID == b.TaskID && a.AgentID == b.AgentID && a.Use.Path == b.Use.Path {
				continue
			}
			if !resource.Overlaps(a.Use.Path, b.Use.Path) {
				continue
			}
			if !resource.ModesConflict(a.Use.Mode, b.Use.Mode) {
				continue
			}
			issues = append(issues, Issue{
				Severity: "error",
				Code:     "resource_conflict",
				Message:  "overlapping active resource declarations",
				Path:     a.Use.Path + " vs " + b.Use.Path,
			})
		}
	}
	return issues
}

// scanCorruptTaskMeta walks work/ and archive/ for task.toml files that fail to parse
// or fail schema checks — Scan() skips these, so check must surface them explicitly.
func scanCorruptTaskMeta(wsRoot string) []Issue {
	var issues []Issue
	for _, base := range []string{
		filepath.Join(wsRoot, schema.DirWork),
		filepath.Join(wsRoot, schema.DirArchive),
	} {
		if !fsx.Exists(base) {
			continue
		}
		_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != schema.FileTask {
				return nil //nolint:nilerr // diagnostic walk: skip unreadable entries, keep scanning
			}
			dir := filepath.Dir(path)
			if _, err := task.ReadMeta(dir); err != nil {
				issues = append(issues, Issue{
					Severity: "error",
					Code:     "task_meta_invalid",
					Message:  err.Error(),
					Path:     root.Rel(wsRoot, dir),
				})
			}
			return nil
		})
	}
	return issues
}
