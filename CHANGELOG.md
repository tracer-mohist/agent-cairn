# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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

[Unreleased]: https://github.com/tracer-mohist/agent-cairn/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/tracer-mohist/agent-cairn/releases/tag/v1.0.0
