#!/usr/bin/env bash
# CI gate: verify + test-race.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

"${SCRIPT_DIR}/verify.sh"
"${SCRIPT_DIR}/test-race.sh"
echo "verify-ci OK"
