#!/usr/bin/env bash
# ============================================================================
# ISOLATED Unit Test for the setup.sh --help path
#
# `setup.sh --help` must not depend on the network. 00-core.sh resolves eight
# package mirrors while it loads, which took 17 seconds on a healthy link and
# made the help output a network operation. The test suite calls
# `setup.sh --help` several times, and on the act-based GitVerse runner the
# accumulated latency exceeded the per-test timeout.
#
# The guard is behavioural: the help output must appear quickly and it must
# not contain the progress lines that the module loading prints.
# ============================================================================
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
SETUP="$PROJECT_DIR/setup.sh"
TESTS_PASS=0; TESTS_FAIL=0

assert() {
  local desc="$1" condition="$2"
  if (eval "$condition") &>/dev/null; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $desc" >&2
  fi
}

echo "=== Testing the setup.sh --help path ==="

assert "setup.sh exists" "[ -f '$SETUP' ]"
assert "setup.sh is valid bash" "bash -n '$SETUP'"

# ── The help output must arrive without the network ────────────────────────
# A bogus proxy makes any network call fail instantly instead of hanging, so
# a mirror probe cannot silently succeed here.
start=$(date +%s%N)
out="$(env http_proxy="http://127.0.0.1:9" https_proxy="http://127.0.0.1:9" \
  timeout 30 bash "$SETUP" --help 2>&1)"
rc=$?
end=$(date +%s%N)
elapsed_ms=$(( (end - start) / 1000000 ))

assert "the help exits 0" "[ $rc -eq 0 ]"
assert "the help prints the usage line" "printf '%s' \"\$out\" | grep -q 'Usage: bash setup.sh'"
assert "the help documents --dry-run" "printf '%s' \"\$out\" | grep -q -- '--dry-run'"
assert "the help documents --health" "printf '%s' \"\$out\" | grep -q -- '--health'"

# The module loading prints an OS banner and a log line. Their absence proves
# that the help was served before the modules were sourced.
assert "the help skips the module banner" "! printf '%s' \"\$out\" | grep -q 'Package manager:'"
assert "the help skips the setup log line" "! printf '%s' \"\$out\" | grep -q 'Setup log:'"

# ── It must be fast ────────────────────────────────────────────────────────
# The mirror resolution alone took 17 s; the whole help must stay well below.
assert "the help is served in under 5 seconds (took ${elapsed_ms}ms)" "[ $elapsed_ms -lt 5000 ]"

# ── -h must behave like --help ─────────────────────────────────────────────
out_short="$(env http_proxy="http://127.0.0.1:9" https_proxy="http://127.0.0.1:9" \
  timeout 30 bash "$SETUP" -h 2>&1)"
assert "-h exits 0" "[ $? -eq 0 ]"
assert "-h prints the usage line" "printf '%s' \"\$out_short\" | grep -q 'Usage: bash setup.sh'"

# ── A flag after --help must not be swallowed ───────────────────────────────
out2="$(env http_proxy="http://127.0.0.1:9" https_proxy="http://127.0.0.1:9" \
  timeout 30 bash "$SETUP" --dry-run --help 2>&1)"
assert "the help wins over a mode flag" "printf '%s' \"\$out2\" | grep -q 'Usage: bash setup.sh'"

echo "test_setup_help_fast: $TESTS_PASS passed, $TESTS_FAIL failed"
[ "$TESTS_FAIL" -eq 0 ] || exit 1
