# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Pin `toolchain go1.27.5` in `go.mod` so CI and local builds use the patched
  Go 1.27 toolchain.

### Security

- Rebuild on Go toolchain `go1.27.5` so reachable standard-library advisories
  `GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, and `GO-2026-7038` are
  cleared (`govulncheck ./...`).

### Added

- `agents-workspace skill` prints a static decision guide on stdout
  (`--format skill|snippet`). `--json` returns `version`, `schema_version`,
  `format`, and `content` in `data`. The command does not read a workspace
  or write a file.
- New `AGENTS.md` files from `init` and the workspace pattern point at
  `agents-workspace skill`.
- Dependabot for `gomod` and `github-actions` (weekly).
- Scheduled / path-triggered `govulncheck` workflow and `make govulncheck`
  (pinned via Go `tool` in `go.mod`).
- Release build provenance attestations; release job split into read-only
  build and least-privilege publish; refuse tags not reachable from `main`.

### Changed

- GitHub collaboration model: Issue = proposition (Feature / Bug / Maintenance
  templates only), Pull Request = independently reviewable change unit, Commit =
  atomic logical step. SemVer stays based on delivered compatibility impact, not
  Issue type. See `CONTRIBUTING.md` and `docs/development.md`.
- CI/CD workflows: explicit read permissions, concurrency, job timeouts,
  `persist-credentials: false`, and actions pinned to full commit SHAs.

## [1.0.1] - 2026-12-06

### Changed

- Build and develop against Go **1.27** (`go 1.27.0` / `toolchain go1.27.4` in
  `go.mod`). CI and release install Go via `go-version-file: go.mod`.
- Pin `golangci-lint` **v2.15.0** (`github.com/golangci/golangci-lint/v2`) and
  migrate `.golangci.yml` to the v2 schema (`default: none` + curated enable).
- Bump direct modules: `pelletier/go-toml/v2` to v2.4.3, `golang.org/x/sys` to
  v0.50.0.
- `internal/cli.Version` is `1.0.1`, matching tag `v1.0.1`.

### Security

- Rebuild on a supported Go toolchain so reachable Go standard-library
  advisories reported against go1.22.x are cleared (`govulncheck ./...` clean
  on go1.27.4). See issue #16.

### Fixed

- `SECURITY.md` supported-versions text now reflects that SemVer tags exist
  (starting at `v1.0.0`).

## [1.0.0] - 2026-12-06

### Fixed

- Module path is now `github.com/tracer-mohist/agent-cairn` so
  `go install github.com/tracer-mohist/agent-cairn/cmd/agents-workspace@latest`
  works. Internal imports and the README Install section match.

### Added

- MIT license (`LICENSE`) and GitHub community health files (Code of Conduct,
  Contributing, Security policy, issue and pull request templates).
- This changelog. SemVer / release policy is documented in
  `docs/development.md` and `CONTRIBUTING.md`.

### Notes

- First SemVer release. `internal/cli.Version` is `1.0.0`, matching tag
  `v1.0.0`. Earlier product history predates Keep a Changelog tracking and is
  not backfilled here.

[Unreleased]: https://github.com/tracer-mohist/agent-cairn/compare/v1.0.1...HEAD
[1.0.1]: https://github.com/tracer-mohist/agent-cairn/releases/tag/v1.0.1
[1.0.0]: https://github.com/tracer-mohist/agent-cairn/releases/tag/v1.0.0
