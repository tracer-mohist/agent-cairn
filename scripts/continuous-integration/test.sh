#!/usr/bin/env bash
# Run the unit test suite.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "${SCRIPT_DIR}/lib.sh"
cd "$(ci_repo_root)"

GO="${GO:-go}"
"${GO}" test ./...
