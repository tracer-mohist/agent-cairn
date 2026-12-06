#!/usr/bin/env bash
# Local full gate: fmt-check + lint + test + build.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

"${SCRIPT_DIR}/fmt-check.sh"
"${SCRIPT_DIR}/lint.sh"
"${SCRIPT_DIR}/test.sh"
"${SCRIPT_DIR}/build.sh"
echo "verify OK"
