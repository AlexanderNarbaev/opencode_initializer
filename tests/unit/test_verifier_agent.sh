#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_verifier_agent.sh — the independent verifier.
#
# The complaint this answers is about a review that is not independent: the
# same agent that wrote the change explains it, and the explanation is part
# of the same reasoning that produced the mistake. A verifier that sees
# only the result and the contract has to check the result against the
# contract, and it cannot argue its way out of it.
#
# The properties:
#
#   1. The verifier exists in the generated configuration and in the
#      template.
#   2. It cannot write. If it could write, it would fix the problem
#      instead of reporting it - and the report is the thing that is
#      wanted.
#   3. It can run the tests. A verifier that cannot run the tests can
#      only read the code, and a test that fails is the strongest thing
#      it could say.
#   4. The shell is denied by default: the general rule comes first and
#      the specific permissions come last, because the lookup takes the
#      last match.
#   5. It cannot read the environment files that hold the keys.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

GENERATOR="$PROJECT_DIR/src/lib/18-opencode-json.sh"
TEMPLATE="$PROJECT_DIR/src/data/opencode.global.template.json"

# ── T1: the verifier is defined ──────────────────────────────────────────
if grep -q '"verifier": {' "$GENERATOR" 2>/dev/null; then
  pass "the generator defines the verifier"
else
  fail "the generator does not define the verifier"
fi

if jq -e '.agents.verifier' "$TEMPLATE" >/dev/null 2>&1; then
  pass "the template defines the verifier"
else
  fail "the template does not define the verifier"
fi

# ── T2: it cannot write ──────────────────────────────────────────────────
#
# A verifier that could write would fix the problem instead of reporting
# it, and the report is the thing that is wanted.
write_rules="$(jq -r '[.agents.verifier.permissions[]? | select(.action == "write" or .action == "edit" or .action == "patch") | .effect] | join(",")' "$TEMPLATE" 2>/dev/null)"
if [ "$write_rules" = "deny,deny,deny" ] || [ "$write_rules" = "deny,deny" ]; then
  pass "the verifier cannot write"
else
  fail "the verifier can write (it says $write_rules)"
fi

# The shell: denied in general, allowed for the tests.
bash_default="$(jq -r '[.agents.verifier.permissions[]? | select(.action == "bash" and .resource == "*") | .effect] | first // "missing"' "$TEMPLATE" 2>/dev/null)"
if [ "$bash_default" = "deny" ]; then
  pass "the shell is denied by default for the verifier"
else
  fail "the shell is not denied by default for the verifier (it says $bash_default)"
fi

# ── T3: it can run the tests ─────────────────────────────────────────────
#
# A verifier that cannot run the tests can only read the code, and a test
# that fails is the strongest thing it could say.
runners="$(jq -r '[.agents.verifier.permissions[]? | select(.action == "bash" and .resource != "*" and .effect == "allow") | .resource] | join(" ")' "$TEMPLATE" 2>/dev/null)"
missing=""
for runner in "npm test *" "cargo test *" "go test *" "python3 *test*" "bash tests/*"; do
  case "$runners" in
    *"$runner"*) ;;
    *) missing="$missing [$runner]" ;;
  esac
done
if [ -z "$missing" ]; then
  pass "the verifier can run the tests"
else
  fail "the verifier cannot run:$missing"
fi

# ── T4: the order of the rules ───────────────────────────────────────────
#
# OpenCode takes the LAST rule that matches, so the general rule has to
# come before the specific ones. A configuration with the opposite order
# denies the tests as well.
first_general="$(jq -r '[.agents.verifier.permissions[]? | select(.action == "bash" and .resource == "*") | .effect] | first // ""' "$TEMPLATE" 2>/dev/null)"
general_index="$(jq -r '[.agents.verifier.permissions[]? | select(.action == "bash" and .resource == "*")] | length' "$TEMPLATE" 2>/dev/null)"
specific_index="$(jq -r '[.agents.verifier.permissions[]? | select(.action == "bash" and .resource != "*")] | length' "$TEMPLATE" 2>/dev/null)"
if [ "$general_index" -ge 1 ] && [ "$specific_index" -ge 1 ]; then
  general_pos="$(jq -r '[.agents.verifier.permissions[] | select(.action == "bash" and .resource == "*")] | index(.) // 0' "$TEMPLATE" 2>/dev/null || echo 0)"
  # The general rule has to be before the specific ones.
  general_at="$(jq -r '.agents.verifier.permissions | to_entries | map(select(.value.action == "bash" and .value.resource == "*")) | .[0].key // -1' "$TEMPLATE" 2>/dev/null)"
  specific_at="$(jq -r '.agents.verifier.permissions | to_entries | map(select(.value.action == "bash" and .value.resource != "*")) | .[-1].key // -1' "$TEMPLATE" 2>/dev/null)"
  if [ "$general_at" -ge 0 ] && [ "$specific_at" -gt "$general_at" ]; then
    pass "the general rule comes before the specific ones"
  else
    fail "the rule order is wrong (general at $general_at, specific at $specific_at)"
  fi
else
  fail "the verifier has no shell rules to order"
fi

# ── T5: it cannot read the keys ──────────────────────────────────────────
env_rules="$(jq -r '[.agents.verifier.permissions[]? | select(.action == "read" and (.resource == "*.env" or .resource == "*.env.*")) | .effect] | join(",")' "$TEMPLATE" 2>/dev/null)"
if [ -n "$env_rules" ] && [ "$env_rules" = "deny,deny" ]; then
  pass "the verifier cannot read the environment files"
else
  fail "the verifier can read the environment files (it says $env_rules)"
fi

# ── T6: it is reachable ──────────────────────────────────────────────────
#
# An agent that nothing can call is a definition, not a tool.
if grep -q '"verifier": "allow"' "$GENERATOR" 2>/dev/null; then
  pass "the orchestrator may call the verifier"
else
  fail "the orchestrator may not call the verifier"
fi

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
