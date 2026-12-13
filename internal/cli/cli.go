package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tracer-mohist/agent-cairn/internal/agent"
	"github.com/tracer-mohist/agent-cairn/internal/check"
	"github.com/tracer-mohist/agent-cairn/internal/event"
	"github.com/tracer-mohist/agent-cairn/internal/inbox"
	"github.com/tracer-mohist/agent-cairn/internal/lock"
	"github.com/tracer-mohist/agent-cairn/internal/migrate"
	"github.com/tracer-mohist/agent-cairn/internal/output"
	"github.com/tracer-mohist/agent-cairn/internal/pathresolve"
	"github.com/tracer-mohist/agent-cairn/internal/pattern"
	"github.com/tracer-mohist/agent-cairn/internal/promote"
	"github.com/tracer-mohist/agent-cairn/internal/recover"
	"github.com/tracer-mohist/agent-cairn/internal/resource"
	"github.com/tracer-mohist/agent-cairn/internal/root"
	"github.com/tracer-mohist/agent-cairn/internal/schema"
	"github.com/tracer-mohist/agent-cairn/internal/task"
	"github.com/tracer-mohist/agent-cairn/internal/tree"
)

const Version = "1.0.1"

type Global struct {
	Root  string
	Task  string
	Agent string
	JSON  bool
	Lock  lock.Provider
}

func Main(args []string) int {
	g := &Global{Lock: lock.NewProvider()}
	args = parseGlobal(args, g)
	if len(args) == 0 {
		return help(g, "")
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "help", "--help", "-h":
		return help(g, first(rest))
	case "version", "--version":
		return runVersion(g)
	case "skill":
		return runSkill(g, rest)
	case "init":
		return runInit(g, rest)
	case "status":
		return runStatus(g)
	case "tree":
		return runTree(g, rest)
	case "path":
		return runPath(g, rest)
	case "check":
		return runCheck(g, rest)
	case "recover":
		return runRecover(g, rest)
	case "migrate":
		return runMigrate(g, rest)
	case "pattern":
		return runPattern(g, rest)
	case "create":
		return runCreate(g, rest)
	case "task":
		return runTask(g, rest)
	case "intake":
		return runIntake(g, rest)
	case "inbox":
		return runInbox(g, rest)
	case "promote":
		return runPromote(g, rest)
	case "resource":
		return runResource(g, rest)
	case "note":
		return runNote(g, rest)
	default:
		p := output.New(g.JSON, cmd)
		return p.Fail(schema.Usage("unknown_command", fmt.Sprintf("unknown command %q", cmd), nil), nil)
	}
}

func parseGlobal(args []string, g *Global) []string {
	g.Root = os.Getenv(schema.EnvRoot)
	g.Task = os.Getenv(schema.EnvTask)
	g.Agent = os.Getenv(schema.EnvAgent)
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			g.JSON = true
		case a == "--root" && i+1 < len(args):
			i++
			g.Root = args[i]
		case strings.HasPrefix(a, "--root="):
			g.Root = strings.TrimPrefix(a, "--root=")
		case a == "--task" && i+1 < len(args):
			i++
			g.Task = args[i]
		case strings.HasPrefix(a, "--task="):
			g.Task = strings.TrimPrefix(a, "--task=")
		case a == "--agent" && i+1 < len(args):
			i++
			g.Agent = args[i]
		case strings.HasPrefix(a, "--agent="):
			g.Agent = strings.TrimPrefix(a, "--agent=")
		default:
			out = append(out, a)
		}
	}
	return out
}

func openWS(g *Global, requireCurrent bool) (*root.Workspace, *schema.Error) {
	ws, err := root.Find(g.Root)
	if err != nil {
		return nil, schema.AsError(err)
	}
	if requireCurrent {
		if err := ws.RequireCurrentSchema(); err != nil {
			return nil, schema.AsError(err)
		}
	}
	return ws, nil
}

func runVersion(g *Global) int {
	p := output.New(g.JSON, "version")
	return p.Success(map[string]any{"version": Version, "schema_version": schema.SchemaVersion}, nil)
}

func runInit(g *Global, args []string) int {
	p := output.New(g.JSON, "init")
	target := g.Root
	if len(args) > 0 {
		target = args[0]
	}
	if target == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		target = cwd
	}
	ws, created, err := root.Init(target)
	if err != nil {
		return p.Fail(schema.AsError(err), nil)
	}
	return p.Success(map[string]any{
		"root":           ws.Root,
		"created":        created,
		"schema_version": ws.Config.SchemaVersion,
	}, nil)
}

func runStatus(g *Global) int {
	p := output.New(g.JSON, "status")
	ws, serr := openWS(g, false)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	data := map[string]any{
		"root":           ws.Root,
		"schema_version": ws.Config.SchemaVersion,
		"task":           valueOrUnknown(g.Task),
		"agent":          valueOrUnknown(g.Agent),
		"cli_version":    Version,
	}
	if g.Task != "" {
		if loc, err := task.Find(ws.Root, g.Task); err == nil {
			data["task_status"] = loc.Meta.Status
			data["task_path"] = loc.RelDir
			data["task_archived"] = loc.Archived
		}
	}
	return p.Success(data, nil)
}

func runTree(g *Global, args []string) int {
	p := output.New(g.JSON, "tree")
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	path := "."
	depth, limit := 3, 200
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--depth" && i+1 < len(args):
			i++
			depth, _ = strconv.Atoi(args[i])
		case strings.HasPrefix(args[i], "--depth="):
			depth, _ = strconv.Atoi(strings.TrimPrefix(args[i], "--depth="))
		case args[i] == "--limit" && i+1 < len(args):
			i++
			limit, _ = strconv.Atoi(args[i])
		case strings.HasPrefix(args[i], "--limit="):
			limit, _ = strconv.Atoi(strings.TrimPrefix(args[i], "--limit="))
		case !strings.HasPrefix(args[i], "-"):
			path = args[i]
		}
	}
	node, err := tree.Build(ws, path, depth, limit)
	if err != nil {
		return p.Fail(schema.AsError(err), nil)
	}
	if g.JSON {
		return p.Success(node, nil)
	}
	if _, err := fmt.Fprint(os.Stdout, tree.FormatText(node)); err != nil {
		return p.Fail(schema.Internal("stdout write failed", nil), nil)
	}
	return schema.ExitOK
}

func runPath(g *Global, args []string) int {
	p := output.New(g.JSON, "path")
	if len(args) < 1 {
		return p.Fail(schema.Usage("missing_area", "usage: path <AREA>", nil), nil)
	}
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	taskID, agentID := g.Task, g.Agent
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		switch {
		case rest[i] == "--task" && i+1 < len(rest):
			i++
			taskID = rest[i]
		case rest[i] == "--agent" && i+1 < len(rest):
			i++
			agentID = rest[i]
		}
	}
	data, err := pathresolve.Resolve(ws, args[0], taskID, agentID)
	if err != nil {
		return p.Fail(schema.AsError(err), nil)
	}
	return p.Success(data, nil)
}

func runCheck(g *Global, args []string) int {
	p := output.New(g.JSON, "check")
	ws, serr := openWS(g, false)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	rel := ""
	if len(args) > 0 {
		rel = args[0]
	}
	data, err := check.Run(ws, rel)
	if err != nil {
		return p.Fail(schema.AsError(err), nil)
	}
	code := p.Success(data, nil)
	if ok, _ := data["ok"].(bool); !ok {
		return schema.ExitValidation
	}
	return code
}

func runRecover(g *Global, args []string) int {
	p := output.New(g.JSON, "recover")
	ws, serr := openWS(g, false)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	dry := hasFlag(args, "--dry-run")
	data, err := recover.Run(ws, dry)
	if err != nil {
		return p.Fail(schema.AsError(err), nil)
	}
	return p.Success(data, event.TakeWarnings(data))
}

func runMigrate(g *Global, args []string) int {
	p := output.New(g.JSON, "migrate")
	ws, serr := openWS(g, false)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	dry := hasFlag(args, "--dry-run")
	data, err := migrate.Run(ws, dry)
	if err != nil {
		return p.Fail(schema.AsError(err), data)
	}
	return p.Success(data, nil)
}

func runPattern(g *Global, args []string) int {
	if len(args) == 0 {
		p := output.New(g.JSON, "pattern")
		return p.Fail(schema.Usage("missing_subcommand", "usage: pattern list|show|validate", nil), nil)
	}
	sub := args[0]
	p := output.New(g.JSON, "pattern "+sub)
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	switch sub {
	case "list":
		rows, err := pattern.ListNames(ws.Root)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"patterns": rows}, nil)
	case "show":
		if len(args) < 2 {
			return p.Fail(schema.Usage("missing_name", "usage: pattern show <NAME>", nil), nil)
		}
		all, err := pattern.LoadAll(ws.Root)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		pat, ok := all[args[1]]
		if !ok {
			return p.Fail(schema.Validation("pattern_not_found", "pattern not found", nil), nil)
		}
		return p.Success(pat, nil)
	case "validate":
		all, err := pattern.LoadAll(ws.Root)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		errs := pattern.ValidateAll(all)
		data := map[string]any{"ok": len(errs) == 0, "errors": errs}
		if len(errs) > 0 {
			_ = p.Success(data, nil)
			return schema.ExitValidation
		}
		return p.Success(data, nil)
	default:
		return p.Fail(schema.Usage("unknown_subcommand", "usage: pattern list|show|validate", nil), nil)
	}
}

func runCreate(g *Global, args []string) int {
	p := output.New(g.JSON, "create")
	path := ""
	pat := ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--pattern" && i+1 < len(args):
			i++
			pat = args[i]
		case strings.HasPrefix(args[i], "--pattern="):
			pat = strings.TrimPrefix(args[i], "--pattern=")
		case !strings.HasPrefix(args[i], "-") && path == "":
			path = args[i]
		}
	}
	if path == "" || pat == "" {
		return p.Fail(schema.Usage("missing_args", "usage: create <PATH> --pattern <NAME>", nil), nil)
	}
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	if err := pattern.Instantiate(ws, path, pat, nil); err != nil {
		return p.Fail(schema.AsError(err), nil)
	}
	return p.Success(map[string]any{"path": path, "pattern": pat}, nil)
}

func runTask(g *Global, args []string) int {
	if len(args) == 0 {
		p := output.New(g.JSON, "task")
		return p.Fail(schema.Usage("missing_subcommand", "usage: task <subcommand>", nil), nil)
	}
	sub := args[0]
	rest := args[1:]
	p := output.New(g.JSON, "task "+sub)
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	svc := &task.Service{WS: ws, Lock: g.Lock}

	switch sub {
	case "create":
		id, parent := "", ""
		var projects []string
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--parent" && i+1 < len(rest):
				i++
				parent = rest[i]
			case rest[i] == "--project" && i+1 < len(rest):
				i++
				projects = append(projects, rest[i])
			case !strings.HasPrefix(rest[i], "-") && id == "":
				id = rest[i]
			}
		}
		if id == "" {
			return p.Fail(schema.Usage("missing_id", "usage: task create <ID>", nil), nil)
		}
		loc, err := svc.Create(id, parent, projects)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"id": loc.ID, "path": loc.RelDir, "status": loc.Meta.Status, "parent": loc.Meta.Parent, "projects": loc.Meta.Projects}, svc.TakeWarnings())
	case "list":
		locs, err := task.Scan(ws.Root)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		rows := make([]map[string]any, 0, len(locs))
		for _, loc := range locs {
			rows = append(rows, map[string]any{
				"id": loc.ID, "status": loc.Meta.Status, "path": loc.RelDir,
				"archived": loc.Archived, "parent": loc.Meta.Parent, "projects": loc.Meta.Projects,
			})
		}
		return p.Success(map[string]any{"tasks": rows}, nil)
	case "show":
		if len(rest) < 1 {
			return p.Fail(schema.Usage("missing_id", "usage: task show <ID>", nil), nil)
		}
		loc, err := task.Find(ws.Root, rest[0])
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		agents, _ := taskAgents(loc.AbsDir)
		return p.Success(map[string]any{
			"id": loc.ID, "status": loc.Meta.Status, "path": loc.RelDir, "archived": loc.Archived,
			"parent": loc.Meta.Parent, "projects": loc.Meta.Projects, "agents": agents,
			"created_at": loc.Meta.CreatedAt, "updated_at": loc.Meta.UpdatedAt,
		}, nil)
	case "join":
		id, agentID, role := "", g.Agent, "member"
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				agentID = rest[i]
			case rest[i] == "--role" && i+1 < len(rest):
				i++
				role = rest[i]
			case !strings.HasPrefix(rest[i], "-") && id == "":
				id = rest[i]
			}
		}
		if id == "" || agentID == "" {
			return p.Fail(schema.Usage("missing_args", "usage: task join <ID> --agent ID [--role ROLE]", nil), nil)
		}
		data, err := svc.Join(id, agentID, role)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, svc.TakeWarnings())
	case "leave":
		id, agentID := "", g.Agent
		releaseUses := false
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				agentID = rest[i]
			case rest[i] == "--release-uses":
				releaseUses = true
			case !strings.HasPrefix(rest[i], "-") && id == "":
				id = rest[i]
			}
		}
		if id == "" || agentID == "" {
			return p.Fail(schema.Usage("missing_args", "usage: task leave <ID> --agent ID [--release-uses]", nil), nil)
		}
		data, err := svc.Leave(id, agentID, releaseUses)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, svc.TakeWarnings())
	case "role":
		if len(rest) < 1 || rest[0] != "set" {
			return p.Fail(schema.Usage("missing_subcommand", "usage: task role set <ID> --agent ID --role ROLE", nil), nil)
		}
		rest = rest[1:]
		id, agentID, role := "", g.Agent, ""
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				agentID = rest[i]
			case rest[i] == "--role" && i+1 < len(rest):
				i++
				role = rest[i]
			case !strings.HasPrefix(rest[i], "-") && id == "":
				id = rest[i]
			}
		}
		data, err := svc.RoleSet(id, agentID, role)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, svc.TakeWarnings())
	case "link", "unlink":
		id, project := "", ""
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--project" && i+1 < len(rest):
				i++
				project = rest[i]
			case !strings.HasPrefix(rest[i], "-") && id == "":
				id = rest[i]
			}
		}
		if id == "" || project == "" {
			return p.Fail(schema.Usage("missing_args", fmt.Sprintf("usage: task %s <ID> --project PATH", sub), nil), nil)
		}
		var loc *task.Location
		var err error
		if sub == "link" {
			loc, err = svc.Link(id, project)
		} else {
			loc, err = svc.Unlink(id, project)
		}
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"id": loc.ID, "projects": loc.Meta.Projects}, svc.TakeWarnings())
	case "import":
		id, item := "", ""
		move := false
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--move":
				move = true
			case !strings.HasPrefix(rest[i], "-") && id == "":
				id = rest[i]
			case !strings.HasPrefix(rest[i], "-") && item == "":
				item = rest[i]
			}
		}
		if id == "" || item == "" {
			return p.Fail(schema.Usage("missing_args", "usage: task import <ID> <ITEM> [--move]", nil), nil)
		}
		data, err := svc.Import(id, item, move)
		if err != nil {
			return p.Fail(schema.AsError(err), data)
		}
		return p.Success(data, svc.TakeWarnings())
	case "complete":
		if len(rest) < 1 {
			return p.Fail(schema.Usage("missing_id", "usage: task complete <ID>", nil), nil)
		}
		loc, err := svc.Complete(rest[0])
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"id": loc.ID, "status": loc.Meta.Status}, svc.TakeWarnings())
	case "cancel":
		id, reason := "", ""
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--reason" && i+1 < len(rest):
				i++
				reason = rest[i]
			case !strings.HasPrefix(rest[i], "-") && id == "":
				id = rest[i]
			}
		}
		if id == "" {
			return p.Fail(schema.Usage("missing_id", "usage: task cancel <ID> [--reason TEXT]", nil), nil)
		}
		loc, err := svc.Cancel(id, reason)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"id": loc.ID, "status": loc.Meta.Status, "cancel_reason": loc.Meta.CancelReason}, svc.TakeWarnings())
	case "reopen":
		if len(rest) < 1 {
			return p.Fail(schema.Usage("missing_id", "usage: task reopen <ID>", nil), nil)
		}
		loc, err := svc.Reopen(rest[0])
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"id": loc.ID, "status": loc.Meta.Status}, svc.TakeWarnings())
	case "archive":
		if len(rest) < 1 {
			return p.Fail(schema.Usage("missing_id", "usage: task archive <ID>", nil), nil)
		}
		loc, err := svc.Archive(rest[0])
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"id": loc.ID, "path": loc.RelDir, "archived": loc.Archived, "status": loc.Meta.Status}, svc.TakeWarnings())
	case "restore":
		if len(rest) < 1 {
			return p.Fail(schema.Usage("missing_id", "usage: task restore <ID>", nil), nil)
		}
		loc, err := svc.Restore(rest[0])
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"id": loc.ID, "path": loc.RelDir, "archived": loc.Archived, "status": loc.Meta.Status}, svc.TakeWarnings())
	default:
		return p.Fail(schema.Usage("unknown_subcommand", "unknown task subcommand", nil), nil)
	}
}

func runIntake(g *Global, args []string) int {
	p := output.New(g.JSON, "intake")
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	source, asName := "", ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--as" && i+1 < len(args):
			i++
			asName = args[i]
		case !strings.HasPrefix(args[i], "-") && source == "":
			source = args[i]
		}
	}
	if source == "" {
		return p.Fail(schema.Usage("missing_source", "usage: intake <SOURCE> [--as PATH]", nil), nil)
	}
	data, err := inbox.Intake(ws, source, asName, g.Lock)
	if err != nil {
		return p.Fail(schema.AsError(err), nil)
	}
	return p.Success(data, event.TakeWarnings(data))
}

func runInbox(g *Global, args []string) int {
	if len(args) == 0 {
		p := output.New(g.JSON, "inbox")
		return p.Fail(schema.Usage("missing_subcommand", "usage: inbox list|discard", nil), nil)
	}
	sub := args[0]
	p := output.New(g.JSON, "inbox "+sub)
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	switch sub {
	case "list":
		rows, err := inbox.List(ws)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(map[string]any{"items": rows}, nil)
	case "discard":
		if len(args) < 2 {
			return p.Fail(schema.Usage("missing_item", "usage: inbox discard <ITEM>", nil), nil)
		}
		data, err := inbox.Discard(ws, args[1], g.Lock)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, event.TakeWarnings(data))
	default:
		return p.Fail(schema.Usage("unknown_subcommand", "usage: inbox list|discard", nil), nil)
	}
}

func runResource(g *Global, args []string) int {
	if len(args) == 0 {
		p := output.New(g.JSON, "resource")
		return p.Fail(schema.Usage("missing_subcommand", "usage: resource use|list|renew|release", nil), nil)
	}
	sub := args[0]
	rest := args[1:]
	p := output.New(g.JSON, "resource "+sub)
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	switch sub {
	case "use":
		path, mode, purpose, ttlStr, untilStr := "", "", "", "", ""
		taskID, agentID := g.Task, g.Agent
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--mode" && i+1 < len(rest):
				i++
				mode = rest[i]
			case strings.HasPrefix(rest[i], "--mode="):
				mode = strings.TrimPrefix(rest[i], "--mode=")
			case rest[i] == "--purpose" && i+1 < len(rest):
				i++
				purpose = rest[i]
			case strings.HasPrefix(rest[i], "--purpose="):
				purpose = strings.TrimPrefix(rest[i], "--purpose=")
			case rest[i] == "--ttl" && i+1 < len(rest):
				i++
				ttlStr = rest[i]
			case strings.HasPrefix(rest[i], "--ttl="):
				ttlStr = strings.TrimPrefix(rest[i], "--ttl=")
			case rest[i] == "--until" && i+1 < len(rest):
				i++
				untilStr = rest[i]
			case strings.HasPrefix(rest[i], "--until="):
				untilStr = strings.TrimPrefix(rest[i], "--until=")
			case rest[i] == "--task" && i+1 < len(rest):
				i++
				taskID = rest[i]
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				agentID = rest[i]
			case !strings.HasPrefix(rest[i], "-") && path == "":
				path = rest[i]
			}
		}
		if path == "" || mode == "" {
			return p.Fail(schema.Usage("missing_args", "usage: resource use <PATH> --mode read|exclusive [--purpose TEXT] [--ttl DUR|--until TIME]", nil), nil)
		}
		opts := resource.UseOpts{Mode: mode, Purpose: purpose}
		if err := applyTTLFlags(&opts, ttlStr, untilStr); err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		data, err := resource.Use(ws, g.Lock, taskID, agentID, path, opts)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, event.TakeWarnings(data))
	case "list":
		f := resource.ListFilters{TaskID: g.Task, AgentID: g.Agent}
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--task" && i+1 < len(rest):
				i++
				f.TaskID = rest[i]
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				f.AgentID = rest[i]
			case rest[i] == "--path" && i+1 < len(rest):
				i++
				f.Prefix = rest[i]
			case rest[i] == "--limit" && i+1 < len(rest):
				i++
				f.Limit, _ = strconv.Atoi(rest[i])
			}
		}
		data, err := resource.List(ws, f)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, nil)
	case "renew":
		path, ttlStr, untilStr := "", "", ""
		taskID, agentID := g.Task, g.Agent
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--ttl" && i+1 < len(rest):
				i++
				ttlStr = rest[i]
			case strings.HasPrefix(rest[i], "--ttl="):
				ttlStr = strings.TrimPrefix(rest[i], "--ttl=")
			case rest[i] == "--until" && i+1 < len(rest):
				i++
				untilStr = rest[i]
			case strings.HasPrefix(rest[i], "--until="):
				untilStr = strings.TrimPrefix(rest[i], "--until=")
			case rest[i] == "--task" && i+1 < len(rest):
				i++
				taskID = rest[i]
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				agentID = rest[i]
			case !strings.HasPrefix(rest[i], "-") && path == "":
				path = rest[i]
			}
		}
		if path == "" {
			return p.Fail(schema.Usage("missing_args", "usage: resource renew <PATH> [--ttl DUR|--until TIME]", nil), nil)
		}
		opts := resource.UseOpts{}
		if err := applyTTLFlags(&opts, ttlStr, untilStr); err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		data, err := resource.Renew(ws, g.Lock, taskID, agentID, path, opts)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, event.TakeWarnings(data))
	case "release":
		path, reason := "", ""
		force := false
		taskID, agentID := g.Task, g.Agent
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--force":
				force = true
			case rest[i] == "--reason" && i+1 < len(rest):
				i++
				reason = rest[i]
			case strings.HasPrefix(rest[i], "--reason="):
				reason = strings.TrimPrefix(rest[i], "--reason=")
			case rest[i] == "--task" && i+1 < len(rest):
				i++
				taskID = rest[i]
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				agentID = rest[i]
			case !strings.HasPrefix(rest[i], "-") && path == "":
				path = rest[i]
			}
		}
		if path == "" {
			return p.Fail(schema.Usage("missing_args", "usage: resource release <PATH> [--reason TEXT] | --force --reason TEXT --agent ID", nil), nil)
		}
		data, err := resource.Release(ws, g.Lock, taskID, agentID, path, resource.ReleaseOpts{
			Reason: reason,
			Force:  force,
		})
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(data, event.TakeWarnings(data))
	default:
		return p.Fail(schema.Usage("unknown_subcommand", "usage: resource use|list|renew|release", nil), nil)
	}
}

func runNote(g *Global, args []string) int {
	if len(args) == 0 {
		p := output.New(g.JSON, "note")
		return p.Fail(schema.Usage("missing_subcommand", "usage: note list|show", nil), nil)
	}
	sub := args[0]
	rest := args[1:]
	p := output.New(g.JSON, "note "+sub)
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	switch sub {
	case "list":
		f := event.ListFilters{Task: g.Task, Actor: g.Agent}
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--kind" && i+1 < len(rest):
				i++
				f.Kind = rest[i]
			case strings.HasPrefix(rest[i], "--kind="):
				f.Kind = strings.TrimPrefix(rest[i], "--kind=")
			case rest[i] == "--task" && i+1 < len(rest):
				i++
				f.Task = rest[i]
			case rest[i] == "--agent" && i+1 < len(rest):
				i++
				f.Actor = rest[i]
			case rest[i] == "--limit" && i+1 < len(rest):
				i++
				f.Limit, _ = strconv.Atoi(rest[i])
			case strings.HasPrefix(rest[i], "--limit="):
				f.Limit, _ = strconv.Atoi(strings.TrimPrefix(rest[i], "--limit="))
			}
		}
		notes, err := event.List(ws.Root, f)
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		rows := make([]map[string]any, 0, len(notes))
		for _, n := range notes {
			rows = append(rows, noteToMap(n))
		}
		return p.Success(map[string]any{"notes": rows, "count": len(rows)}, nil)
	case "show":
		if len(rest) < 1 {
			return p.Fail(schema.Usage("missing_id", "usage: note show <ID>", nil), nil)
		}
		n, err := event.Show(ws.Root, rest[0])
		if err != nil {
			return p.Fail(schema.AsError(err), nil)
		}
		return p.Success(noteToMap(n), nil)
	default:
		return p.Fail(schema.Usage("unknown_subcommand", "usage: note list|show", nil), nil)
	}
}

func noteToMap(n event.Note) map[string]any {
	m := map[string]any{
		"schema_version": n.SchemaVersion,
		"id":             n.ID,
		"at":             n.At,
		"kind":           n.Kind,
		"actor":          n.Actor,
		"result":         n.Result,
	}
	if n.Role != "" {
		m["role"] = n.Role
	}
	if n.Task != "" {
		m["task"] = n.Task
	}
	if n.Subject != "" {
		m["subject"] = n.Subject
	}
	if n.Reason != "" {
		m["reason"] = n.Reason
	}
	if len(n.Changes) > 0 {
		m["changes"] = n.Changes
	}
	if len(n.References) > 0 {
		m["references"] = n.References
	}
	if n.Next != "" {
		m["next"] = n.Next
	}
	return m
}

func applyTTLFlags(opts *resource.UseOpts, ttlStr, untilStr string) error {
	if ttlStr != "" && untilStr != "" {
		return schema.Usage("invalid_args", "use only one of --ttl or --until", nil)
	}
	if untilStr != "" {
		t, err := time.Parse(time.RFC3339, untilStr)
		if err != nil {
			return schema.Usage("invalid_until", "--until must be RFC3339", map[string]any{"until": untilStr})
		}
		opts.Until = t
		return nil
	}
	if ttlStr != "" {
		d, err := time.ParseDuration(ttlStr)
		if err != nil {
			return schema.Usage("invalid_ttl", "--ttl must be a Go duration (e.g. 4h)", map[string]any{"ttl": ttlStr})
		}
		opts.TTL = d
	}
	return nil
}

func runPromote(g *Global, args []string) int {
	p := output.New(g.JSON, "promote")
	ws, serr := openWS(g, true)
	if serr != nil {
		return p.Fail(serr, nil)
	}
	source, dest := "", ""
	dry := false
	taskID, agentID := g.Task, g.Agent
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--to" && i+1 < len(args):
			i++
			dest = args[i]
		case args[i] == "--dry-run":
			dry = true
		case args[i] == "--task" && i+1 < len(args):
			i++
			taskID = args[i]
		case args[i] == "--agent" && i+1 < len(args):
			i++
			agentID = args[i]
		case !strings.HasPrefix(args[i], "-") && source == "":
			source = args[i]
		}
	}
	data, err := promote.Run(ws, g.Lock, taskID, agentID, source, dest, dry)
	if err != nil {
		return p.Fail(schema.AsError(err), data)
	}
	return p.Success(data, event.TakeWarnings(data))
}

func taskAgents(taskDir string) ([]map[string]any, error) {
	list, err := agent.List(taskDir)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(list))
	for _, a := range list {
		out = append(out, map[string]any{
			"id": a.ID, "role": a.Role, "status": a.Status,
			"joined_at": a.JoinedAt, "left_at": a.LeftAt,
		})
	}
	return out, nil
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func first(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func valueOrUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func help(g *Global, topic string) int {
	p := output.New(g.JSON, "help")
	text := `agents-workspace — manage shared Code Agent workspaces

Usage:
  agents-workspace [--json] [--root PATH] [--task ID] [--agent ID] <command>

Workspace:
  init [ROOT]                 Initialize workspace (idempotent)
  status                      Show workspace and identity context
  tree [PATH] [--depth N]     Show directory tree
  path <AREA>                 Resolve standard paths (includes events)
  check [PATH]                Read-only structural check
  recover [--dry-run]         Recover incomplete CLI transactions
  migrate [--dry-run]         Schema migration contract
  version                     CLI version
  help                        Show this usage
  skill [--format FORMAT]    Print decision guide (stdout only, no workspace)

Pattern:
  pattern list|show|validate
  create <PATH> --pattern <NAME>

Task:
  task create <ID> [--parent ID] [--project PATH]
  task list|show <ID>
  task join <ID> --agent ID [--role ROLE]
  task leave <ID> --agent ID [--release-uses]
  task role set <ID> --agent ID --role ROLE
  task link|unlink <ID> --project PATH
  task import <ID> <ITEM> [--move]
  task complete|cancel|reopen <ID>
  task archive|restore <ID>

Coordination:
  resource use <PATH> --mode read|exclusive [--purpose TEXT] [--ttl DUR|--until TIME]
  resource list [--task ID] [--agent ID] [--path PREFIX] [--limit N]
  resource renew <PATH> [--ttl DUR|--until TIME]
  resource release <PATH> [--reason TEXT]
  resource release <PATH> --agent ID --force --reason TEXT

Event notes (auxiliary history under .layout/events/):
  note list [--kind K] [--task ID] [--agent ID] [--limit N]
  note show <ID>

Material:
  intake <SOURCE> [--as NAME]
  inbox list|discard <ITEM>
  promote <ARTIFACT> --to <DEST> [--dry-run]

Env: AGENTS_WORKSPACE_ROOT, AGENTS_WORKSPACE_TASK_ID, AGENTS_WORKSPACE_AGENT_ID
`
	if g.JSON {
		return p.Success(map[string]any{"help": text, "topic": topic}, nil)
	}
	if _, err := fmt.Fprint(os.Stdout, text); err != nil {
		return p.Fail(schema.Internal("stdout write failed", nil), nil)
	}
	return schema.ExitOK
}
