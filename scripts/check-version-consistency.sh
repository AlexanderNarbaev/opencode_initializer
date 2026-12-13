#!/usr/bin/env bash
# check-version-consistency.sh — one canonical version, enforced everywhere.
#
# The list of the places that carry the version lives in one file:
# src/data/version-sources.json. The check reads it, and the program
# that raises the version reads it too, so neither of them can forget a
# place — the list used to live twice, and the two copies drifted apart.
#
# The check of the places is the program of the list:
#   python3 scripts/version-tool.py check
#
# The claims that the prose of the documents makes about the version of
# the project are checked here: a document that says "Canonical version:
# v15.0.0" while the project is on v16.1.0 sends the reader looking for
# a release that is not the current one.
#
# Exit 0 when aligned, 1 on any drift (prints a per-file table).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

# The places that carry the version are checked by the program of the
# list, and the list is the one file.
python3 scripts/version-tool.py check || exit 1

V="$(python3 scripts/version-tool.py show)"
FAIL=0

parse() { # <file> <sed-expr>
  sed -nE "$2" "$1" 2>/dev/null | head -1 | sed -E 's/^v//'
}
