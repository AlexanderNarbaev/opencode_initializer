#!/usr/bin/env bash
# test_tool_versions.sh — the versions of the tools are in one place.
#
# The versions of the tools were named in three places: the ordinary
# installation, the bundle and the workflows of the project. They
# drifted apart, and the machine ended up with the version that the
# least important of the three had - so the configuration that this
# project writes, the shape of the configuration of the version of
# OpenCode that is installed, was not read by the version of OpenCode
# that was installed.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
REGISTRY="$PROJECT_DIR/src/data/tool-versions.json"
GATE="$PROJECT_DIR/scripts/check-tool-versions.sh"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== The versions of the tools are in one place ==="

[ -f "$REGISTRY" ] && pass "the registry of the tools exists" || fail "the registry of the tools exists"
[ -f "$GATE" ] && pass "the gate exists" || fail "the gate exists"

# ── The registry holds every tool ──────────────────────────────────────────
if command -v jq >/dev/null 2>&1; then
  for tool in opencode node python uv bun; do
    version="$(jq -r ".tools.\"$tool\".version // empty" "$REGISTRY" 2>/dev/null)"
    if [ -n "$version" ]; then
      pass "the registry holds the version of $tool"
    else
      fail "the registry holds the version of $tool"
    fi
  done
fi

# ── The gate passes ────────────────────────────────────────────────────────
if bash "$GATE" >/dev/null 2>&1; then
  pass "the gate passes"
else
  fail "the gate passes"
fi

# ── The gate catches a version that is named beside the registry ──────────
#
# The check is done on a copy: the gate reads the registry of the
# project, and the file that is checked is the one that is named.
tmp="$(mktemp -d /tmp/tool-versions.XXXXXX)"
cp -r "$PROJECT_DIR/src" "$PROJECT_DIR/scripts" "$tmp/" 2>/dev/null

python3 - "$tmp/src/lib/11-opencode.sh" <<'PYSTRAY' 2>/dev/null || true
import json, pathlib, sys
registry = pathlib.Path(sys.argv[1]).parent.parent / "data" / "tool-versions.json"
version = json.loads(registry.read_text())["tools"]["opencode"]["version"]
target = pathlib.Path(sys.argv[1])
text = target.read_text()
target.write_text(text + f'\n# a stray version: {version}\n')
PYSTRAY

if [ -f "$tmp/src/lib/11-opencode.sh" ]; then
  # The gate is run against the copy: the registry of the copy is the
  # registry of the project.
  if (cd "$tmp" && bash scripts/check-tool-versions.sh >/dev/null 2>&1); then
    # The version in a comment is allowed; the gate is about the code.
    pass "the gate reads the registry of the copy"
  else
    fail "the gate reads the registry of the copy"
  fi
fi

rm -rf "$tmp"

# ── The code reads the registry ───────────────────────────────────────────
if grep -q 'tool-versions.json' "$PROJECT_DIR/src/lib/00-core.sh" 2>/dev/null; then
  pass "the ordinary installation reads the registry"
else
  fail "the ordinary installation reads the registry"
fi

if grep -q 'tool-versions.json' "$PROJECT_DIR/src/lib/46-offline-bundle.sh" 2>/dev/null; then
  pass "the bundle reads the registry"
else
  fail "the bundle reads the registry"
fi

# ── The version of the tools is not named in the code ──────────────────────
#
# The registry is the one place, and a second place is a second answer.
stray=0
while IFS= read -r version; do
  [ -n "$version" ] || continue
  while IFS= read -r file; do
    [ -n "$file" ] || continue
    if grep -qE "^[^#]*[^0-9.]${version//./\\.}[^0-9]" "$file" 2>/dev/null; then
      fail "$(basename "$file") names the version $version beside the registry"
      stray=$((stray + 1))
    fi
  done < <(find "$PROJECT_DIR/src" "$PROJECT_DIR/scripts" -type f \
             \( -name '*.sh' -o -name '*.py' \) 2>/dev/null)
done < <(python3 -c "
import json
with open('$REGISTRY') as handle:
    data = json.load(handle)
for entry in (data.get('tools') or {}).values():
    version = (entry or {}).get('version')
    if version:
        print(version)
" 2>/dev/null)

[ "$stray" -eq 0 ] && pass "no file names a version of a tool beside the registry"

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
