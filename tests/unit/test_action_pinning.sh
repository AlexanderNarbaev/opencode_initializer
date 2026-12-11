#!/usr/bin/env bash
# test_action_pinning.sh — every action in the workflows is pinned to a commit.
#
# A tag is a name that can be moved. The workflows of this project run
# with the permissions of the repository, so the thing that runs there
# is the thing that has to be known.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
GATE="$PROJECT_DIR/scripts/check-action-pinning.sh"
WORKFLOW_DIR="$PROJECT_DIR/.github/workflows"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== Action pinning ==="

[ -f "$GATE" ] && pass "the gate exists" || fail "the gate exists"
[ -x "$GATE" ] && pass "the gate is executable" || fail "the gate is executable"

# ── The gate passes on the workflows of this repository ───────────────────
if bash "$GATE" >/dev/null 2>&1; then
  pass "the workflows of this repository are pinned"
else
  fail "the workflows of this repository are pinned"
fi

# ── The gate fails when an action is named by a tag ───────────────────────
sandbox="$(mktemp -d /tmp/action-pinning.XXXXXX)"
mkdir -p "$sandbox/.github/workflows"
printf 'jobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n' \
  > "$sandbox/.github/workflows/test.yml"

# The gate reads the workflows of the project it is in, so the sandbox
# is checked by a copy of the gate that points at it.
sed "s|PROJECT_DIR=\"\$(dirname \"\$SCRIPT_DIR\")\"|PROJECT_DIR=\"$sandbox\"|" "$GATE" \
  > "$sandbox/gate.sh"
chmod +x "$sandbox/gate.sh"

if bash "$sandbox/gate.sh" >/dev/null 2>&1; then
  fail "an action named by a tag is rejected"
else
  pass "an action named by a tag is rejected"
fi

# ── The gate accepts an action that is pinned ─────────────────────────────
printf 'jobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262 # v4\n' \
  > "$sandbox/.github/workflows/test.yml"

if bash "$sandbox/gate.sh" >/dev/null 2>&1; then
  pass "an action that is pinned is accepted"
else
  fail "an action that is pinned is accepted"
fi

rm -rf "$sandbox"

# ── Every action of the repository is pinned ──────────────────────────────
unpinned=0
for workflow in "$WORKFLOW_DIR"/*.yml; do
  [ -f "$workflow" ] || continue
  while IFS= read -r line; do
    case "$line" in
      *uses:*) ;;
      *) continue ;;
    esac
    case "$line" in
      *'uses: ./'*|*'uses: docker://'*) continue ;;
    esac
    reference="$(printf '%s' "$line" | sed 's/.*uses:[[:space:]]*//' | sed 's/[[:space:]]*#.*$//' | tr -d '"'"'"' ')"
    [ -n "$reference" ] || continue
    # The match is written to a file and read from it: a pipe into
    # "grep -q" cuts the producer off, and the exit status of the
    # pipeline is then the status of the match and not the status of
    # what was matched.
    if ! printf '%s' "$reference" | grep -E '@[a-f0-9]{40}$' >/dev/null; then
      unpinned=$((unpinned + 1))
    fi
  done < "$workflow"
done
[ "$unpinned" -eq 0 ] && pass "no action of the repository is named by a tag" \
  || fail "no action of the repository is named by a tag ($unpinned found)"

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
