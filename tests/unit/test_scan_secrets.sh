#!/usr/bin/env bash
# ============================================================================
# ISOLATED Unit Test for scripts/scan-secrets.sh
#
# The scanner must fail on a real provider key and stay silent on the
# placeholders, the git hashes and the lock file that fill a real repository.
# ============================================================================
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
TESTS_PASS=0; TESTS_FAIL=0
SCRIPT="$PROJECT_DIR/scripts/scan-secrets.sh"

assert() {
  local desc="$1" condition="$2"
  if (eval "$condition") &>/dev/null; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $desc" >&2
  fi
}

echo "=== Testing scan-secrets.sh ==="

assert "script exists" "[ -f '$SCRIPT' ]"
assert "syntax clean" "bash -n '$SCRIPT'"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# ── A real key must be detected ────────────────────────────────────────────
# The sample keys are assembled from fragments on purpose: a literal key in
# this file would be a real key as far as the secret scanner is concerned,
# and the scanner would (correctly) flag this very test.
MM_KEY="sk-cp-6gKx""V9pLmNqRtYwZaBcDeFgHiJkLmNoP"
GH_KEY="ghp_12345678""90abcdefghijklmnopqrstuvwxyz"
AWS_KEY="AKIAIOSF""ODNN7EXAMPLE"

printf 'MINIMAX_API_KEY=%s\n' "$MM_KEY" > "$TMP/real.env"
out="$(bash "$SCRIPT" "$TMP/real.env" 2>&1)"; rc=$?
assert "a token-plan key is detected" "[ $rc -ne 0 ]"
assert "the report names the file" "printf '%s' \"\$out\" | grep -q 'real.env'"

printf 'TOKEN=%s\n' "$GH_KEY" > "$TMP/gh.env"
bash "$SCRIPT" "$TMP/gh.env" >/dev/null 2>&1
assert "a GitHub token is detected" "[ $? -ne 0 ]"

printf 'KEY=%s\n' "$AWS_KEY" > "$TMP/aws.env"
bash "$SCRIPT" "$TMP/aws.env" >/dev/null 2>&1
assert "an AWS access key id is detected" "[ $? -ne 0 ]"

# ── Placeholders must stay silent ──────────────────────────────────────────
cat > "$TMP/clean.env" <<'EOF'
MINIMAX_API_KEY=sk-cp-YOUR_KEY_HERE
GITHUB_TOKEN=ghp_REPLACE_ME
NOTE=sk-short
EOF
bash "$SCRIPT" "$TMP/clean.env" >/dev/null 2>&1
assert "placeholders are ignored" "[ $? -eq 0 ]"

cat > "$TMP/hash.env" <<'EOF'
COMMIT=4b825dc642cb6eb9a060e54bf8d69288fbee4904
EOF
bash "$SCRIPT" "$TMP/hash.env" >/dev/null 2>&1
assert "a git SHA is not a secret" "[ $? -eq 0 ]"

# ── The explicit fixture marker opts a line out ───────────────────────────
cat > "$TMP/marked.env" <<'EOF'
API_KEY=sk-SECRETSECRET1234567890abcd  # secret-scan: fixture
EOF
bash "$SCRIPT" "$TMP/marked.env" >/dev/null 2>&1
assert "the fixture marker opts the line out" "[ $? -eq 0 ]"

# ── The secret must never be printed in full ───────────────────────────────
out="$(bash "$SCRIPT" "$TMP/real.env" 2>&1)"
assert "the key body is not printed" "! printf '%s' \"\$out\" | grep -qF \"\$MM_KEY\""
assert "the key prefix is shown" "printf '%s' \"\$out\" | grep -qF 'sk-cp-'"

# ── The repository itself must be clean ────────────────────────────────────
bash "$SCRIPT" "$PROJECT_DIR/package.json" "$PROJECT_DIR/package-lock.json" \
  "$PROJECT_DIR/src/data/providers.json" "$PROJECT_DIR/opencode.json" \
  "$PROJECT_DIR/setup.sh" "$PROJECT_DIR/dev.sh" >/dev/null 2>&1
assert "the tracked sources hold no secret" "[ $? -eq 0 ]"

# ── Portability ────────────────────────────────────────────────────────────
if grep -q 'declare -A' "$SCRIPT"; then
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: no associative arrays" >&2
else
  TESTS_PASS=$((TESTS_PASS + 1))
fi
if grep -vE '^\s*#' "$SCRIPT" | grep -qE 'grep +(-[a-zA-Z]*P|-[a-zA-Z]*p)'; then
  TESTS_FAIL=$((TESTS_FAIL + 1)); echo "    FAIL: no grep -P usage" >&2
else
  TESTS_PASS=$((TESTS_PASS + 1))
fi

echo "test_scan_secrets: $TESTS_PASS passed, $TESTS_FAIL failed"
[ "$TESTS_FAIL" -eq 0 ] || exit 1
