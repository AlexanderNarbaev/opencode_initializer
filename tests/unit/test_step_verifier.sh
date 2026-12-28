#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_step_verifier.sh — the second run is not the same as the
# first run.
#
# The complaint this answers: a bootstrapper is run twice, the second run
# skips everything because the progress file says the steps are done, and
# the machine is left in a state the user did not ask for - because the tool
# they removed is still missing and the installer never noticed.
#
# The marker says that a step finished once. It says nothing about whether
# the result is still on the machine. The verifier answers the second
# question, and the step is skipped only when both answers are yes.
#
# The properties:
#
#   1. A step whose artifact is gone runs again.
#   2. A step whose artifact is there is skipped.
#   3. A step with nothing to check is skipped - the verifier must not make
#      every step re-runnable.
#   4. The verifier asks about the presence of an artifact, never about
#      whether a service is running. A machine with a stopped daemon is a
#      machine with the software installed, and re-installing it because the
#      daemon is down is its own kind of wrong.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
CORE="$PROJECT_DIR/src/lib/00-core.sh"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

SANDBOX="$(mktemp -d)"
cleanup() { rm -rf "$SANDBOX"; }
trap cleanup EXIT

export HOME="$SANDBOX/home" SKIP_MIRROR_RESOLVE=true
mkdir -p "$HOME/.cache/opencode-setup"
export PROGRESS="$HOME/.cache/opencode-setup/progress"

# shellcheck source=/dev/null
source "$PROJECT_DIR/src/lib/helpers.sh" 2>/dev/null || true
# shellcheck source=/dev/null
source "$CORE" 2>/dev/null || true
set +e

# ── T1: the verifier exists ───────────────────────────────────────────────
if declare -f _step_verifier >/dev/null 2>&1; then
  pass "the verifier is defined"
else
  fail "the verifier is missing"
fi

# ── T2: a step with nothing to check says so ─────────────────────────────
# It has to answer "nothing to check" rather than "not there", otherwise
# every step without an artifact would re-run on every run.
rc=0; _step_verifier step_a_key_that_does_not_exist || rc=$?
if [ "$rc" = "2" ]; then
  pass "a step with nothing to check answers that it has nothing to check"
else
  fail "a step with nothing to check answered $rc instead of 2"
fi

# ── T3: a step whose artifact is there is skipped ────────────────────────
# The system packages are installed when the package manager exists, and
# every Linux machine has one.
rc=0; _step_verifier step_system || rc=$?
if [ "$rc" = "0" ]; then
  pass "a step whose artifact is there is skipped"
else
  fail "a step whose artifact is there answered $rc instead of 0"
fi

# ── T4: a step whose artifact is gone runs again ─────────────────────────
# The OpenCode CLI is not installed on a machine that never had it, so the
# marker is there and the artifact is not.
saved_path="$PATH"
mkdir -p "$SANDBOX/bin"
for utility in cat date grep rm; do
  ln -s "$(command -v "$utility")" "$SANDBOX/bin/$utility"
done
PATH="$SANDBOX/bin"
echo "step_opencode" > "$PROGRESS"
rc=0; _step_verifier step_opencode || rc=$?
if [ "$rc" = "1" ]; then
  pass "a step whose artifact is gone runs again"
else
  fail "a step whose artifact is gone answered $rc instead of 1"
fi

# ── T5: the skip decision uses both answers ──────────────────────────────
# The marker alone is not enough: the artifact has to be there too.
echo "step_opencode" > "$PROGRESS"
if _step_skip "step_opencode" "OpenCode CLI" >/dev/null 2>&1; then
  fail "the step was skipped although its artifact is gone"
else
  pass "the step runs again although the marker says it is done"
fi

# The marker alone is also not enough to make it run: without the marker the
# step runs whatever the state is.
rm -f "$PROGRESS"
if _step_skip "step_opencode" "OpenCode CLI" >/dev/null 2>&1; then
  fail "the step was skipped without a marker"
else
  pass "the step runs when there is no marker"
fi

PATH="$saved_path"
# Both together: skipped.
echo "step_system" > "$PROGRESS"
if _step_skip "step_system" "System packages" >/dev/null 2>&1; then
  pass "the step is skipped when the marker is there and the artifact is too"
else
  fail "the step was not skipped although marker and artifact are both there"
fi

# ── T6: the verifier asks about presence, not about a running service ────
#
# The OpenCode configuration is a file. Its presence says the configuration
# was generated; nothing about it says whether a daemon is running, and the
# verifier must not go looking for one.
echo "step_json" > "$PROGRESS"
rc=0; _step_verifier step_json || rc=$?
if [ "$rc" = "1" ]; then
  pass "a configuration file that is absent means the step runs again"
else
  fail "a configuration file that is absent answered $rc instead of 1"
fi

mkdir -p "$HOME/.config/opencode"

# A configuration that carries nothing is a configuration that is not
# there as far as the step is concerned: the step ran, and the machine
# had a configuration without an agent, without a rule and without a
# limit on the providers — and the file looked complete.
printf '{}\n' > "$HOME/.config/opencode/opencode.json"
rc=0; _step_verifier step_json || rc=$?
if [ "$rc" = "1" ]; then
  pass "a configuration that carries nothing means the step runs again"
else
  fail "a configuration that carries nothing answered $rc instead of 1"
fi

# A configuration that carries the agents, the limit on the providers
# and the permissions of the agents is the configuration the step
# makes.
cat > "$HOME/.config/opencode/opencode.json" <<'COMPLETE_CONFIG'
{
  "agents": {"build": {"mode": "primary", "permissions": [{"action": "edit", "resource": "*", "effect": "allow"}]}},
  "policies": [{"action": "provider.use", "resource": "deepseek", "effect": "allow"}]
}
COMPLETE_CONFIG
rc=0; _step_verifier step_json || rc=$?
if [ "$rc" = "0" ]; then
  pass "a complete configuration means the step is skipped"
else
  fail "a complete configuration answered $rc instead of 0"
fi

# ── T7: every verifier entry names a real artifact ───────────────────────
#
# A verifier that checks something that does not exist would either always
# answer "gone" - so every run reinstalls everything - or always answer
# "there" - so a missing tool is never noticed. The check is that the
# commands and paths the verifier names are the ones the project actually
# installs.
verifier_body="$(sed -n '/^_step_verifier()/,/^}/p' "$CORE")"
for artifact in docker node python3 go java cargo dotnet opencode trivy; do
  if grep -q "command -v $artifact" <<< "${verifier_body}"; then
    pass "the verifier checks for $artifact"
  else
    fail "the verifier does not check for $artifact"
  fi
done

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
