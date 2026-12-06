# Shared helpers for continuous-integration scripts.
# Sourced only — not executed directly.

# Resolve repo root from the calling script under scripts/continuous-integration/.
ci_repo_root() {
	local caller_dir
	caller_dir="$(cd "$(dirname "${BASH_SOURCE[1]}")" && pwd)"
	cd "${caller_dir}/../.." && pwd
}

# List project Go sources; extra find args (e.g. -exec) are appended.
ci_go_sources() {
	find . -name '*.go' \
		-not -path './.git/*' \
		-not -path './bin/*' \
		-not -path './dist/*' \
		"$@"
}
