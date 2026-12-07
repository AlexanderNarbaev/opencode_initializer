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
cat > "$TMP/real.env" <<'EOF'
MINIMAX_API_KEY=sk-cp-6gKxV9pLmNqRtYwZaBcDeFgHiJkLmNoP
EOF
out="$(bash "$SCRIPT" "$TMP/real.env" 2>&1)"; rc=$?
assert "a token-plan key is detected" "[ $rc -ne 0 ]"
assert "the report names the file" "printf '%s' \"\$out\" | grep -q 'real.env'"

cat > "$TMP/gh.env" <<'EOF'
TOKEN=ghp_1234567890abcdefghijklmnopqrstuvwxyz
EOF
bash "$SCRIPT" "$TMP/gh.env" >/dev/null 2>&1
assert "a GitHub token is detected" "[ $? -ne 0 ]"

cat > "$TMP/aws.env" <<'EOF'
KEY=AKIAIOSFODNN7EXAMPLE
EOF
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
assert "the key body is not printed" "! printf '%s' \"\$out\" | grep -qF '6gKxV9pLmNqRtYwZaBcDeFgHiJkLmNoP'"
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
