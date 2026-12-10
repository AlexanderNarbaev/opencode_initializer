#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_config_shape.sh — the shape of the configuration has to be
# the shape OpenCode reads.
#
# This is the test for a defect that cost more than it looked like. The
# generator wrote the agents under the key "agent"; OpenCode 2.4 reads
# "agents" and ignores the singular form. The file looked complete, the
# checks passed, and the agent behaved as if none of it was there - no
# permissions, no models, no prompts.
#
# The same is true of "enabled_providers": OpenCode 2.4 does not read it.
# The policy list is what is enforced, so a configuration without one has
# no limit on which provider the agent may call.
#
# The properties:
#
#   1. The generated configuration has "agents", not "agent".
#   2. The generated configuration has a policy list.
#   3. The policy list denies by default and allows the configured
#      providers - a deny without an allow stops everything, and an allow
#      without a deny allows everything.
#   4. The template and the repository configuration agree.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

# ── T1: the shape of the two configuration files ─────────────────────────
#
# The two are the ones that reach a machine: the repository configuration
# and the template that is rendered over the global one.
for cfg in "$PROJECT_DIR/opencode.json" "$PROJECT_DIR/src/data/opencode.global.template.json"; do
  name="$(basename "$cfg")"

  if [ ! -f "$cfg" ]; then
    fail "$name is missing"
    continue
  fi

  if jq -e 'has("agent")' "$cfg" >/dev/null 2>&1; then
    fail "$name uses the deprecated \"agent\" key, which OpenCode 2.4 ignores"
  else
    pass "$name does not use the deprecated \"agent\" key"
  fi

  if jq -e 'has("agents")' "$cfg" >/dev/null 2>&1; then
    pass "$name has the \"agents\" key that OpenCode 2.4 reads"
  else
    fail "$name has no \"agents\" key"
  fi

  if jq -e 'has("policies")' "$cfg" >/dev/null 2>&1; then
    pass "$name has a policy list"
  else
    fail "$name has no policy list"
  fi
done

# ── T2: the policy list denies by default and allows the configured ones ─
#
# A deny without an allow stops everything, including the model the
# configuration names. An allow without a deny allows every provider,
# which is the thing the policy list exists to prevent.
for cfg in "$PROJECT_DIR/opencode.json" "$PROJECT_DIR/src/data/opencode.global.template.json"; do
  name="$(basename "$cfg")"
  [ -f "$cfg" ] || continue

  if jq -e '[.policies[]? | select(.resource == "*" and .effect == "deny")] | length > 0' "$cfg" >/dev/null 2>&1; then
    pass "$name denies every provider by default"
  else
    fail "$name does not deny every provider by default"
  fi

  # Every provider the configuration names has to be allowed somewhere, or
  # the agent cannot use the model it was given.
  missing=""
  for prov in $(jq -r '.enabled_providers[]?' "$cfg" 2>/dev/null); do
    if ! jq -e --arg p "$prov" '[.policies[]? | select(.resource == $p and .effect == "allow")] | length > 0' "$cfg" >/dev/null 2>&1; then
      missing="$missing $prov"
    fi
  done
  if [ -z "$missing" ]; then
    pass "$name allows every provider it names"
  else
    fail "$name does not allow:$missing"
  fi
done

# ── T2b: the agents carry the permission form that is applied ───────────
#
# "permissions" is the list of rules OpenCode 2.4 reads. The older form -
# a "permission" object keyed by the kind of action - is not read at all,
# and a configuration that used it carried no permissions: the agent
# could do everything, and the file looked complete.
for cfg in "$PROJECT_DIR/opencode.json" "$PROJECT_DIR/src/data/opencode.global.template.json"; do
  name="$(basename "$cfg")"
  [ -f "$cfg" ] || continue

  # The readable form may be there for a person. What matters is that
  # every agent that has one also has the applied form.
  stale="$(jq -r '[.agents // {} | to_entries[] | select(.value | has("permission")) | select(.value | has("permissions") | not) | .key] | join(",")' "$cfg" 2>/dev/null)"
  if [ -z "$stale" ]; then
    pass "$name gives every agent the applied permission form"
  else
    fail "$name has agents with only the readable form: $stale"
  fi
done

# ── T3: the generator writes the same shape ──────────────────────────────
#
# A generator that writes the deprecated key would undo the fix at the
# next install.
GENERATOR="$PROJECT_DIR/src/lib/18-opencode-json.sh"
if grep -q '"agents"' "$GENERATOR" 2>/dev/null; then
  pass "the generator writes the \"agents\" key"
else
  fail "the generator does not write the \"agents\" key"
fi

if grep -qE '"agent":' "$GENERATOR" 2>/dev/null; then
  fail "the generator still writes the deprecated \"agent\" key"
else
  pass "the generator does not write the deprecated \"agent\" key"
fi

if grep -q '"policies"' "$GENERATOR" 2>/dev/null; then
  pass "the generator writes a policy list"
else
  fail "the generator writes no policy list"
fi

if grep -q '"permissions"' "$GENERATOR" 2>/dev/null; then
  pass "the generator writes the \"permissions\" list"
else
  fail "the generator writes no \"permissions\" list"
fi

# ── T4: the gate keeps the shape ─────────────────────────────────────────
# A fact that can go stale needs a gate, or it goes stale.
GATE="$PROJECT_DIR/scripts/check-doc-counts.sh"
if grep -q 'has("agents")' "$GATE" 2>/dev/null; then
  pass "the gate checks the shape of the configuration"
else
  fail "the gate does not check the shape of the configuration"
fi

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
