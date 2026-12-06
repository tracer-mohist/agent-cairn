#!/usr/bin/env bash
# Windows runner hygiene: disable CRLF conversion and re-materialize LF working tree.
# Windows GitHub runners default core.autocrlf=true; that turns LF blobs into CRLF
# working trees and makes gofmt -l report every .go file as dirty.
# Call after actions/checkout so this script is present in the tree.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
source "${SCRIPT_DIR}/lib.sh"
cd "$(ci_repo_root)"

git config --global core.autocrlf false
git config --global core.eol lf
# Re-checkout so working tree matches .gitattributes (eol=lf) under the new config.
git reset --hard HEAD
