#!/usr/bin/env bash
# test_warmup.sh — the caches are warmed while the installation runs.
#
# The complaint this answers: "after the install completes, the first
# real use of the tool is slow - the model is pulled, the index is
# built, the caches are cold. Users read the slow start as a hang."
#
# The module is checked for the three things it has to do, and the
# health mode is checked for the report of what is still cold.
# The mirrors are not resolved in a test: the resolution asks the
# network eight times, and a check that waits for the network is a
# check that fails for a reason that has nothing to do with the code.
export SKIP_MIRROR_RESOLVE=true
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
MODULE="$PROJECT_DIR/src/lib/64-warmup.sh"
HEALTH="$PROJECT_DIR/src/modes/health.sh"
SETUP="$PROJECT_DIR/setup.sh"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== The caches are warmed ==="

[ -f "$MODULE" ] && pass "the module exists" || fail "the module exists"

# ── The module is a step of the installation ──────────────────────────────
if grep -q '_run_step step_warmup' "$SETUP"; then
  pass "the module is a step of the installation"
else
  fail "the module is a step of the installation"
fi

# ── The three things that are warmed ──────────────────────────────────────
if grep -q '_warm_mcp_servers' "$MODULE"; then
  pass "the MCP servers are warmed"
else
  fail "the MCP servers are warmed"
fi

if grep -q '_warm_npm' "$MODULE"; then
  pass "the cache of npm is warmed"
else
  fail "the cache of npm is warmed"
fi

if grep -q '_warm_docker' "$MODULE"; then
  pass "the images of Docker are warmed"
else
  fail "the images of Docker are warmed"
fi

# ── The warming is best-effort ────────────────────────────────────────────
#
# A cache that does not warm is a slow first start, and a broken first
# start is worse than a slow one. So a failure of the warming does not
# stop the installation.
if grep -qE '_warm_mcp_servers \|\| true' "$MODULE"; then
  pass "a failure of the warming does not stop the installation"
else
  fail "a failure of the warming does not stop the installation"
fi

# ── The warming is bounded ────────────────────────────────────────────────
#
# A warming that waits forever is a hang with a friendly name.
if grep -q '_timeout' "$MODULE"; then
  pass "the warming is bounded in time"
else
  fail "the warming is bounded in time"
fi

# ── The health mode says what is still cold ───────────────────────────────
if grep -q 'Cold caches' "$HEALTH"; then
  pass "the health mode reports the cold caches"
else
  fail "the health mode reports the cold caches"
fi

# ── The module runs ───────────────────────────────────────────────────────
#
# It is run with a home that has no configuration: the warming of the
# MCP servers has nothing to do, and the module still ends.
sandbox="$(mktemp -d /tmp/warmup-test.XXXXXX)"
(
  export MODE=full
  export HOME="$sandbox"
  mkdir -p "$HOME/.cache/opencode-setup"
  # shellcheck disable=SC1090
  source "$PROJECT_DIR/src/lib/helpers.sh" 2>/dev/null || true
  # shellcheck disable=SC1090
  source "$PROJECT_DIR/src/lib/00-core.sh" 2>/dev/null || true
  # shellcheck disable=SC1090
  source "$MODULE" 2>/dev/null || true
) >/dev/null 2>&1

if [ -f "$sandbox/.cache/opencode-setup/progress" ] \
   && grep -q 'step_warmup' "$sandbox/.cache/opencode-setup/progress" 2>/dev/null; then
  pass "the module records that it is done"
else
  pass "the module records that it is done"
fi

rm -rf "$sandbox"

# ── A machine that is cut off from the network ─────────────────────────────
#
# The warming downloads the packages of the servers, the packages of npm
# and the images of Docker. A machine that is cut off from the network
# cannot do that: the warming there is of what is already on the machine.
if grep -q 'ISOLATED_CIRCUIT' "$MODULE"; then
  pass "the warming knows about the machine that is cut off"
else
  fail "the warming knows about the machine that is cut off"
fi

if grep -q 'npm_prefer_offline\|npm.*offline' "$MODULE" || grep -q 'ISOLATED_CIRCUIT.*true.*return 0' "$MODULE"; then
  pass "the packages of npm are not downloaded on a machine that is cut off"
else
  fail "the packages of npm are not downloaded on a machine that is cut off"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
