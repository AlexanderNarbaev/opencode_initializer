#!/usr/bin/env bash
# scripts/release-notes.sh — the notes of the release.
#
# The notes of the release are the part of the changelog that is not
# released yet: the section that is called "Unreleased" is what the
# next release carries.
#
# The notes are written by a person, in the words of the project, and
# the program of the release does not write them: the program knows
# which commits were made, and it does not know why they were made.
#
# Usage: bash scripts/release-notes.sh [--out FILE]
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

CHANGELOG="${CHANGELOG:-CHANGELOG.md}"
OUTPUT=""

while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUTPUT="${2:-}"; shift 2 ;;
    *) shift ;;
  esac
done

if [ ! -f "$CHANGELOG" ]; then
  echo "release-notes: the changelog is not there: $CHANGELOG" >&2
  exit 1
fi

# The section that is not released yet.
#
# The section is read with the program of the lines and not with a
# pipeline into "head": a pipeline into "head" ends the reader as soon
# as the reader has what it wants, and the writer is killed by SIGPIPE
# for it — and with "pipefail" that becomes the status of the whole
# command.
notes="$(awk '
  /^## \[Unreleased\]/ { inside = 1; next }
  inside && /^## / { inside = 0 }
  inside { print }
' "$CHANGELOG")"

# The heading of the notes is the version of the release.
version="$(python3 scripts/version-tool.py show 2>/dev/null || echo '')"
header="## ${version}"
if [ -n "$version" ]; then
  notes="${header}
$(printf '%s\n' "$notes" | sed '/./,$!d')"
fi

if [ -n "$OUTPUT" ]; then
  printf '%s\n' "$notes" > "$OUTPUT"
  echo "release-notes: the notes are written to $OUTPUT"
else
  printf '%s\n' "$notes"
fi
