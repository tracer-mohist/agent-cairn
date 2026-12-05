# Patterns

Patterns describe how to create structures. They are not rigid validators that force existing projects to match.

## Builtin

- `workspace` — root tool directories
- `task` — `task.toml` + `TASK.md`; deferred `agents/{agent-id}` and `children/{task-id}`
- `agent` — `agent.toml` + `scratch/` + `artifacts/` (no `repository/` or worktree slots)

## Semantics

- **Deferred slots** (`deferred = true` or `{param}` paths): not expanded when the parent is created. Instantiated by domain commands (`task join`, `task create --parent`).
- **Eager cycles**: immediate (non-deferred) pattern references that cycle are rejected by `pattern validate`.
- **optional**: default **do not create**; create when a domain operation needs the directory (`input/`, `output/`, `agents/`, `children/`).

## Custom patterns

Place TOML files under `.layout/patterns/`. Each needs `name`, `schema_version`, and `[[entries]]`.

```toml
name = "notes"
schema_version = 1
description = "Simple notes folder"

[[entries]]
path = "README.md"
kind = "file"

[[entries]]
path = "pages"
kind = "dir"
```

## Commands

```bash
agents-workspace pattern list
agents-workspace pattern show task
agents-workspace pattern validate
agents-workspace create shared/notes --pattern notes
```

No inheritance, conditions, or scripts in v1.
