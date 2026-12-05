# agents-workspace

Production-oriented CLI for managing a **shared workspace** used by many Code Agents (different vendors, models, and roles).

Directories provide stable physical organization. Metadata (`task.toml`, `agent.toml`) holds identities and relationships. Projects keep their native structure. The CLI performs safe cross-boundary operations: intake, import, promote, archive/restore, and structural checks.

## Install

```bash
go install agents-workspace/cmd/agents-workspace@latest
# or from this repo:
go build -o agents-workspace ./cmd/agents-workspace
```

Requires Go 1.22+.

## Quick start

```bash
agents-workspace init ./my-workspace
cd ./my-workspace

mkdir -p projects/billing
# keep your real project layout under projects/

agents-workspace task create T-001 --project billing
agents-workspace task join T-001 --agent implementer --role implementation

export AGENTS_WORKSPACE_TASK_ID=T-001
export AGENTS_WORKSPACE_AGENT_ID=implementer

agents-workspace path scratch
agents-workspace path artifacts

# After writing a candidate under artifacts/:
agents-workspace promote result.md --to work/T-001/output/result.md

agents-workspace task leave T-001 --agent implementer
agents-workspace task complete T-001
agents-workspace task archive T-001
agents-workspace check --json
```

## What it manages

```text
workspace/
├── .layout/          # config, patterns, locks, transactions
├── AGENTS.md
├── shared/
├── projects/         # authoritative project trees (native layout)
├── inbox/
├── work/<task-id>/   # active tasks
└── archive/<task-id>/
```

Each task agent gets isolated `scratch/` and `artifacts/`. Promote publishes from `artifacts/` to `output/`, `shared/`, or `projects/` without silent overwrite.

## Design docs

- [Architecture](docs/architecture.md)
- [CLI](docs/cli.md)
- [Metadata](docs/metadata.md)
- [Patterns](docs/patterns.md)
- [Limitations](docs/limitations.md)

## Develop

```bash
gofmt -w ./cmd ./internal
go vet ./...
go test ./...
go test -race ./internal/task ./internal/fsx ./internal/tx ./internal/cli
```

## License

Use as needed in your agent infrastructure. Keep limitations in mind for production threat modeling.
