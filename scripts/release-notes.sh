#!/usr/bin/env bash
# scripts/release-notes.sh — the notes of the release.
#
# Read the section named by the exact package version. Avoid concatenating
# older Unreleased headings from the imported historical changelog.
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

version="$(python3 scripts/version-tool.py show)"
notes="$(awk -v heading="[${version}]" '
  $1 == "##" && $2 == heading { inside = 1; next }
  inside && /^## / { exit }
  inside { print }
' "$CHANGELOG")"
if [ -z "$notes" ]; then
  echo "Missing release notes for $version" >&2
  exit 1
fi
notes="## ${version}
$notes"

if [ -n "$OUTPUT" ]; then
  printf '%s\n' "$notes" > "$OUTPUT"
  echo "release-notes: the notes are written to $OUTPUT"
else
  printf '%s\n' "$notes"
fi
