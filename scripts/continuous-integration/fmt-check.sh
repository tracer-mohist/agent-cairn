#!/usr/bin/env bash
# Fail if any Go source needs gofmt.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "${SCRIPT_DIR}/lib.sh"
cd "$(ci_repo_root)"

unformatted="$(ci_go_sources -exec gofmt -l {} +)"
if [ -n "${unformatted}" ]; then
	echo "gofmt needed on:"
	echo "${unformatted}"
	exit 1
fi
