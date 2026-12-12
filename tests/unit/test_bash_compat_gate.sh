#!/usr/bin/env bash
# The gate of the shell of a machine of Apple.
#
# The gate is the thing that keeps a machine of Apple from breaking in
# the middle of the run, so the gate itself has to be checked: a gate
# that finds nothing because it looks in the wrong place is worse than
# no gate at all.
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); echo "  ok   $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL $1"; }

GATE="$PROJECT_DIR/scripts/check-bash-compat.sh"

# ── The gate exists and is runnable ─────────────────────────────────────────
if [ -x "$GATE" ]; then
  pass "the gate is there and is runnable"
else
  fail "the gate is there and is runnable"
  echo "RESULTS: $PASS pass, $FAIL fail"
  exit 1
fi

# ── The gate passes on the code of the project ──────────────────────────────
if output="$(bash "$GATE" 2>&1)"; then
  pass "the gate passes on the code of the project"
else
  fail "the gate passes on the code of the project"
  printf '%s\n' "$output" | sed 's/^/        /'
fi

# ── The gate finds the construct it is looking for ──────────────────────────
#
# A gate that never fires is a gate that does not work, and the only
# way to know is to break the rule on purpose.
SAMPLE="$(mktemp -d /tmp/bash-compat.XXXXXX)"
trap 'rm -rf "$SAMPLE"' EXIT

mkdir -p "$SAMPLE/src/lib"
cat > "$SAMPLE/src/lib/99-sample.sh" <<'SAMPLE'
#!/usr/bin/env bash
declare -A _broken_map
_another=${_broken_name^^}
SAMPLE

# The answer of the gate is read before it is looked for: the search
# ends early, and the producer of the answer is killed by the signal
# of a broken pipe - and the test fails on the signal instead of on the
# answer.
sample_output="$(bash "$GATE" "$SAMPLE" 2>/dev/null || true)"
case "$sample_output" in
  *99-sample.sh*) pass "the gate finds the construct that is not read" ;;
  *) fail "the gate finds the construct that is not read" ;;
esac

# ── The gate is wired into the pipeline ────────────────────────────────────
if grep -q 'check-bash-compat.sh' "$PROJECT_DIR/.github/workflows/lint.yml"; then
  pass "the gate runs in the pipeline"
else
  fail "the gate runs in the pipeline"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ]
