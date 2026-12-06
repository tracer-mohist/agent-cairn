#!/usr/bin/env bash
# Write gofmt across all project Go sources.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "${SCRIPT_DIR}/lib.sh"
cd "$(ci_repo_root)"

ci_go_sources -exec gofmt -w {} +
