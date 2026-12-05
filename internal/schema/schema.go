package schema

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const SchemaVersion = 1

const (
	EnvRoot  = "AGENTS_WORKSPACE_ROOT"
	EnvTask  = "AGENTS_WORKSPACE_TASK_ID"
	EnvAgent = "AGENTS_WORKSPACE_AGENT_ID"
)

const (
	ExitOK           = 0
	ExitInternal     = 1
	ExitUsage        = 2
	ExitValidation   = 3
	ExitConflict     = 4
	ExitOperational  = 5
	ExitIncompatible = 6
)

const (
	DirLayout    = ".layout"
	DirPatterns  = "patterns"
	DirLocks     = "locks"
	DirTx        = "transactions"
	DirShared    = "shared"
	DirProjects  = "projects"
	DirInbox     = "inbox"
	DirWork      = "work"
	DirArchive   = "archive"
	DirAgents    = "agents"
	DirChildren  = "children"
	DirInput     = "input"
	DirOutput    = "output"
	DirScratch   = "scratch"
	DirArtifacts = "artifacts"
	FileConfig   = "config.toml"
	FileTask     = "task.toml"
	FileAgent    = "agent.toml"
	FileTaskMD   = "TASK.md"
	FileAgentsMD = "AGENTS.md"
)

type TaskStatus string

const (
	TaskActive    TaskStatus = "active"
	TaskCompleted TaskStatus = "completed"
	TaskCancelled TaskStatus = "cancelled"
)

type AgentStatus string

const (
	AgentJoined AgentStatus = "joined"
	AgentLeft   AgentStatus = "left"
)

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

var windowsReserved = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

func ValidateID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid id %q: must match %s", id, idPattern.String())
	}
	base := id
	if i := strings.IndexByte(id, '.'); i >= 0 {
		base = id[:i]
	}
	if _, ok := windowsReserved[strings.ToUpper(base)]; ok {
		return fmt.Errorf("invalid id %q: reserved name", id)
	}
	for _, r := range id {
		if unicode.IsSpace(r) {
			return fmt.Errorf("invalid id %q: whitespace not allowed", id)
		}
	}
	return nil
}

func FoldKey(s string) string {
	return strings.ToLower(s)
}
