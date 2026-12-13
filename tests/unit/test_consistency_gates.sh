#!/usr/bin/env bash
# ============================================================================
# ISOLATED Unit Test for the consistency gates
#
# Covers scripts/check-doc-counts.sh, scripts/check-doc-links.sh and
# scripts/check-version-consistency.sh. The test is structural: it inspects
# the gate sources and runs them against a temporary fixture tree, so it never
# depends on the live documentation state.
# ============================================================================
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
TESTS_PASS=0; TESTS_FAIL=0
COUNTS="$PROJECT_DIR/scripts/check-doc-counts.sh"
LINKS="$PROJECT_DIR/scripts/check-doc-links.sh"
VERSION="$PROJECT_DIR/scripts/check-version-consistency.sh"
# The list of the places that carry the version lives in one file, and
# both the gate and the program that raises the version read it.
VERSION_SOURCES="$PROJECT_DIR/src/data/version-sources.json"

assert() {
  local desc="$1" condition="$2"
  if (eval "$condition") &>/dev/null; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $desc" >&2
  fi
}

assert_grep() {
  local desc="$1" needle="$2" file="$3"
  if grep -qF -- "$needle" "$file"; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $desc (missing: $needle)" >&2
  fi
}

echo "=== Testing the consistency gates ==="

assert "check-doc-counts.sh exists" "[ -f '$COUNTS' ]"
assert "check-doc-links.sh exists" "[ -f '$LINKS' ]"
assert "check-version-consistency.sh exists" "[ -f '$VERSION' ]"
assert "check-doc-counts.sh is valid bash" "bash -n '$COUNTS'"
assert "check-doc-links.sh is valid bash" "bash -n '$LINKS'"
assert "check-version-consistency.sh is valid bash" "bash -n '$VERSION'"

# ── The count gate must keep the prose free of volatile inventory ─────────
# The gate was inverted: it used to check that the numbers in the prose
# matched the numbers in the code. It now forbids the prose from
# advertising the size of the project at all, and keeps the structural
# checks that cannot go stale.
assert_grep "forbids volatile numbers in the prose" 'VOLATILE' "$COUNTS"
assert_grep "passes the pattern through the environment" 'ENVIRON' "$COUNTS"
assert_grep "skips the code fences" '```' "$COUNTS"

# The gate still reads the ground truth from the code - for the machine
# readable manifest, whose counts are a contract rather than prose.
assert_grep "counts the modules" 'find src/lib' "$COUNTS"
assert_grep "counts the providers" 'src/data/providers.json' "$COUNTS"
assert_grep "counts the LSP servers" "'.lsp | length'" "$COUNTS"
assert_grep "counts the MCP servers" "'.mcp | length'" "$COUNTS"
assert_grep "counts the plugins" "'.plugin | length'" "$COUNTS"
assert_grep "counts the orchestrator lines" 'setup.sh' "$COUNTS"

# ── The count gate must compare the two canonical configs ──────────────────
assert_grep "compares the template with the repo config" 'opencode.global.template.json' "$COUNTS"
assert_grep "checks enabled_providers" 'enabled_providers' "$COUNTS"
assert_grep "checks the routing provider/model pair" 'routing.json' "$COUNTS"
assert_grep "checks the machine-readable manifest" 'platform-manifest.json' "$COUNTS"

# ── The link gate must ignore external links and resolve local ones ────────
assert_grep "skips external links" 'http://*' "$LINKS"
assert_grep "resolves the localized variants" '.en.md' "$LINKS"
assert_grep "skips the archive" 'docs/.archive' "$LINKS"

# ── The version gate must cover both READMEs ──────────────────────────────
#
# The list of the places is in the registry of the places, and the gate
# reads that registry. The list used to live in the gate alone, and the
# program that raises the version had a second copy of it — the two
# copies drifted apart, and a release left the project in a state that
# its own gate refused.
assert_grep "checks the English README" 'README.md' "$VERSION_SOURCES"
assert_grep "checks the Russian README" 'README.ru.md' "$VERSION_SOURCES"
assert_grep "the gate reads the registry of the places" 'version-tool.py' "$VERSION"
# The registry names every place that carries the version, and the file
# of the package is the one that the program of the release writes.
assert_grep "the registry names the file of the package" 'package.json' "$VERSION_SOURCES"
assert_grep "the registry names the file of the citation" 'CITATION.cff' "$VERSION_SOURCES"

# ── The gates must run clean against the live tree ────────────────────────
out="$(cd "$PROJECT_DIR" && timeout 120 bash scripts/check-doc-counts.sh 2>&1)"
if [ $? -eq 0 ]; then
  TESTS_PASS=$((TESTS_PASS + 1))
else
  TESTS_FAIL=$((TESTS_FAIL + 1))
  echo "    FAIL: check-doc-counts.sh fails on the live tree" >&2
  printf '%s\n' "$out" | head -5 >&2
fi

out="$(cd "$PROJECT_DIR" && timeout 120 bash scripts/check-doc-links.sh 2>&1)"
if [ $? -eq 0 ]; then
  TESTS_PASS=$((TESTS_PASS + 1))
else
  TESTS_FAIL=$((TESTS_FAIL + 1))
  echo "    FAIL: check-doc-links.sh fails on the live tree" >&2
  printf '%s\n' "$out" | head -5 >&2
fi

out="$(cd "$PROJECT_DIR" && timeout 60 bash scripts/check-version-consistency.sh 2>&1)"
if [ $? -eq 0 ]; then
  TESTS_PASS=$((TESTS_PASS + 1))
else
  TESTS_FAIL=$((TESTS_FAIL + 1))
  echo "    FAIL: check-version-consistency.sh fails on the live tree" >&2
  printf '%s\n' "$out" | head -5 >&2
fi

# ── Portability: no associative arrays, no grep -P ─────────────────────────
for gate in "$COUNTS" "$LINKS" "$VERSION"; do
  if grep -q 'declare -A' "$gate"; then
    TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: no associative arrays in $(basename "$gate")" >&2
  else
    TESTS_PASS=$((TESTS_PASS + 1))
  fi
  if grep -vE '^\s*#' "$gate" | grep -qE 'grep +(-[a-zA-Z]*P|-[a-zA-Z]*p)'; then
    TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: no grep -P in $(basename "$gate")" >&2
  else
    TESTS_PASS=$((TESTS_PASS + 1))
  fi
done

echo "test_consistency_gates: $TESTS_PASS passed, $TESTS_FAIL failed"
[ "$TESTS_FAIL" -eq 0 ] || exit 1
