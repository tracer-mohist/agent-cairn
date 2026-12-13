package skill

import "github.com/tracer-mohist/agent-cairn/internal/schema"

// Command is one top-level agents-workspace verb.
// Verbs are the subcommands of that verb (empty when it has none).
// Names must match the CLI switch. Tests parse the switch and fail on drift.
type Command struct {
	Name    string
	Summary string
	Verbs   []string
}

// EnvBinding is one global flag and its environment variable.
// Name is empty when the flag has no environment variable.
type EnvBinding struct {
	Flag    string
	Name    string
	Meaning string
}

// Exit is one process status the CLI returns.
// Retryable must match the schema.Error constructors for that code.
type Exit struct {
	Code      int
	Name      string
	Retryable bool
	Action    string
}

// commandSurface is the dispatch catalog rendered into the guide.
// Keep summaries free of '|' so the Markdown table stays one row per command.
var commandSurface = []Command{
	{Name: "help", Summary: "Show command usage"},
	{Name: "version", Summary: "Print the CLI version and schema_version"},
	{Name: "init", Summary: "Create missing workspace directories and config.toml; never git init"},
	{Name: "status", Summary: "Show root, schema, and current task/agent (unknown if unset)"},
	{Name: "tree", Summary: "Print a directory tree"},
	{Name: "path", Summary: "Resolve a standard area (scratch, artifacts, shared, projects, and others)"},
	{Name: "check", Summary: "Read-only structural check; ignores .git"},
	{Name: "recover", Summary: "Finish or roll back an incomplete CLI transaction"},
	{Name: "migrate", Summary: "Schema migration contract (no-op when already current)"},
	{Name: "skill", Summary: "Print this guide; does not read a workspace or write a file"},
	{Name: "pattern", Summary: "Reusable structure descriptions", Verbs: []string{"list", "show", "validate"}},
	{Name: "create", Summary: "Instantiate a pattern at a path"},
	{Name: "task", Summary: "Task and agent lifecycle (`role set` changes a joined agent's role)", Verbs: []string{
		"create", "list", "show", "join", "leave", "role", "link", "unlink",
		"import", "complete", "cancel", "reopen", "archive", "restore",
	}},
	{Name: "intake", Summary: "Copy external material into inbox/"},
	{Name: "inbox", Summary: "One inbox entry at a time", Verbs: []string{"list", "discard"}},
	{Name: "promote", Summary: "Copy one artifacts/ file to a new destination; not a Git commit"},
	{Name: "resource", Summary: "Cooperative leases on shared, project, input, and output paths", Verbs: []string{"use", "list", "renew", "release"}},
	{Name: "note", Summary: "Read auxiliary event notes", Verbs: []string{"list", "show"}},
}

func Commands() []Command {
	out := make([]Command, len(commandSurface))
	copy(out, commandSurface)
	return out
}

func commandByName(name string) (Command, bool) {
	for _, c := range commandSurface {
		if c.Name == name {
			return c, true
		}
	}
	return Command{}, false
}

// Verbs returns the subcommands for a top-level command.
// The bool is false when the command is not in the catalog.
func Verbs(command string) ([]string, bool) {
	c, ok := commandByName(command)
	if !ok {
		return nil, false
	}
	if len(c.Verbs) == 0 {
		return nil, true
	}
	out := make([]string, len(c.Verbs))
	copy(out, c.Verbs)
	return out, true
}

// envSurface is rendered from the schema env constants so a rename cannot
// leave a stale name in the guide.
var envSurface = []EnvBinding{
	{Flag: "--root PATH", Name: schema.EnvRoot, Meaning: "Workspace root"},
	{Flag: "--task ID", Name: schema.EnvTask, Meaning: "Current task"},
	{Flag: "--agent ID", Name: schema.EnvAgent, Meaning: "Current agent"},
	{Flag: "--json", Meaning: "JSON envelope on stdout"},
}

func Env() []EnvBinding {
	out := make([]EnvBinding, len(envSurface))
	copy(out, envSurface)
	return out
}

// exitSurface covers every CLI status. Retryable literals are checked
// against schema.Usage / Conflict / Operational / … in tests.
var exitSurface = []Exit{
	{Code: schema.ExitOK, Name: "success", Retryable: false, Action: "Command finished."},
	{Code: schema.ExitInternal, Name: "internal", Retryable: false, Action: "Unexpected failure. Run recover if a multi-object command may have stopped midway."},
	{Code: schema.ExitUsage, Name: "usage", Retryable: false, Action: "Fix the invocation. Do not retry it unchanged."},
	{Code: schema.ExitValidation, Name: "validation", Retryable: false, Action: "Fix the input or the workspace structure. Do not retry it unchanged."},
	{Code: schema.ExitConflict, Name: "conflict", Retryable: true, Action: "Busy lock, overlapping claim, destination exists, or illegal transition. Re-read state and retry."},
	{Code: schema.ExitOperational, Name: "operational", Retryable: true, Action: "Transient I/O failure. Retry the same command."},
	{Code: schema.ExitIncompatible, Name: "incompatible", Retryable: false, Action: "Schema is newer or older than this CLI. Retrying with this binary will not help."},
}

func Exits() []Exit {
	out := make([]Exit, len(exitSurface))
	copy(out, exitSurface)
	return out
}
