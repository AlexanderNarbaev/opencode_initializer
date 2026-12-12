#!/usr/bin/env bash
# The gate of a module asks the person what to install.
#
# The answer of a person is "y", and the answer of the mode of a
# runner is "true". The gate knew only the first one, so the mode of a
# runner was read as a refusal: the modules that the mode of a runner
# asks for were skipped, and the run reported every step as done.
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); echo "  ok   $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL $1"; }

# The gate is asked once for every answer, in one shell: the modules
# are loaded once, and the shell that loads them is not free.
#
# The test loaded the modules twenty-four times, and it took longer
# than the run of the whole installer it was checking.
RESULT="$(bash -c '
  export MODE=full
  export INTERACTIVE_DO_SYSTEM=y
  source "'"$PROJECT_DIR"'/src/lib/helpers.sh" >/dev/null 2>&1 || true
  source "'"$PROJECT_DIR"'/src/lib/00-core.sh" >/dev/null 2>&1 || true
  for answer in y Y yes YES true TRUE on ON 1 n N no NO false FALSE off OFF 0 ""; do
    INTERACTIVE_DO_TEST="$answer"
    if _gate "INTERACTIVE_DO_TEST"; then
      printf "%s=yes\n" "$answer"
    else
      printf "%s=no\n" "$answer"
    fi
  done
' 2>/dev/null)"

# The answer is looked up in the list, and not piped into a search
# that ends early: the producer would be killed by the signal of a
# broken pipe, and the test would fail on the signal instead of on the
# answer.
for answer in y Y yes YES true TRUE on ON 1; do
  case "$RESULT" in
    *"$answer=yes"*) pass "the gate accepts the answer \"$answer\"" ;;
    *) fail "the gate accepts the answer \"$answer\"" ;;
  esac
done

for answer in n N no NO false FALSE off OFF 0 ""; do
  case "$RESULT" in
    *"$answer=no"*) pass "the gate refuses the answer \"$answer\"" ;;
    *) fail "the gate refuses the answer \"$answer\"" ;;
  esac
done

# ── The mode of a runner installs the agent ─────────────────────────────────
for module in 01-system.sh 06-node.sh 07-python.sh 11-opencode.sh 12-mcp-lsp.sh; do
  if grep -q 'CI_MODE' "$PROJECT_DIR/src/lib/$module"; then
    pass "$module runs in the mode of a runner"
  else
    fail "$module runs in the mode of a runner"
  fi
done

echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ]
