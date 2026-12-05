# Limitations

## Explicit non-goals

- Does not execute or schedule agents
- Does not store credentials or conversation history
- Does not implement an ACL / permission server
- Does not reimplement Git or manage worktrees
- Does not create `repository/` directories or claim Git isolation
- Does not auto-repair user content or auto-gc beyond `inbox discard`
- Does not maintain a duplicate static filesystem index
- Does not impose framework layouts on `projects/`

## Git

Use external git/worktree tooling. Source collaboration for projects should use branches, commits, and merges — not `promote` as a substitute for merge.

## Security

Path containment and locks reduce cooperative mistakes. Any agent with shell access to the workspace can bypass the CLI.

## Platform notes

- Locks use OS-native file locking (Unix `flock`, Windows `LockFileEx`)
- Archive/restore assume `work/` and `archive/` are on the same filesystem for atomic rename
- Cross-device renames fail as operational errors
- Case-insensitive filesystems: conflicting IDs that differ only by case are rejected when detected

## Schema migration

v1 ships the `migrate` command and compatibility contract. There is no historical migrator until a second schema version exists. Newer schemas are always refused.
