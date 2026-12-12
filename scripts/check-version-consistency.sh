#!/usr/bin/env bash
# check-version-consistency.sh — one canonical version, enforced everywhere.
#
# Source of truth: package.json "version" (semantic-release writes it).
# Every other declared version must match it exactly:
#   .version, SCRIPT_VERSION (src/lib/00-core.sh), pyproject.toml, apm.yml,
#   CLI_VERSION (src/cli.sh), setup.sh header, README/docs H1.
#
# Exit 0 when aligned, 1 on any drift (prints a per-file table).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

V="$(jq -r '.version' package.json)"
FAIL=0

check() { # <label> <actual>
  local label="$1" actual="$2"
  if [ "$actual" = "$V" ]; then
    printf '  ok    %-22s %s\n' "$label" "$actual"
  else
    printf '  DRIFT %-22s %s (expected %s)\n' "$label" "${actual:-<missing>}" "$V" >&2
    FAIL=$((FAIL + 1))
  fi
}

parse() { # <file> <sed-expr>
  sed -nE "$2" "$1" 2>/dev/null | head -1 | sed -E 's/^v//'
}

check ".version"            "$(parse .version 's/^v([0-9.]+)$/\1/p')"
check "SCRIPT_VERSION"      "$(parse src/lib/00-core.sh 's/.*SCRIPT_VERSION:-(v[0-9.]+).*/\1/p')"
check "pyproject.toml"      "$(parse pyproject.toml 's/^version = "([0-9.]+)"$/\1/p')"
check "apm.yml"             "$(parse apm.yml 's/^version: ([0-9.]+)$/\1/p')"
check "CLI_VERSION"         "$(parse src/cli.sh 's/.*CLI_VERSION="([0-9.]+)".*/\1/p')"
check "setup.sh header"     "$(parse setup.sh 's/.*Bootstrap v([0-9.]+).*/\1/p')"
check "README.md H1"        "$(parse README.md 's/^# OpenCode Initializer v([0-9.]+)$/\1/p')"
check "README.ru.md H1"     "$(parse README.ru.md 's/^# OpenCode Initializer v([0-9.]+)$/\1/p')"
check "docs/index.en.md H1" "$(parse docs/index.en.md 's/^# OpenCode Initializer v([0-9.]+)$/\1/p')"
check "docs/index.ru.md H1" "$(parse docs/index.ru.md 's/^# OpenCode Initializer v([0-9.]+)$/\1/p')"

# ── Documentation must not declare a stale project version ───────────────
# A document that says "Canonical version: v15.0.0" while the project is on
# v16.1.0 sends the reader looking for a release that is not the current one.
# Only the claims about *this project* are checked; a document that talks
# about a historical release, or about the version of an external product,
# is left alone.
STALE=0
stale_claim() { # <file> <declared>
  local f="$1" declared="$2"
  if [ -n "$declared" ] && [ "$declared" != "$V" ]; then
    echo "  DRIFT $(printf '%-38s' "$f") $declared (expected $V)" >&2
    STALE=$((STALE + 1))
  fi
}

for f in docs/architecture/llm-fundamentals-2026.md \
         docs/architecture/security-model-2026.md \
         docs/architecture/skills-organization-2026.md; do
  [ -f "$f" ] || continue
  stale_claim "$f" "$(parse "$f" 's/.*Canonical version:\*\* v([0-9.]+).*/\1/p')"
done

for f in docs/compliance/soc2-checklist.en.md \
         docs/compliance/soc2-checklist.ru.md \
         docs/compliance/iso27001-mapping.en.md \
         docs/compliance/iso27001-mapping.ru.md; do
  [ -f "$f" ] || continue
  stale_claim "$f" "$(parse "$f" 's/.*opencode_initializer v([0-9.]+).*/\1/p')"
done

[ -f docs/cli.md ] && stale_claim "docs/cli.md" "$(parse docs/cli.md 's/.*\*\*Version:\*\* v([0-9.]+).*/\1/p')"
[ -f docs/modules/core.md ] && stale_claim "docs/modules/core.md" "$(parse docs/modules/core.md 's/.*SCRIPT_VERSION.*\| `v([0-9.]+)`.*/\1/p')"

# CITATION.cff is machine-readable and must match the release.
if [ -f CITATION.cff ]; then
  stale_claim "CITATION.cff" "$(parse CITATION.cff 's/^version: *([0-9.]+)$/\1/p')"
fi

# The personal-station profile carries the version in two places.
if [ -f opencode-comprehensive.toml ]; then
  stale_claim "opencode-comprehensive.toml" \
    "$(parse opencode-comprehensive.toml 's/^version = "([0-9.]+)"$/\1/p')"
  HEADER_VER="$(parse opencode-comprehensive.toml 's/^# Version: *([0-9.]+)$/\1/p')"
  [ -z "$HEADER_VER" ] || stale_claim "opencode-comprehensive.toml (header)" "$HEADER_VER"
fi

# ── The version of OpenCode in the documentation is the version of the
# ── registry of the tools.
#
# The runbook says which version of OpenCode the machine runs, and the
# registry of the tools says which version is installed. The two used to
# be written in different places, and the machine ran a version that the
# documentation did not name.
if [ -f src/data/tool-versions.json ]; then
  OPENCODE_REGISTRY_VER="$(python3 -c "
import json
try:
    with open('src/data/tool-versions.json') as handle:
        data = json.load(handle)
except Exception:
    sys.exit(0)
print((data.get('tools') or {}).get('opencode', {}).get('version', ''))
" 2>/dev/null || true)"

  if [ -n "$OPENCODE_REGISTRY_VER" ]; then
    for f in docs/runbook/operations-runbook.md; do
      [ -f "$f" ] || continue
      claimed="$(parse "$f" 's/.*OpenCode \(v([0-9.]+)\).*/\1/p')"
      if [ -n "$claimed" ] && [ "$claimed" != "$OPENCODE_REGISTRY_VER" ]; then
        echo "  DRIFT $(printf '%-38s' "$f") OpenCode $claimed (expected $OPENCODE_REGISTRY_VER)" >&2
        STALE=$((STALE + 1))
      fi
    done
  fi
fi

if [ "$STALE" -ne 0 ]; then
  echo "version-consistency: FAIL ($STALE stale documentation claim(s), canonical $V)" >&2
  exit 1
fi

if [ "$FAIL" -ne 0 ]; then
  echo "version-consistency: FAIL ($FAIL drift(s), canonical $V)" >&2
  exit 1
fi
echo "version-consistency: OK ($V)"
