# Limitations

## Explicit non-goals

- Does not execute or schedule agents
- Does not store credentials or conversation history
- Does not implement an ACL / permission server
- Does not reimplement Git, create workspace-root repos, or manage worktrees
- Does not create agent `repository/` directories or claim VCS isolation
- Does not write `.gitignore` during `init` (sample ignore guidance lives in docs only)
- Does not auto-repair user content or auto-gc beyond `inbox discard`
- Does not maintain a duplicate static filesystem index
- Does not impose framework layouts on `projects/`
- Does not orchestrate submodules, monorepos, or git-index / branch / commit operations
- Does not provide product-side CI/CD platform features inside the CLI

## Git boundary

Workspace ≠ Git repository. Lifecycle, locks, and promote are filesystem contracts.

- Project-local Git is **user-owned**. Optional worktrees are external project practice, not Workspace features.
- `promote` publishes files (copy, retain source, no overwrite). It is **not** a substitute for `git add` / `commit` / `merge` / PR.
- Promoting into a Git-tracked path under `projects/` only places files; the project's Git tool owns index/branch/commit.
- `check` never requires or forbids `.git`.
- v1 does not detect dirty Git trees before promote — only filesystem conflicts.

## Security

Path containment and locks reduce cooperative mistakes. Any agent with shell access to the workspace can bypass the CLI.

## Event notes

Event notes are auxiliary. A failed note write does not undo the primary filesystem/TOML change; callers see an `event_note_failed` warning. Notes are not a complete audit ledger and are not consulted by `recover`.

## Platform notes

- Locks use OS-native file locking (Unix `flock`, Windows `LockFileEx`)
- Archive/restore assume `work/` and `archive/` are on the same filesystem for atomic rename
- Cross-device renames fail as operational errors
- Case-insensitive filesystems: conflicting IDs that differ only by case are rejected when detected
- `RenameNoReplace` / `CopyFile` / `CopyTree` use check-then-act; exclusive create requires caller-held locks covering the destination (product commands acquire those locks before calling the helpers)

## Schema migration

v1 ships the `migrate` command and compatibility contract. There is no historical migrator until a second schema version exists. Newer schemas are always refused.
