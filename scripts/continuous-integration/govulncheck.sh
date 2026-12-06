#!/usr/bin/env bash
# Run pinned govulncheck (Go tool pin in go.mod — never @latest).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "${SCRIPT_DIR}/lib.sh"
cd "$(ci_repo_root)"

GO="${GO:-go}"
"${GO}" tool govulncheck ./...
