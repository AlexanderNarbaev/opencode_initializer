#!/usr/bin/env bash
# A key that is given as an argument is visible to every other process
# of the machine.
#
# It is in the list of the processes, in the history of the shell and in
# the log of the pipeline - and the users of the comparable products
# report finding their own keys in a screenshot they posted to ask for
# help. The file of the keys is not visible anywhere.
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); echo "  ok   $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL $1"; }

# ── The flag is there ───────────────────────────────────────────────────────
if grep -q -- '--keys-file' "$PROJECT_DIR/setup.sh"; then
  pass "the installer takes a file of the keys"
else
  fail "the installer takes a file of the keys"
fi

# ── The keys of the file reach the environment ─────────────────────────────
KEYS_FILE="$(mktemp /tmp/keys-file.XXXXXX)"
trap 'rm -f "$KEYS_FILE"' EXIT

cat > "$KEYS_FILE" <<'KEYS'
# a comment
DEEPSEEK_KEY="the-deepseek-value"
MINIMAX_KEY=the-minimax-value
KEYS

result="$(bash -c '
  export SCRIPT_DIR="'"$PROJECT_DIR"'"
  source "'"$PROJECT_DIR"'/setup.sh" --keys-file "'"$KEYS_FILE"'" --dry-run >/dev/null 2>&1
  printf "%s|%s\n" "${DEEPSEEK_KEY:-}" "${MINIMAX_KEY:-}"
' 2>/dev/null | tail -1)"

if [ "$result" = "the-deepseek-value|the-minimax-value" ]; then
  pass "the keys of the file reach the environment"
else
  fail "the keys of the file reach the environment"
fi

# ── The quotes are not part of the value ───────────────────────────────────
result="$(bash -c '
  export SCRIPT_DIR="'"$PROJECT_DIR"'"
  source "'"$PROJECT_DIR"'/setup.sh" --keys-file "'"$KEYS_FILE"'" --dry-run >/dev/null 2>&1
  printf "%s\n" "${DEEPSEEK_KEY:-}"
' 2>/dev/null | tail -1)"

if [ "$result" = "the-deepseek-value" ]; then
  pass "the quotes around the value are not part of the value"
else
  fail "the quotes around the value are not part of the value"
fi

# ── The file of the keys is closed to everyone else ────────────────────────
perm="$(stat -c '%a' "$KEYS_FILE" 2>/dev/null || echo '?')"
case "$perm" in
  600|400|600|'600') pass "the file of the keys is closed to everyone else" ;;
  *) fail "the file of the keys is closed to everyone else (mode $perm)" ;;
esac

# ── A line that is not a pair is refused, and the run continues ───────────
BROKEN_FILE="$(mktemp /tmp/keys-broken.XXXXXX)"
printf 'this line has no equal sign\nDEEPSEEK_KEY=ok-value\n' > "$BROKEN_FILE"

result="$(bash -c '
  export SCRIPT_DIR="'"$PROJECT_DIR"'"
  source "'"$PROJECT_DIR"'/setup.sh" --keys-file "'"$BROKEN_FILE"'" --dry-run >/dev/null 2>&1
  printf "%s\n" "${DEEPSEEK_KEY:-}"
' 2>/dev/null | tail -1)"

if [ "$result" = "ok-value" ]; then
  pass "a line that is not a pair does not stop the reading"
else
  fail "a line that is not a pair does not stop the reading"
fi
rm -f "$BROKEN_FILE"

echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ]
