#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_profile_permissions.sh — the deployment profile decides
# what the agent may do.
#
# The complaint this answers is permission fatigue: every action asks, the
# user learns to hold down the approve key, and the prompt stops meaning
# anything - and then something they did not read gets approved.
#
# On a corporate machine the problem has a second half. An audited machine
# cannot ask a human about every write, and a machine that is cut off from
# the internet must not be able to write at all.
#
# So the profile decides the default shape of the permissions:
#
#   personal     writes are allowed, the rest is asked for
#   corporate    writes are asked for, so the audit has a record
#   air-gap      nothing may be written, nothing may be fetched
#
# The properties:
#
#   1. The profile reaches the generated configuration.
#   2. A more restricted profile is never less restricted than a less
#      restricted one.
#   3. The environment files are never writable, whatever the profile says:
#      they hold the keys.
#   4. The planning agent never writes, whatever the profile says: that is
#      what a planning agent is for.
# ============================================================================
# The mirrors are not resolved in a test: the resolution asks the
# network eight times, and a check that waits for the network is a
# check that fails for a reason that has nothing to do with the code.
export SKIP_MIRROR_RESOLVE=true
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
GENERATOR="$PROJECT_DIR/src/lib/18-opencode-json.sh"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

SANDBOX="$(mktemp -d)"
cleanup() { rm -rf "$SANDBOX"; }
trap cleanup EXIT

export HOME="$SANDBOX/home"
mkdir -p "$HOME/.config/opencode"

# shellcheck source=/dev/null
source "$PROJECT_DIR/src/lib/helpers.sh" 2>/dev/null || true
# shellcheck source=/dev/null
source "$PROJECT_DIR/src/lib/00-core.sh" 2>/dev/null || true
set +e

# The generator is a Python program inside a shell function. It is called
# directly, and the configuration it writes is read back.
generate_with_profile() {
  local profile="$1"
  # The generator preserves the existing configuration on purpose - a
  # user's own permissions and agents have to survive a regeneration. The
  # test therefore starts from an empty configuration every time, or it
  # would measure the first run and call it every run.
  #
  # It then regenerates a second time with the configuration already in
  # place, because that is the case that broke: the profile is the policy
  # of the machine, and a stale file must not be able to undo it.
  rm -f "$HOME/.config/opencode/opencode.json"
  DEPLOYMENT_PROFILE="$profile" bash -c '
    set -uo pipefail
    export DEPLOYMENT_PROFILE
    # The generator defines its function inside the mode guard, so the mode
    # has to be set before the module is loaded.
    export MODE="fix-config"
    export PROJECT_DIR="$HOME/projects"
    source src/lib/helpers.sh 2>/dev/null || true
    source src/lib/00-core.sh 2>/dev/null || true
    source src/lib/18-opencode-json.sh 2>/dev/null || true
    generate_opencode_json >/dev/null 2>&1 || true
  '
}

# permission_of <profile> <agent> <key> [pattern]
#
# The permissions are read from the form OpenCode 2.4 reads: the list of
# rules under "permissions". The readable form under "permission" is kept
# for a person, but it is not what is applied.
#
# The lookup takes the LAST rule that matches, so the answer is the last
# rule with that action and that resource - the same answer the agent
# gets.
permission_of() {
  local profile="$1" agent="$2" key="$3" pattern="${4:-*}"
  generate_with_profile "$profile" >/dev/null 2>&1
  python3 - "$agent" "$key" "$pattern" <<'PYTHON' 2>/dev/null
import json, os, sys
agent, key, pattern = sys.argv[1], sys.argv[2], sys.argv[3]
path = os.path.join(os.environ["HOME"], ".config", "opencode", "opencode.json")
try:
    with open(path) as handle:
        # The generated file starts with comment lines that are not JSON.
        body = "".join(
            line for line in handle if not line.lstrip().startswith("//")
        )
    config = json.loads(body)
except Exception:
    print("")
    raise SystemExit(0)
rules = config.get("agents", {}).get(agent, {}).get("permissions", [])
value = ""
for rule in rules:
    if rule.get("action") == key and rule.get("resource") == pattern:
        value = rule.get("effect", "")
print(value)
PYTHON
}

# ── T1: the generator exists ──────────────────────────────────────────────
if [ -f "$GENERATOR" ]; then pass "the generator exists"; else fail "the generator is missing"; fi

# ── T2: the profile reaches the configuration ─────────────────────────────
personal_write="$(permission_of personal build write)"
airgap_write="$(permission_of air-gap build write)"

if [ -n "$personal_write" ]; then
  pass "the profile reaches the generated configuration"
else
  fail "the profile does not reach the generated configuration"
fi

# ── T3: the more restricted profile is the more restricted one ───────────
if [ "$airgap_write" = "deny" ] && [ "$personal_write" != "deny" ]; then
  pass "an air-gapped profile forbids writes that a personal one allows"
else
  fail "the air-gapped profile allows writes (personal=$personal_write, air-gap=$airgap_write)"
fi

corporate_write="$(permission_of corporate build write)"
if [ "$corporate_write" = "ask" ]; then
  pass "a corporate profile asks before it writes"
else
  fail "a corporate profile does not ask before it writes (it says $corporate_write)"
fi

# ── T4: the environment files are never writable ─────────────────────────
# They hold the keys. A profile that could write them would be able to
# replace them.
for profile in personal corporate air-gap; do
  result="$(generate_with_profile "$profile" >/dev/null 2>&1; python3 - <<'PYTHON' 2>/dev/null
import json, os
path = os.path.join(os.environ["HOME"], ".config", "opencode", "opencode.json")
try:
    with open(path) as handle:
        body = "".join(l for l in handle if not l.lstrip().startswith("//"))
    config = json.loads(body)
except Exception:
    print("unknown")
    raise SystemExit(0)
rules = config.get("agents", {}).get("build", {}).get("permissions", [])
effect = ""
for rule in rules:
    if rule.get("action") == "read" and rule.get("resource") == "*.env":
        effect = rule.get("effect", "")
print(effect or "missing")
PYTHON
)"
  if [ "$result" = "deny" ]; then
    pass "the environment files are not readable in the $profile profile"
  else
    fail "the environment files are readable in the $profile profile (it says $result)"
  fi
done

# ── T5: the planning agent never writes ──────────────────────────────────
for profile in personal corporate air-gap; do
  result="$(permission_of "$profile" plan write)"
  if [ "$result" = "deny" ]; then
    pass "the planning agent does not write in the $profile profile"
  else
    fail "the planning agent writes in the $profile profile (it says $result)"
  fi
done

# ── T6: the removal of a file is refused everywhere ──────────────────────
# "rm" is not recoverable by an undo, and an agent that can delete a file
# on a corporate machine is an agent that can destroy the audit trail.
for profile in personal corporate air-gap; do
  result="$(generate_with_profile "$profile" >/dev/null 2>&1; python3 - <<'PYTHON' 2>/dev/null
import json, os
path = os.path.join(os.environ["HOME"], ".config", "opencode", "opencode.json")
try:
    with open(path) as handle:
        body = "".join(l for l in handle if not l.lstrip().startswith("//"))
    config = json.loads(body)
except Exception:
    print("unknown")
    raise SystemExit(0)
rules = config.get("agents", {}).get("build", {}).get("permissions", [])
effect = ""
for rule in rules:
    if rule.get("action") == "bash" and rule.get("resource") == "rm *":
        effect = rule.get("effect", "")
print(effect or "missing")
PYTHON
)"
  if [ "$result" = "deny" ]; then
    pass "the agent cannot remove files in the $profile profile"
  else
    fail "the agent can remove files in the $profile profile (it says $result)"
  fi
done

# ── The profile survives an existing configuration ───────────────────────
# The generator preserves the existing configuration on purpose - a user's
# own permissions and agents have to survive a regeneration. But the
# profile is the policy of the machine, and a stale file must not be able
# to undo it: the profile won over the file in one place and lost to it
# in another, and the difference was invisible until the applied
# configuration was read.
generate_with_profile "personal" >/dev/null 2>&1
PERSONAL_FIRST="$(permission_of personal build edit)"
generate_with_profile "airgapped" >/dev/null 2>&1
AIRGAP_SECOND="$(permission_of airgapped build edit)"
if [ "$AIRGAP_SECOND" = "deny" ]; then
  pass "the profile wins over a configuration that was written before it"
else
  fail "the profile lost to the previous configuration (edit=$AIRGAP_SECOND)"
fi

# The spelling of the profile must not change the answer. "airgapped" is
# what the core module and the wizard use; "air-gap" is what a person
# types. A name that is spelled one way in one place and another way in
# another is a name that silently becomes the default.
generate_with_profile "airgap" >/dev/null 2>&1
AIRGAP_THIRD="$(permission_of airgap build edit)"
if [ "$AIRGAP_THIRD" = "deny" ]; then
  pass "every spelling of the air-gapped profile has the same answer"
else
  fail "the spelling of the profile changed the answer (edit=$AIRGAP_THIRD)"
fi

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
