# Development

Engineering quality for **this repository** (building `agents-workspace`).  
This is **not** a product feature of managed Workspace roots. See [Git boundary](architecture.md#git-boundary-and-versioned-content).

## Philosophy

1. **Correctness** — tests and race checks catch real failures
2. **Maintainability** — one entrypoint (`Makefile`), scripts under `scripts/continuous-integration` and `scripts/continuous-delivery`, pinned tools
3. **Consistency** — same rules for Agent, human, and CI
4. **Reproducibility** — pinned versions; no `@latest` for gates
5. **Simplicity** — `gofmt` + curated pinned `golangci-lint` (explicit enable whitelist in `.golangci.yml`, not dump-all defaults); Uber Go Style Guide as strictness reference

Automation owns deterministic work (format, lint, test invocation). When a gate fails, fix **source or tests** — do not use `--no-verify`, skip lint, or weaken CI to go green. Prefer fixing code over suppressions; `//nolint:<linter>` only on the smallest scope with an English reason.

## Prerequisites

- Go **1.22.x** (matches `go.mod`)
- Make
- Git

## One command

```bash
make             # list targets (same as make help)
make verify      # local full gate: fmt-check + lint + test + build
make verify-ci   # CI gate: verify + test-race
```

| Target | What it does |
|--------|----------------|
| `make fmt` | `gofmt -w` on all `.go` |
| `make fmt-check` | Fail if any file needs format |
| `make lint` | pinned `golangci-lint run` (curated whitelist: govet, staticcheck, errcheck, revive subset, depguard, …) |
| `make test` | `go test ./...` |
| `make test-race` | `go test -race ./...` |
| `make build` | `bin/agents-workspace` |
| `make release-build` | Cross-compile into `dist/` + `SHA256SUMS` |
| `make hooks-install` | `git config core.hooksPath .githooks` |
| `make hooks-uninstall` | Unset hooks path |

## Tool pins

- Go: `1.22` in `go.mod`; CI uses `1.22.x`
- `golangci-lint`: exact module version via [`tools.go`](../tools.go) and `go.mod` (never `@latest` in Make/CI). Config: [`.golangci.yml`](../.golangci.yml) with `disable-all` + curated `enable` (no wrapcheck / gosec-as-gate / dump-all).

Add or bump tools only through `tools.go` + `go get` / `go mod tidy`.

## Git hooks (optional)

```bash
make hooks-install
```

| Hook | Runs |
|------|------|
| `pre-commit` | `make fmt-check lint test` |
| `pre-push` | `make verify` |

Hooks call Make only (no duplicated rules). They are convenience; **CI is the authoritative gate** even if hooks are skipped. `--no-verify` is not an accepted workflow for this project.

## Scripts layout

Complex gate and release logic lives in shell scripts (each starts with `set -euo pipefail`). Make targets and GitHub Actions workflows only call these scripts — they do not embed multi-step shell inline.

| Directory | Role |
|-----------|------|
| `scripts/continuous-integration/` | `fmt`, `fmt-check`, `lint`, `test`, `test-race`, `build`, `verify`, `verify-ci`, Windows CRLF hygiene |
| `scripts/continuous-delivery/` | `release-build` (cross-compile + `SHA256SUMS`) |

`scripts/file-history/` is a separate engineering utility (see below), not a CI gate.

## CI / CD

- **CI** (`.github/workflows/ci.yml`): on push/PR to `main` — Linux `make verify-ci`; Windows runs `scripts/continuous-integration/windows-crlf-hygiene.sh` then `fmt-check` + `lint` + `test` + `build`
- **CD** (`.github/workflows/release.yml`): on annotated tag `v*` — `verify-ci` then `release-build`, upload `dist/` artifacts

Do **not** create release tags from routine development agents. Version string: update `internal/cli.Version` in the same change set that cuts a release tag.

## Versioning and releases

This project uses [Semantic Versioning](https://semver.org/) with annotated Git tags of the form `vMAJOR.MINOR.PATCH`.

| Rule | Detail |
|------|--------|
| Tags | Push an annotated `v*` tag on a commit that already passed CI on `main`. That triggers `.github/workflows/release.yml` (`make verify-ci` then `make release-build VERSION=<tag>` via `scripts/continuous-delivery/`). |
| Changelog | Record user-visible changes in [CHANGELOG.md](../CHANGELOG.md) ([Keep a Changelog](https://keepachangelog.com/en/1.1.0/)). Move items from **Unreleased** into a dated section when cutting a tag. |
| CLI string | Keep `internal/cli.Version` aligned with the tag you are cutting (without inventing prior tags). |
| First tag | **Pending.** Until the first annotated tag exists, do not fabricate release history in the changelog. Cutting the first `v*` tag is a deliberate maintainer follow-up after community/license files land; `release.yml` is already ready. |
| Commits | New commits follow Conventional Commits; see [CONTRIBUTING.md](../CONTRIBUTING.md). |

## Troubleshooting

| Failure | Action |
|---------|--------|
| `fmt-check` | Run `make fmt`, commit |
| `make lint` / golangci | Fix the reported code; single-line `//nolint:<name>` only with a reason; do not widen excludes to go green |
| Tests | Fix code or tests; do not delete failing coverage to go green |
| `schema_too_new` / migrate | See [limitations](limitations.md); v1 has no historical migrator |
| Race flake | Re-run; if persistent, fix the data race — do not drop `test-race` from CI |

## Development utilities

### `scripts/file-history`

Read-only engineering helper (not part of the `agents-workspace` product binary). Reconstructs a file’s Git history as a typed relationship graph. On GitHub remotes it can attach linked PRs/Issues via the REST API (`GITHUB_TOKEN` / `GH_TOKEN` optional for higher rate limits). Use `--git-only` to skip forge lookup. Origin remotes stay explicitly unavailable (no fake success; Issues unsupported per T2).

```bash
go run ./scripts/file-history --git-only <PATH>
go run ./scripts/file-history --json <PATH>
go test ./scripts/file-history/...
```

Public contracts live in `scripts/file-history/types.go` (`schema_version`, nodes, edges, evidence, completeness). Do not invent in-repo ADR/decision logs for this tool.

## Layout reminder

Product workspace layout (`work/`, `inbox/`, `.layout/locks`, …) is managed by the CLI at runtime. Engineering files (`Makefile`, `.githooks`, workflows, `scripts/continuous-integration`, `scripts/continuous-delivery`) belong only to **this** git repository.
