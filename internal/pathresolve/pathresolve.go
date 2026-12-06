package pathresolve

import (
	"fmt"
	"path/filepath"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
)

func Resolve(ws *root.Workspace, area, taskID, agentID string) (map[string]any, error) {
	unknownTask := taskID == ""
	unknownAgent := agentID == ""
	data := map[string]any{
		"area":  area,
		"task":  valueOrUnknown(taskID),
		"agent": valueOrUnknown(agentID),
	}
	switch area {
	case "root":
		data["path"] = "."
		data["abs"] = ws.Root
		return data, nil
	case "shared":
		data["path"] = schema.DirShared
		data["abs"] = filepath.Join(ws.Root, schema.DirShared)
		return data, nil
	case "projects":
		data["path"] = schema.DirProjects
		data["abs"] = filepath.Join(ws.Root, schema.DirProjects)
		return data, nil
	case "inbox":
		data["path"] = schema.DirInbox
		data["abs"] = filepath.Join(ws.Root, schema.DirInbox)
		return data, nil
	case "work":
		data["path"] = schema.DirWork
		data["abs"] = filepath.Join(ws.Root, schema.DirWork)
		return data, nil
	case "archive":
		data["path"] = schema.DirArchive
		data["abs"] = filepath.Join(ws.Root, schema.DirArchive)
		return data, nil
	case "events":
		rel := filepath.ToSlash(filepath.Join(schema.DirLayout, "events"))
		data["path"] = rel
		data["abs"] = filepath.Join(ws.Root, schema.DirLayout, "events")
		return data, nil
	case "task", "input", "output", "children", "agents":
		if unknownTask {
			data["path"] = "unknown"
			return data, nil
		}
		loc, err := task.Find(ws.Root, taskID)
		if err != nil {
			return nil, err
		}
		sub := ""
		switch area {
		case "input":
			sub = schema.DirInput
		case "output":
			sub = schema.DirOutput
		case "children":
			sub = schema.DirChildren
		case "agents":
			sub = schema.DirAgents
		}
		p := loc.RelDir
		abs := loc.AbsDir
		if sub != "" {
			p = filepath.ToSlash(filepath.Join(loc.RelDir, sub))
			abs = filepath.Join(loc.AbsDir, sub)
		}
		data["path"] = p
		data["abs"] = abs
		data["archived"] = loc.Archived
		data["status"] = loc.Meta.Status
		return data, nil
	case "scratch", "artifacts", "agent":
		if unknownTask || unknownAgent {
			data["path"] = "unknown"
			return data, nil
		}
		loc, err := task.Find(ws.Root, taskID)
		if err != nil {
			return nil, err
		}
		base := agent.Dir(loc.AbsDir, agentID)
		sub := ""
		switch area {
		case "scratch":
			sub = schema.DirScratch
		case "artifacts":
			sub = schema.DirArtifacts
		}
		abs := base
		rel := root.Rel(ws.Root, base)
		if sub != "" {
			abs = filepath.Join(base, sub)
			rel = root.Rel(ws.Root, abs)
		}
		data["path"] = rel
		data["abs"] = abs
		return data, nil
	default:
		return nil, schema.Usage("unknown_area", fmt.Sprintf("unknown area %q", area), map[string]any{
			"areas": []string{"root", "shared", "projects", "inbox", "work", "archive", "events", "task", "input", "output", "children", "agents", "agent", "scratch", "artifacts"},
		})
	}
}

func valueOrUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
