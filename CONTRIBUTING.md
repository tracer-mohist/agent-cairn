# Contributing

Thanks for helping improve **agents-workspace** (this repository:
`tracer-mohist/agent-cairn`).

By participating, you agree to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).

Humans and agents follow the same collaboration model.

## Collaboration model

Three levels of responsibility stay distinct. Do not conflate them.

| Level | Responsibility |
|-------|----------------|
| **Issue** | Engineering **proposition**: problem or condition, expected state, verifiable acceptance criteria. Problem space only; do not lock the implementation. |
| **Pull Request** | Independently reviewable **change unit**: objective, scope, plan, actual modifications, verification evidence. May contain multiple commits. Need not resolve an entire Issue. |
| **Commit** | Atomic **logical step** inside a change unit. Message style is Conventional Commits (below). |

Operational rules:

- One Issue does **not** require exactly one PR; one PR does **not** require exactly one commit.
- Link Issues from PRs for context. Use `Closes` / `Fixes` only when that PR fully meets the Issue’s acceptance criteria.
- Issue type (**Feature** / **Bug** / **Maintenance**) classifies the proposition. It is **not** a SemVer signal.
- SemVer (`MAJOR.MINOR.PATCH`) follows the **compatibility impact of the delivered change** when cutting a release — see [docs/development.md](docs/development.md#versioning-and-releases).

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

## Issues

Use exactly these templates under `.github/ISSUE_TEMPLATE/`:

- **Feature** — new capability or behavior proposition
- **Bug** — incorrect behavior relative to an expected state
- **Maintenance** — upkeep, chore, or non-functional condition

Blank issues are disabled; pick a template. Security vulnerabilities: see
[SECURITY.md](SECURITY.md) (private report only).

Keep observations, expectations, assumptions, and interpretations distinguishable.
Preserve the solution space for investigation and implementation in PRs.

## Pull requests

1. Branch from up-to-date `main`.
2. Keep a coherent, independently reviewable scope; large work may be several PRs.
3. Match existing Makefile / `scripts/` layout (do not embed complex logic in
   workflows or the Makefile).
4. Run `make verify-ci` before opening the PR.
5. Fill out [.github/PULL_REQUEST_TEMPLATE.md](.github/PULL_REQUEST_TEMPLATE.md).
6. Link related Issues; close an Issue only when its acceptance criteria are met.

Maintainers prefer **squash merge** onto `main`. Squash preserves the change unit
on `main`; individual commits remain the step history on the PR branch.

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

Commit `type` describes the **step**. Release version bumps still follow
delivered compatibility impact at tag time — not the Issue template that motivated
the work.

### Optional local enforcement

There is no required commitlint install in CI yet. Contributors who want a
local check can install a Conventional Commits hook of their choice, or rely on
`make hooks-install` for format/lint/test gates and review commit messages in
the PR.

## Changelog and versioning

- User-visible changes belong in [CHANGELOG.md](CHANGELOG.md)
  ([Keep a Changelog](https://keepachangelog.com/en/1.1.0/)).
- Releases use [Semantic Versioning](https://semver.org/) tags
  `vMAJOR.MINOR.PATCH`. Policy detail:
  [docs/development.md](docs/development.md#versioning-and-releases).
- Do **not** derive `MAJOR` / `MINOR` / `PATCH` from Feature / Bug / Maintenance
  Issue labels or template choice.

Do not invent release history. Record user-visible work under **Unreleased**,
then move those items into a dated section when cutting a tag.

## License

Contributions are licensed under the [MIT License](LICENSE).
