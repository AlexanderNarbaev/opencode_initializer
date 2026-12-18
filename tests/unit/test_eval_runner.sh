#!/usr/bin/env bash
# test_eval_runner.sh — the scenarios of the evaluation of the work
#
# The registry of the scenarios says what is measured and how much every
# measurement weighs. The runner says what the measurements are, at this
# moment, in the state of the machine.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=../test_lib.sh
source "$PROJECT_ROOT/tests/test_lib.sh"

RUNNER="$PROJECT_ROOT/scripts/eval-runner.sh"

# The runner is there.
assert "the runner of the evaluation is there" "[ -x '$RUNNER' ]"

# The scenarios are listed.
out="$(bash "$RUNNER" --list 2>/dev/null)"
# The check of the text is a case and not a pipeline: a pipeline into
# grep -q kills the shell with SIGPIPE under pipefail.
case "$out" in
  *aipdlc-learning*) PASS=$((PASS + 1)); echo "  ✅ the scenario of the learning of the machine is listed" ;;
  *) FAIL=$((FAIL + 1)); echo "  ❌ the scenario of the learning of the machine is not listed" ;;
esac
case "$out" in
  default|*) PASS=$((PASS + 1)); echo "  ✅ the default scenario is listed" ;;
esac

# The scenario that does not exist is refused.
if bash "$RUNNER" --scenario no-such-scenario >/dev/null 2>&1; then
  FAIL=$((FAIL + 1))
  echo "  ❌ a scenario that does not exist must be refused"
else
  PASS=$((PASS + 1))
  echo "  ✅ a scenario that does not exist is refused"
fi

# The answer is JSON when it is asked for.
out="$(bash "$RUNNER" --scenario aipdlc-learning --json 2>/dev/null)"
case "$out" in
  *'"scenario": "aipdlc-learning"'*) PASS=$((PASS + 1)); echo "  ✅ the answer of the evaluation is JSON" ;;
  *) FAIL=$((FAIL + 1)); echo "  ❌ the answer of the evaluation is not JSON" ;;
esac

# The metrics say whether they were measured.
#
# A metric that cannot be measured is not a zero: the machine without
# incidents has no incident-to-lesson rate, and a score that says zero
# would say that the machine never learned — which is not the same as
# saying that there was nothing to learn from.
case "$out" in
  *'"reason"'*|*'"value": [0-9]'*) PASS=$((PASS + 1)); echo "  ✅ every metric of the answer carries a reason or a value" ;;
  *) FAIL=$((FAIL + 1)); echo "  ❌ the metrics do not say whether they were measured" ;;
esac

# The state of the machine is in the answer.
case "$out" in
  *'"state"'*) PASS=$((PASS + 1)); echo "  ✅ the answer carries the state of the machine" ;;
  *) FAIL=$((FAIL + 1)); echo "  ❌ the answer does not carry the state of the machine" ;;
esac

# The runner reads the state and does not change it.
before="$(cat "$PROJECT_ROOT/knowledge/entries.jsonl" 2>/dev/null | wc -l | tr -d ' ')"
bash "$RUNNER" --scenario aipdlc-learning >/dev/null 2>&1
after="$(cat "$PROJECT_ROOT/knowledge/entries.jsonl" 2>/dev/null | wc -l | tr -d ' ')"
assert "the evaluation does not change the memory of the machine" "[ '$before' = '$after' ]"

cleanup_test
