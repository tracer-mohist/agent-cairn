# Metadata formats

## Workspace — `.layout/config.toml`

```toml
schema_version = 1
```

Newer-than-CLI schemas are refused. Older schemas load for `status`/`check`/`migrate` but mutating commands require current schema (`migrate` contract).

## Task — `task.toml`

```toml
schema_version = 1
id = "T-001"
status = "active"          # active | completed | cancelled
parent = ""
projects = ["billing"]
created_at = "2026-01-01T00:00:00Z"
updated_at = "2026-01-01T00:00:00Z"
# completed_at / cancelled_at / cancel_reason when applicable
```

Human narrative belongs in `TASK.md`.

### Status vs location

| Status | Meaning |
|--------|---------|
| active | Work in progress |
| completed | Finished successfully |
| cancelled | Terminated |

| Location | Meaning |
|----------|---------|
| `work/...` | Present in active tree |
| `archive/<id>/` | Physically archived |

`archive` / `restore` move directories; they do not change `completed`/`cancelled`.

## Agent — `agents/<id>/agent.toml`

```toml
schema_version = 1
id = "implementer"
role = "implementation"
status = "joined"          # joined | left
joined_at = "..."
left_at = ""

[[uses]]
path = "shared/contracts/api.md"
mode = "exclusive"         # read | exclusive
purpose = "edit contract"
claimed_at = "2026-12-06T01:00:00Z"
expires_at = "2026-12-06T05:00:00Z"
state = "active"           # active | stale
```

Membership is the set of `agent.toml` files — not an array inside `task.toml`. Optional `[[uses]]` entries are cooperative resource declarations (path identity; no schema bump). Release removes the entry.

## IDs

- Pattern: `^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`
- Task IDs unique across the whole workspace (including archive)
- Agent IDs unique within a task
- Windows reserved names rejected; case-fold conflicts treated as conflicts

## Event notes — `.layout/events/YYYY/MM/*.note`

Append-only-by-create auxiliary history (schema_version 1). Fields: `id`, `at`, `kind`, `actor`, `result`, optional `role`/`task`/`subject`/`reason`/`changes`/`references`/`next`. Notes are not required for recover/check correctness. Usually unversioned with locks/transactions.

## Transactions — `.layout/transactions/*.json`

Used for multi-object operations. `recover` commits or rolls back pending records using fixed rules.

Known ops with automatic recovery:

| Op | Pending meaning | Safe recover |
|----|-----------------|--------------|
| `task_create` | Task dir create in progress | Commit if `task.toml` exists; remove incomplete in-workspace dir otherwise; refuse outside-workspace `dest` |
| `agent_join` | Agent dir create in progress | Commit if `agent.toml` exists; remove incomplete in-workspace agent dir otherwise; refuse outside-workspace `dest` |
| `promote` | Promote copy/write in progress | Commit if dest exists; noop rollback if absent; refuse outside-workspace `dest` |

Other pending ops stay `stop_ambiguous` for manual resolution.
