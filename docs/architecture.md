# Architecture

`agents-workspace` manages a shared filesystem workspace used by multiple Code Agents.

## Responsibility split

| Concern | Authority |
|---------|-----------|
| Physical layout | Directories under the workspace root |
| Identity and relationships | `task.toml`, `agent.toml`, `.layout/config.toml` |
| Project internals | Untouched; projects keep native structure |
| Cross-boundary safety | CLI operations (locks, containment, no silent overwrite) |

## Entities

- **Workspace** — shared environment rooted at `.layout/config.toml`
- **Project** — authoritative content under `projects/` (native layout)
- **Task** — recursive work unit under `work/` or `archive/`
- **Agent** — independent writer identity inside a task (`agents/<id>/`)
- **Pattern** — reusable structure description (builtin + `.layout/patterns/`)

## Three sources of truth

1. `.layout/config.toml` — tool configuration and schema version
2. `task.toml` / `agent.toml` — status and relationships
3. Filesystem — actual files and directories

There is no global database or static directory index. Task lookup scans `task.toml` files.

## Lifecycle

```text
init → discover (status/path/tree)
    → create task / join agents / import materials
    → work in scratch; candidates in artifacts
    → promote to output/shared/projects
    → leave → complete|cancel → archive ↔ restore → reopen
    → check / recover / migrate
```

Task **status** (`active|completed|cancelled`) is independent of **storage location** (`work/` vs `archive/`).

## Concurrency and recovery

- Cross-platform `LockProvider` (OS file locks; no TTL steal)
- Multi-resource locks acquired in sorted order
- Multi-object ops may write `.layout/transactions/` records
- `recover` applies deterministic commit/rollback rules only

## Threat model

Protects cooperative agents from mistakes and races. Does **not** prevent a process with the same OS permissions from bypassing the CLI.
