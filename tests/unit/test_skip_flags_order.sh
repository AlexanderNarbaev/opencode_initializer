#!/usr/bin/env bash
# test_skip_flags_order.sh — the skip flags are read before the steps run.
#
# The flags say which parts of the installation are not wanted. A flag
# that is read after the steps have run has already missed the step it
# was meant to skip: the optional modules were installed while the flag
# that named them was still unread.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
SETUP="$PROJECT_DIR/setup.sh"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== Skip flags are read before the steps ==="

[ -f "$SETUP" ] && pass "the installer exists" || fail "the installer exists"

# The line where the flags are read.
flags_line="$(grep -n '_process_skip_flags "\$SKIP_FLAGS"' "$SETUP" | head -1 | cut -d: -f1)"
[ -n "$flags_line" ] && pass "the flags are read" || fail "the flags are read"

# The first line where a step runs.
step_line="$(grep -nE '^_run_step |^_run_step_step' "$SETUP" | head -1 | cut -d: -f1)"

# The line where the optional modules run in parallel.
parallel_line="$(grep -n 'Parallel: independent optional modules' "$SETUP" | head -1 | cut -d: -f1)"

[ -n "$parallel_line" ] && pass "the optional modules are run in parallel" \
  || fail "the optional modules are run in parallel"

if [ -n "$flags_line" ] && [ -n "$parallel_line" ] && [ "$flags_line" -lt "$parallel_line" ]; then
  pass "the flags are read before the optional modules run"
else
  fail "the flags are read before the optional modules run (flags at $flags_line, modules at $parallel_line)"
fi

if [ -n "$flags_line" ] && [ -n "$step_line" ] && [ "$flags_line" -lt "$step_line" ]; then
  pass "the flags are read before the first step runs"
else
  fail "the flags are read before the first step runs (flags at $flags_line, first step at $step_line)"
fi

# ── The flags reach the modules that honour them ───────────────────────────
#
# The module of the optional services checks its own flag, and the flag
# has to be set before the module runs.
for pair in "rag:SKIP_RAG" "webui:SKIP_WEBUI" "mise:SKIP_MISE" "just:SKIP_JUST" "websearch:SKIP_WEBSEARCH"; do
  flag="${pair%%:*}"
  variable="${pair##*:}"
  if grep -q "export ${variable}=true" "$PROJECT_DIR/src/lib/00d-parallel.sh"; then
    pass "the flag '$flag' sets $variable"
  else
    fail "the flag '$flag' sets $variable"
  fi
done

# ── The parallel jobs are waited for by their own numbers ──────────────────
#
# A bare "wait" waits for the "tee" of the log as well, and the log
# ends when the run ends: the installation never finished.
if grep -qE '^\s*wait\s*$' "$SETUP"; then
  fail "the installer has no bare wait"
else
  pass "the installer has no bare wait"
fi

if grep -q 'parallel_pids' "$SETUP"; then
  pass "the parallel jobs are waited for by their own numbers"
else
  fail "the parallel jobs are waited for by their own numbers"
fi

# The number of every job is kept as it starts: "$!" holds the number of
# the last one only.
if grep -qF 'parallel_pids+=("$!")' "$SETUP"; then
  pass "the number of every parallel job is kept"
else
  fail "the number of every parallel job is kept"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
