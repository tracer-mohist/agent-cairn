# CLI reference

Binary: `agents-workspace`

## Global flags and env

| Flag | Env | Meaning |
|------|-----|---------|
| `--root PATH` | `AGENTS_WORKSPACE_ROOT` | Workspace root |
| `--task ID` | `AGENTS_WORKSPACE_TASK_ID` | Current task |
| `--agent ID` | `AGENTS_WORKSPACE_AGENT_ID` | Current agent |
| `--json` | | Machine-readable envelope on stdout |

Priority: flag > environment > auto-discover upward for `.layout/config.toml`.

Missing identity is reported as `unknown` — never inferred from vendor, model, or username.

## Exit codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | Internal error |
| 2 | Usage error |
| 3 | Validation error |
| 4 | Conflict |
| 5 | Operational error |
| 6 | Unsupported / incompatible state |

## JSON envelope

```json
{
  "schema_version": 1,
  "ok": true,
  "command": "task create",
  "data": {},
  "warnings": [],
  "error": null
}
```

Errors use stable `code`, human `message`, structured `details`, and `retryable`.

## Commands

### Workspace

- `init [ROOT]` — creates missing tool dirs + `config.toml` only; **never** runs `git init` or writes `.gitignore`
- `status`
- `tree [PATH] [--depth N] [--limit N]`
- `path <AREA>` — areas: `root`, `shared`, `projects`, `inbox`, `work`, `archive`, `task`, `input`, `output`, `children`, `agents`, `agent`, `scratch`, `artifacts` (no `repository`)
- `check [PATH]` — read-only integrity; does **not** inspect `.git`
- `recover [--dry-run]`
- `migrate [--dry-run]`
- `version`

### Pattern

- `pattern list|show <NAME>|validate`
- `create <PATH> --pattern <NAME>`

### Task

- `task create <ID> [--parent ID] [--project PATH]`
- `task list` / `task show <ID>`
- `task join <ID> --agent ID [--role ROLE]`
- `task leave <ID> --agent ID`
- `task role set <ID> --agent ID --role ROLE`
- `task link|unlink <ID> --project PATH`
- `task import <ID> <ITEM> [--move]` — `<ITEM>` is a single inbox entry name (same rule as `inbox discard`)
- `task complete|cancel|reopen <ID>`
- `task archive|restore <ID>`

### Material

- `intake <SOURCE> [--as NAME]` — copy into `inbox/`
- `inbox list|discard <ITEM>` — `<ITEM>` is a single inbox entry name (no path separators)
- `promote <ARTIFACT> --to <DEST> [--dry-run]` — from current agent `artifacts/` only; filesystem publish (copy, no overwrite), **not** a Git merge/commit

## Example session

```bash
agents-workspace init ./ws
cd ./ws
mkdir -p projects/billing && echo '{}' > projects/billing/package.json

agents-workspace task create T-001 --project billing
agents-workspace task join T-001 --agent implementer --role implementation
export AGENTS_WORKSPACE_TASK_ID=T-001 AGENTS_WORKSPACE_AGENT_ID=implementer

agents-workspace path artifacts
# write candidates under that path...

agents-workspace promote report.md --to work/T-001/output/report.md
agents-workspace task leave T-001 --agent implementer
agents-workspace task complete T-001
agents-workspace task archive T-001
agents-workspace check --json
```
