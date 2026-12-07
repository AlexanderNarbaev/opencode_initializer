#!/usr/bin/env bash
# ============================================================================
# ISOLATED Unit Test for scripts/credential-check.sh
#
# The script compares the credential stores that OpenCode and DSH use and
# probes every provider endpoint. The test is structural: it never touches the
# real key stores and never sends a request.
# ============================================================================
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
TESTS_PASS=0; TESTS_FAIL=0
SCRIPT="$PROJECT_DIR/scripts/credential-check.sh"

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

echo "=== Testing credential-check.sh ==="

assert "script exists" "[ -f '$SCRIPT' ]"
assert "syntax clean" "bash -n '$SCRIPT'"

# ── Secrets must never be printed ──────────────────────────────────────────
assert_grep "uses a SHA-256 fingerprint" "sha256sum" "$SCRIPT"
assert_grep "fingerprints the DSH key" "fingerprint" "$SCRIPT"
if grep -qE 'echo[[:space:]]+"?\$?(mm|xm|ds)_(db|auth|dsh)"?[[:space:]]*$' "$SCRIPT"; then
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: no raw key is echoed" >&2
else
  TESTS_PASS=$((TESTS_PASS + 1))
fi
assert_grep "reads the OpenCode credential table" "credential" "$SCRIPT"
assert_grep "reads the legacy auth.json" "auth.json" "$SCRIPT"
assert_grep "reads the DSH credential file" ".credentials.yaml" "$SCRIPT"

# ── The known failure modes must be detected ──────────────────────────────
assert_grep "flags a store mismatch" "differs between the v2 database and auth.json" "$SCRIPT"
assert_grep "explains that the database wins" "source of truth" "$SCRIPT"
assert_grep "detects HTTP 402" "402" "$SCRIPT"
assert_grep "explains the 402 case" "pay-as-you-go balance exhausted" "$SCRIPT"
assert_grep "detects HTTP 401" "401|403" "$SCRIPT"

# ── Every provider endpoint must be probed ────────────────────────────────
assert_grep "probes the MiniMax anthropic route" "api.minimax.io/anthropic/v1/messages" "$SCRIPT"
assert_grep "probes the Xiaomi token plan route" "token-plan-sgp.xiaomimimo.com" "$SCRIPT"
assert_grep "probes the DeepSeek route" "api.deepseek.com/v1/chat/completions" "$SCRIPT"
assert_grep "adds the Bearer prefix" "Bearer \$key" "$SCRIPT"

# ── Portability rules from CONTRIBUTING.md ────────────────────────────────
if grep -vE '^\s*#' "$SCRIPT" | grep -qE 'grep +(-[a-zA-Z]*P|-[a-zA-Z]*p)'; then
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: no grep -P usage" >&2
else
  TESTS_PASS=$((TESTS_PASS + 1))
fi
if grep -q 'declare -A' "$SCRIPT"; then
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: no associative arrays" >&2
else
  TESTS_PASS=$((TESTS_PASS + 1))
fi

# ── The script must run offline without a network and without keys ───────
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
out="$(DSH_CREDENTIALS="$TMP/none.yaml" OPENCODE_DB="$TMP/none.db" timeout 60 bash "$SCRIPT" 2>&1)"
rc=$?
if [ "$rc" -eq 0 ]; then
  TESTS_PASS=$((TESTS_PASS + 1))
else
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: exits 0 without any key store (got $rc)" >&2
fi
if printf '%s' "$out" | grep -q 'no DSH credential file'; then
  TESTS_PASS=$((TESTS_PASS + 1))
else
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: reports the missing DSH credential file" >&2
fi
if printf '%s' "$out" | grep -q 'no OpenCode credential database'; then
  TESTS_PASS=$((TESTS_PASS + 1))
else
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: reports the missing OpenCode credential database" >&2
fi

echo "test_credential_check: $TESTS_PASS passed, $TESTS_FAIL failed"
[ "$TESTS_FAIL" -eq 0 ] || exit 1
