#!/usr/bin/env bash
# Fail unless the current commit is reachable from origin/main.
# Used by the release workflow so only tags on main produce releases.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
cd "${ROOT}"

git fetch --no-tags origin main
if ! git merge-base --is-ancestor HEAD origin/main; then
	echo "refusing release: $(git rev-parse --short HEAD) is not reachable from origin/main" >&2
	exit 1
fi
echo "ok: $(git rev-parse --short HEAD) is on origin/main"
