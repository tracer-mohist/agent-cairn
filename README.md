# agents-workspace

Production-oriented CLI for managing a **shared workspace** used by many Code Agents (different vendors, models, and roles).

Directories provide stable physical organization. Metadata (`task.toml`, `agent.toml`) holds identities and relationships. Projects keep their native structure. The CLI performs safe cross-boundary operations: intake, import, promote, archive/restore, and structural checks.

A Workspace is **not** a Git repository by default. The CLI never runs `git init`, never writes `.gitignore`, and never treats Git as concurrency or lifecycle. See [Architecture — Git boundary](docs/architecture.md#git-boundary-and-versioned-content).

`agents-workspace skill` prints a short decision guide on stdout (`--format snippet` drops the YAML header). It does not read a workspace and it does not write a file.

## Install

```bash
go install github.com/tracer-mohist/agent-cairn/cmd/agents-workspace@latest
# or from this repo:
make build   # → bin/agents-workspace
# or:
go build -o agents-workspace ./cmd/agents-workspace
```

Requires Go 1.27+ (see `go.mod` toolchain).

Release binaries on GitHub Releases include `SHA256SUMS` and Sigstore build
attestations. After downloading an asset:

```bash
gh attestation verify ./agents-workspace_1.0.1_linux_amd64 \
  --repo tracer-mohist/agent-cairn
sha256sum -c SHA256SUMS --ignore-missing
```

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
workspace/                 # NOT required to be a git root
├── .layout/               # config, patterns, locks, transactions
├── AGENTS.md
├── shared/
├── projects/              # authoritative project trees (native layout; optional own repos)
├── inbox/
├── work/<task-id>/        # active tasks
└── archive/<task-id>/
```

Each task agent gets isolated `scratch/` and `artifacts/`. Promote publishes from `artifacts/` to `output/`, `shared/`, or `projects/` without silent overwrite — filesystem publish, not a Git merge.

## Design docs

- [Architecture](docs/architecture.md)
- [CLI](docs/cli.md)
- [Metadata](docs/metadata.md)
- [Patterns](docs/patterns.md)
- [Limitations](docs/limitations.md)
- [Development](docs/development.md) (SemVer / release policy)
- [Contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)
- [Changelog](CHANGELOG.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)

## Development

Project engineering (format, lint, test, build, release) uses a single Makefile entry. See [docs/development.md](docs/development.md).

```bash
make verify      # fmt-check + lint + test + build
make verify-ci   # verify + race
make hooks-install   # optional local hooks → Make
```

Do not use `--no-verify` or skip lint to force green; fix source or tests.

## License

[MIT](LICENSE) © 2026 Tracer Mohist contributors. Keep limitations in mind for production threat modeling.
