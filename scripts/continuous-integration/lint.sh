#!/usr/bin/env bash
# Run pinned golangci-lint (version from go.mod / tools.go — never @latest).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "${SCRIPT_DIR}/lib.sh"
cd "$(ci_repo_root)"

GO="${GO:-go}"
GOLANGCI_LINT_PKG="${GOLANGCI_LINT_PKG:-github.com/golangci/golangci-lint/v2/cmd/golangci-lint}"

"${GO}" run "${GOLANGCI_LINT_PKG}" run ./...
