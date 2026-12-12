#!/usr/bin/env bash
# check-tool-versions.sh — the versions of the tools are in one place.
#
# The versions of the tools were named in three places: the ordinary
# installation, the bundle and the workflows of the project. They
# drifted apart, and the machine ended up with the version that the
# least important of the three had - so the configuration that this
# project writes, the shape of the configuration of the version of
# OpenCode that is installed, was not read by the version of OpenCode
# that was installed.
#
# The registry is the one place now. This gate checks that nothing
# names a version of a tool beside it.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
REGISTRY="$PROJECT_DIR/src/data/tool-versions.json"

FAIL=0
note() { printf '  %s\n' "$1"; }
fail() { printf 'tool-versions: %s\n' "$1" >&2; FAIL=$((FAIL + 1)); }

echo "tool-versions: checking the registry of the tools"

[ -f "$REGISTRY" ] || { fail "the registry of the tools is missing"; exit 1; }

# ── The registry is valid and holds what it must hold ─────────────────────
if ! python3 -c "
import json, sys
with open('$REGISTRY') as handle:
    data = json.load(handle)
tools = data.get('tools') or {}
required = ('opencode', 'node', 'python', 'uv', 'bun')
missing = [name for name in required if not (tools.get(name) or {}).get('version')]
if missing:
    print('missing:', ', '.join(missing), file=sys.stderr)
    sys.exit(1)
" 2>/dev/null; then
  fail "the registry does not hold every tool"
  exit 1
fi
note "the registry holds every tool"

# ── The registry is the only place a version is named ──────────────────────
#
# The code may not name a version of a tool beside the registry: the
# registry is the one place, and a second place is a second answer.
#
# The registry itself, the workflows of the project and the
# documentation are allowed to name it: the workflows are a consumer
# of the registry, and the documentation tells the reader what is
# installed.
declare -a ALLOWED=(
  "$REGISTRY"
  "$PROJECT_DIR/src/data/platform-manifest.json"
  "$PROJECT_DIR/.github"
  "$PROJECT_DIR/docs"
  "$PROJECT_DIR/CHANGELOG.md"
  "$PROJECT_DIR/README.md"
  "$PROJECT_DIR/README.ru.md"
  "$PROJECT_DIR/AGENTS.md"
)

# The versions that are named in the registry, as a pattern.
declare -a PATTERNS=()
while IFS= read -r _pattern; do
  [ -n "$_pattern" ] && PATTERNS+=("$_pattern")
done < <(python3 -c "
import json
with open('$REGISTRY') as handle:
    data = json.load(handle)
for name, entry in (data.get('tools') or {}).items():
    version = (entry or {}).get('version')
    if version:
        print(version)
" 2>/dev/null)

violations=0
while IFS= read -r file; do
  [ -n "$file" ] || continue

  allowed=0
  for skip in "${ALLOWED[@]}"; do
    case "$file" in
      "$skip"*) allowed=1; break ;;
    esac
  done
  [ "$allowed" = "1" ] && continue

  # The registry of the plugins and the versions of the project are
  # not the versions of the tools.
  for pattern in "${PATTERNS[@]}"; do
    if grep -qE "(^|[^0-9.])${pattern//./\\.}([^0-9]|$)" "$file" 2>/dev/null; then
      # The version is named in a comment or a string of the code: the
      # gate says where, so the name can be moved to the registry.
      if grep -qE "^[^#]*[^0-9.]${pattern//./\\.}[^0-9]" "$file" 2>/dev/null; then
        fail "$file names the version $pattern beside the registry"
        violations=$((violations + 1))
      fi
    fi
  done
done < <(find "$PROJECT_DIR/src" "$PROJECT_DIR/scripts" "$PROJECT_DIR/tests" \
             -type f \( -name '*.sh' -o -name '*.py' -o -name '*.go' \) 2>/dev/null | sort)

if [ "$violations" -eq 0 ]; then
  note "no file names a version of a tool beside the registry"
fi

# ── The version of the tools is the one the code reads ────────────────────
#
# The code reads the registry, and the registry is read by the code.
if grep -q 'tool-versions.json' "$PROJECT_DIR/src/lib/00-core.sh" 2>/dev/null; then
  note "the ordinary installation reads the registry"
else
  fail "the ordinary installation does not read the registry"
fi

if grep -q 'tool-versions.json' "$PROJECT_DIR/src/lib/46-offline-bundle.sh" 2>/dev/null; then
  note "the bundle reads the registry"
else
  fail "the bundle does not read the registry"
fi

if [ "$FAIL" -eq 0 ]; then
  echo "tool-versions: OK"
  exit 0
fi

echo "tool-versions: FAIL ($FAIL problem(s))" >&2
exit 1
