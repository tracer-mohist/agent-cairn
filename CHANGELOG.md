# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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

- **First SemVer tag is pending.** `internal/cli.Version` currently reports
  `1.0.0` for the CLI binary string, but no annotated `v*` tag has been
  published yet. Do not invent prior release sections here. When the first tag
  is cut (see release workflow in `.github/workflows/release.yml`), move
  relevant Unreleased items into a dated section for that tag and keep this
  file honest.

[Unreleased]: https://github.com/tracer-mohist/agent-cairn/compare/HEAD...HEAD
