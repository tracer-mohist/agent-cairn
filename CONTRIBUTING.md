# Contributing

Thanks for helping improve **agents-workspace** (this repository:
`tracer-mohist/agent-cairn`).

By participating, you agree to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Development setup

Prerequisites and the single Make entrypoint are documented in
[docs/development.md](docs/development.md).

```bash
make verify      # fmt-check + lint + test + build
make verify-ci   # CI gate: verify + test-race
```

Do not use `--no-verify`, skip lint, or weaken CI to go green. Fix source or
tests instead.

Optional local hooks (call Make only):

```bash
make hooks-install
```

## Commit messages (Conventional Commits)

New commits **must** follow
[Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/)
`1.0.0`:

```text
<type>[optional scope]: <description>

[optional body]

[optional footer(s)]
```

Common types: `feat`, `fix`, `docs`, `chore`, `refactor`, `test`, `ci`,
`build`, `perf`, `style`.

Examples:

```text
feat(cli): add JSON output for task list
fix(lock): re-read lock before promote
docs: clarify Git boundary in architecture
```

Breaking changes: add `!` after the type/scope (for example `feat(api)!: …`)
and/or a `BREAKING CHANGE:` footer. Past history is **not** rewritten; only new
commits need to follow this format.

### Optional local enforcement

There is no required commitlint install in CI yet. Contributors who want a
local check can install a Conventional Commits hook of their choice, or rely on
`make hooks-install` for format/lint/test gates and review commit messages in
the PR.

## Pull requests

1. Branch from up-to-date `main`.
2. Keep the change focused; match existing Makefile / `scripts/` layout (do not
   embed complex logic in workflows or the Makefile).
3. Run `make verify-ci` before opening the PR.
4. Fill out [.github/PULL_REQUEST_TEMPLATE.md](.github/PULL_REQUEST_TEMPLATE.md).
5. Link related issues when applicable.

Maintainers prefer **squash merge** onto `main`.

## Issues

Use the issue templates under `.github/ISSUE_TEMPLATE/`:

- Bug report
- Feature request

Security vulnerabilities: see [SECURITY.md](SECURITY.md) (private report only).

## Changelog and versioning

- User-visible changes belong in [CHANGELOG.md](CHANGELOG.md)
  ([Keep a Changelog](https://keepachangelog.com/en/1.1.0/)).
- Releases use [Semantic Versioning](https://semver.org/) tags
  `vMAJOR.MINOR.PATCH`. Policy detail:
  [docs/development.md](docs/development.md#versioning-and-releases).

Do not invent release history. Record user-visible work under **Unreleased**,
then move those items into a dated section when cutting a tag.

## License

Contributions are licensed under the [MIT License](LICENSE).
