# Security Policy

## Supported versions

This project is under active development. Security fixes are applied on the
default branch (`main`). Once annotated SemVer tags exist, only the latest
released `vMAJOR.MINOR.PATCH` line is considered supported unless a note in
[CHANGELOG.md](CHANGELOG.md) says otherwise.

Published releases start at `v1.0.0`. Prefer the latest tagged release for
binaries; security fixes land on `main` and ship in the next patch tag.

## Reporting a vulnerability

Please **do not** open a public issue for security reports.

Prefer one of these private channels:

1. **GitHub Security Advisories** — open a private advisory on
   [tracer-mohist/agent-cairn](https://github.com/tracer-mohist/agent-cairn/security/advisories/new)
   (repository **Security** tab → Advisories → New draft security advisory), or
2. Contact the repository owner
   ([@tracer-mohist](https://github.com/tracer-mohist)) via a private GitHub
   message with enough detail to reproduce the issue.

Include:

- Affected commit SHA or approximate date on `main`
- Impact and attack scenario (what an attacker can do)
- Steps to reproduce, or a minimal proof of concept when safe
- Any suggested fix

## Response expectations

- We will acknowledge receipt when we can (best effort; no SLA yet).
- We will confirm whether the report is in scope and track a fix on `main`.
- Please give maintainers reasonable time to ship a fix before public
  disclosure.

## Non-security work

Ordinary Feature, Bug, and Maintenance propositions belong in
[GitHub Issues](https://github.com/tracer-mohist/agent-cairn/issues) using the
provided templates. See [CONTRIBUTING.md](CONTRIBUTING.md).
