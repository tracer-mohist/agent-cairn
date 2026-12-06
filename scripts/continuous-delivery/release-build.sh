#!/usr/bin/env bash
# Cross-compile release artifacts into dist/ and write SHA256SUMS.
# Version: VERSION env, or first arg, or git describe / "dev".
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
cd "${ROOT}"

GO="${GO:-go}"
DIST_DIR="${DIST_DIR:-dist}"
BINARY="${BINARY:-agents-workspace}"
MODULE="${MODULE:-./cmd/agents-workspace}"

if [ -n "${1:-}" ]; then
	VERSION="$1"
elif [ -z "${VERSION:-}" ]; then
	VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
fi

ver="${VERSION}"
ver="${ver#v}"

mkdir -p "${DIST_DIR}"

for spec in \
	"linux amd64" \
	"darwin amd64" \
	"darwin arm64" \
	"windows amd64"; do
	# shellcheck disable=SC2086
	set -- ${spec}
	os="$1"
	arch="$2"
	ext=""
	if [ "${os}" = "windows" ]; then
		ext=".exe"
	fi
	out="${DIST_DIR}/${BINARY}_${ver}_${os}_${arch}${ext}"
	echo "building ${out}"
	GOOS="${os}" GOARCH="${arch}" CGO_ENABLED=0 \
		"${GO}" build -trimpath -ldflags="-s -w" -o "${out}" "${MODULE}"
done

(
	cd "${DIST_DIR}"
	sha256sum "${BINARY}_${ver}_"* >SHA256SUMS
)
echo "artifacts in ${DIST_DIR}/"
cat "${DIST_DIR}/SHA256SUMS"
