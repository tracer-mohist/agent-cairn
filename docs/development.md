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

- Go **1.27.x** (matches `go.mod` / `toolchain`)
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
| `make govulncheck` | Pinned `govulncheck ./...` |
| `make hooks-install` | `git config core.hooksPath .githooks` |
| `make hooks-uninstall` | Unset hooks path |

## Tool pins

- Go: `go 1.27.0` / `toolchain go1.27.4` in `go.mod`; CI and release use `go-version-file: go.mod`
- `golangci-lint` v2: exact module version via [`tools.go`](../tools.go) and `go.mod` (never `@latest` in Make/CI). Config: [`.golangci.yml`](../.golangci.yml) with `default: none` + curated `enable` (no wrapcheck / gosec-as-gate / dump-all).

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
| `scripts/continuous-integration/` | `fmt`, `fmt-check`, `lint`, `test`, `test-race`, `build`, `verify`, `verify-ci`, `govulncheck`, Windows CRLF hygiene |
| `scripts/continuous-delivery/` | `release-build` (cross-compile + `SHA256SUMS`), `require-tag-on-main` |

`scripts/file-history/` is a separate engineering utility (see below), not a CI gate.

## CI / CD

- **CI** (`.github/workflows/ci.yml`): on push/PR to `main` — Linux `make verify-ci`; Windows runs `scripts/continuous-integration/windows-crlf-hygiene.sh` then `fmt-check` + `lint` + `test` + `build`. Explicit `permissions: contents: read`, concurrency cancel-in-progress, job timeouts, and `persist-credentials: false` on checkout. Actions are pinned to full commit SHAs.
- **govulncheck** (`.github/workflows/govulncheck.yml`) (issue #20): weekly schedule + path filters; runs `make govulncheck` (pinned `golang.org/x/vuln` via the `tool` directive in `go.mod`).
- **CD** (`.github/workflows/release.yml`): on annotated tag `v*` — read-only `build` job (`require-tag-on-main`, `verify-ci`, `release-build`, upload `dist/` artifact), then least-privilege `publish` job (attestations + GitHub Release). Write permissions are only on `publish`.

Do **not** create release tags from routine development agents. Version string: update `internal/cli.Version` in the same change set that cuts a release tag.

### Repository settings (maintainers)

These are forge settings (not enforced by files in this tree) and need a token
with repository administration rights. They are applied as follows:

- **Branch ruleset `main`** (targets the default branch, enforcement `active`):
  - `deletion` and `non_fast_forward`: `main` cannot be deleted or force-pushed.
  - `pull_request`: changes reach `main` only through a pull request. Required
    approving reviews are `0` because the project has a single maintainer, who
    cannot approve their own PR; merge methods are not restricted (squash is the
    preferred method, see [CONTRIBUTING.md](../CONTRIBUTING.md#pull-requests)).
  - `required_status_checks`: `verify-ci (linux)` and `verify (windows)`, bound
    to the GitHub Actions app so another status source cannot satisfy them.
    "Require branches to be up to date" is off so several Dependabot PRs can
    merge without rebasing each other.
  - Bypass: the repository **admin** role, mode `always`, so the owner can push
    directly in an emergency. Everyone else, including agent tokens without admin
    rights, is bound by the rules.
- `govulncheck` is intentionally **not** a required check: advisories are published
  independently of any PR and would block unrelated merges. It runs weekly
  (`govulncheck.yml`) and Dependabot alerts cover the same ground.
- **No `v*` tag ruleset.** With a single maintainer it adds little; revisit if
  more people get write access.
- **Code security**: Dependabot alerts and Dependabot security updates are
  enabled. Version-update PRs are configured in `.github/dependabot.yml`.
- Optionally require Actions to be pinned to full-length commit SHAs (workflows
  in this repo already pin SHAs).

## Collaboration (Issues / PRs / commits)

Engineering collaboration responsibilities are defined in
[CONTRIBUTING.md](../CONTRIBUTING.md#collaboration-model):

- **Issue** — proposition (problem space, expected state, acceptance criteria)
- **Pull Request** — independently reviewable change unit
- **Commit** — atomic logical step (Conventional Commits message style)

Issue templates are Feature / Bug / Maintenance only. They classify the
proposition; they do **not** choose the SemVer bump. Same rules for humans and
agents. Do not add parallel ADR / decision-log files in this repository.

## Versioning and releases

This project uses [Semantic Versioning](https://semver.org/) with annotated Git tags of the form `vMAJOR.MINOR.PATCH`.

Choose `MAJOR` / `MINOR` / `PATCH` from the **compatibility impact of what was
delivered** on `main` (breaking public CLI/API contracts → major; backward-compatible
capability → minor; backward-compatible fix or non-breaking maintenance → patch).
Do **not** map Issue template choice (Feature / Bug / Maintenance) or triage
labels onto SemVer. Conventional Commit types on individual commits help
reviewers; the release bump is still judged at tag time from aggregate impact.

| Rule | Detail |
|------|--------|
| Tags | Push an annotated `v*` tag on a commit that already passed CI on `main`. That triggers `.github/workflows/release.yml` (tag must be reachable from `origin/main`; then `make release-build VERSION=<tag>`). |
| Changelog | Record user-visible changes in [CHANGELOG.md](../CHANGELOG.md) ([Keep a Changelog](https://keepachangelog.com/en/1.1.0/)). Move items from **Unreleased** into a dated section when cutting a tag. |
| CLI string | Keep `internal/cli.Version` aligned with the tag you are cutting (without inventing prior tags). |
| First tag | **Done:** `v1.0.0` (2026-12-06). Do not fabricate prior release sections; later cuts move Unreleased items into a dated section for that tag. |
| Commits | New commits follow Conventional Commits; see [CONTRIBUTING.md](../CONTRIBUTING.md). |
| Issues | Feature / Bug / Maintenance classify propositions only; not a version oracle. |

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

