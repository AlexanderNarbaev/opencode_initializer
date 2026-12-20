#!/usr/bin/env bash
# test_aipdlc_timer.sh — the memory travels both ways
#
# The memory is one memory, and the two places that hold it are the
# machine of the person and the cluster. The lessons that a person
# confirmed on the machine are the lessons of the cluster, and the
# lessons that a person confirmed in the cluster are the lessons of the
# machine.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=../test_lib.sh
source "$PROJECT_ROOT/tests/test_lib.sh"

SERVICE="$PROJECT_ROOT/src/systemd/opencode-aipdlc-sync.service"
TIMER="$PROJECT_ROOT/src/systemd/opencode-aipdlc-sync.timer"

assert "the timer of the memory is there" "[ -f '$TIMER' ]"
assert "the service of the memory is there" "[ -f '$SERVICE' ]"

# The memory travels both ways.
assert "the memory travels to the cluster and back" \
  "grep -q 'sync --direction pull' '$SERVICE' && grep -q 'sync --direction push' '$SERVICE'"

# The timer runs.
assert "the timer of the memory runs" \
  "grep -qE '^OnUnitActiveSec=|^OnCalendar=' '$TIMER'"

cleanup_test
