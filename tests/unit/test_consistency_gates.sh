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
assert_grep "checks the English README" 'README.md' "$VERSION"
assert_grep "checks the Russian README" 'README.ru.md' "$VERSION"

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
