#!/usr/bin/env bash
# Build the agents-workspace binary into bin/.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "${SCRIPT_DIR}/lib.sh"
cd "$(ci_repo_root)"

GO="${GO:-go}"
BIN_DIR="${BIN_DIR:-bin}"
BINARY="${BINARY:-agents-workspace}"
MODULE="${MODULE:-./cmd/agents-workspace}"

mkdir -p "${BIN_DIR}"
"${GO}" build -o "${BIN_DIR}/${BINARY}" "${MODULE}"
