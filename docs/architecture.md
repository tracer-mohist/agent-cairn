# Architecture

`agents-workspace` manages a shared filesystem workspace used by multiple Code Agents.

## Responsibility split

| Concern | Authority |
|---------|-----------|
| Physical layout | Directories under the workspace root |
| Identity and relationships | `task.toml`, `agent.toml` (+ optional `[[uses]]`), `.layout/config.toml` |
| Project internals | Untouched; projects keep native structure |
| Cross-boundary safety | CLI operations (locks, containment, no silent overwrite, cooperative resource conflict checks) |
| Meaningful history (auxiliary) | `.layout/events/*.note` (auto-emitted; not required for correctness) |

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

## Git boundary and versioned content

**Invariant: a Workspace is not a Git repository by default, and the CLI never treats it as one.**

| Rule | Meaning |
|------|---------|
| No required `.git/` | `init` never runs `git init` |
| No forced ignore file | `init` never writes `.gitignore` |
| Lifecycle ≠ VCS | Task/Agent identity and state are CLI + TOML + filesystem |
| Concurrency ≠ Git | Multi-agent safety is LockProvider + transactions, not a workspace repo |
| Promote ≠ merge | `promote` is filesystem publish (copy, no overwrite); commits/PRs stay with project Git tools |
| `check` ignores `.git` | Presence or absence of `.git` is never an error or warning |

### Control plane vs runtime

Users *may* optionally put Git at the workspace root or under subsets. Guidance only (CLI does not install it):

- **Often version (control plane):** `.layout/config.toml`, `.layout/patterns/`, `AGENTS.md`, selected `shared/` knowledge
- **Never version by contract (runtime):** `.layout/locks/`, `.layout/transactions/`, `.layout/events/`, typically `work/`, `inbox/`, `archive/`, live agent `scratch/` / `artifacts/`
- **Independently version:** each `projects/<name>/` as its own repo when desired

Sample ignore guidance (copy manually if you choose to version the root):

```gitignore
.layout/locks/
.layout/transactions/
.layout/events/
work/
inbox/
archive/
```

### Agent writable areas

In v1 agents own only `scratch/` and `artifacts/`. There is no agent `repository/` path and no worktree CLI. Project edits belong under `projects/` (or external clones) with **user-owned** Git workflows. Project-local worktrees are optional and external — not a Workspace primitive.

### Directory structure

```text
workspace/                 # NOT required to be a git root
├── .layout/               # tool control plane (+ runtime locks/tx)
├── AGENTS.md
├── shared/
├── projects/              # N independent projects / repos / non-git trees
├── inbox/
├── work/
└── archive/
```

## Lifecycle

```text
init → discover (status/path/tree)
    → create task / join agents / import materials
    → resource use/renew/release (cooperative path leases on agent.toml)
    → work in scratch; candidates in artifacts
    → promote to output/shared/projects (respects active foreign claims)
    → leave [--release-uses] → complete|cancel → archive ↔ restore → reopen
    → check / recover / migrate
```

Task **status** (`active|completed|cancelled`) is independent of **storage location** (`work/` vs `archive/`).

## Concurrency and recovery

- Cross-platform `LockProvider` (OS file locks; no TTL steal)
- Multi-resource locks acquired in sorted order
- Multi-object ops may write `.layout/transactions/` records
- `recover` applies deterministic commit/rollback rules only
- A workspace-level Git repo must not be used as a concurrency backplane
- FS helpers `RenameNoReplace` / `CopyFile` / `CopyTree` are check-then-act; exclusive create is a lock invariant on the calling command, not an atomic OS create

## Threat model

Protects cooperative agents from mistakes and races. Does **not** prevent a process with the same OS permissions from bypassing the CLI.
