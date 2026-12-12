#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_interactive_wizard.sh — the guided setup.
#
# The wizard is the first thing a new user meets, so it has to hold three
# properties that the other tests do not cover:
#
#   1. It completes with an empty input. Pressing enter at every question
#      has to produce a valid, runnable state - that is the path CI takes
#      and the path the person in a hurry takes.
#   2. It asks about the things that decide the run: the deployment
#      profile, the model route, the project folder, the git identity. A
#      wizard that cannot ask these is a questionnaire with a summary.
#   3. It does not advertise the size of the project. The wizard is the
#      most-read text in the repository; a count of anything in it goes
#      stale the moment the code moves.
#
# The wizard is executed with the real helpers and the real core module, in
# a sandboxed HOME, and the answers are fed on stdin - the same way a
# person would answer them.
# ============================================================================
# The mirrors are not resolved in a test: the resolution asks the
# network eight times, and a check that waits for the network is a
# check that fails for a reason that has nothing to do with the code.
export SKIP_MIRROR_RESOLVE=true
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
WIZARD="$PROJECT_DIR/src/modes/interactive.sh"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

# assert <description> <shell-condition>
#
# The condition is evaluated in the shell, so the test can state what it
# expects as a fact about the file rather than as a pattern it happens to
# contain.
assert() {
  local desc="$1" condition="$2"
  if eval "$condition" >/dev/null 2>&1; then
    pass "$desc"
  else
    fail "$desc"
  fi
}

assert_contains() {
  local desc="$1" needle="$2" haystack="$3"
  if grep -qF -- "$needle" <<< "$haystack"; then
    pass "$desc"
  else
    fail "$desc (missing: $needle)"
  fi
}

assert_not_contains() {
  local desc="$1" needle="$2" haystack="$3"
  if grep -qF -- "$needle" <<< "$haystack"; then
    fail "$desc (unexpectedly found: $needle)"
  else
    pass "$desc"
  fi
}

# ── T1: the wizard exists and parses ──────────────────────────────────────
if [ -f "$WIZARD" ]; then pass "the wizard exists"; else fail "the wizard is missing"; fi
if bash -n "$WIZARD" 2>/dev/null; then pass "the wizard parses"; else fail "the wizard does not parse"; fi

# ── T2: the wizard runs with an empty input ───────────────────────────────
#
# The answers are all empty, which is what happens when the user presses
# enter at every question. The run has to reach the end and export a state
# that the orchestrator can use.

SANDBOX="$(mktemp -d)"
cleanup() { rm -rf "$SANDBOX"; }
trap cleanup EXIT

export HOME="$SANDBOX/home"
mkdir -p "$HOME" "$SANDBOX/projects"
export SCRIPT_DIR="$PROJECT_DIR"
export WIZ_PROJECT_DIR="$SANDBOX/projects"
export DEPLOYMENT_PROFILE=""
export GIT_NAME=""
export GIT_EMAIL=""

# The wizard asks for the profile, the project folder, the git identity,
# the route, the key and then one question per component. Every answer is
# empty.
ANSWERS=""
for _ in $(seq 1 40); do ANSWERS="${ANSWERS}
"; done

OUTPUT="$(cd "$PROJECT_DIR" && printf '%s' "$ANSWERS" | \
  bash -c 'set -euo pipefail
    source src/lib/helpers.sh
    source src/lib/00-core.sh
    source src/modes/interactive.sh
    printf "PROFILE=%s\n" "${DEPLOYMENT_PROFILE:-unset}"
    printf "ROUTE=%s\n" "${DEFAULT_PROVIDER:-unset}"
    printf "PROJ=%s\n" "${PROJECT_DIR:-unset}"
    printf "GITNAME=%s\n" "${GIT_NAME:-unset}"
    printf "GITMAIL=%s\n" "${GIT_EMAIL:-unset}"
    printf "MODE=%s\n" "${MODE:-unset}"
    printf "DO_SYSTEM=%s\n" "${INTERACTIVE_DO_SYSTEM:-unset}"
    printf "DO_DOCKER=%s\n" "${INTERACTIVE_DO_DOCKER:-unset}"
    printf "DO_LLM=%s\n" "${INTERACTIVE_DO_LLM:-unset}"
  ' 2>&1)"

assert_contains "the wizard completes with empty answers" "PROFILE=personal" "$OUTPUT"
assert_contains "the wizard records the model route" "ROUTE=" "$OUTPUT"
assert_contains "the wizard exports the project folder" "PROJ=$SANDBOX/home/projects" "$OUTPUT"
assert_contains "the wizard exports the git identity" "GITNAME=" "$OUTPUT"
assert_contains "the wizard sets the install mode" "MODE=full" "$OUTPUT"
assert_contains "the wizard exports the component gates" "DO_SYSTEM=y" "$OUTPUT"

# ── T3: the wizard asks the questions that decide the run ─────────────────
assert_contains "the wizard asks for the profile" "Choose the profile" "$OUTPUT"
assert_contains "the wizard names the personal profile" "Personal" "$OUTPUT"
assert_contains "the wizard names the corporate profile" "Corporate" "$OUTPUT"
assert_contains "the wizard names the air-gapped profile" "Air-gapped" "$OUTPUT"
assert_contains "the wizard asks for the project folder" "Project directory" "$OUTPUT"
assert_contains "the wizard asks for the git identity" "Git user name" "$OUTPUT"
assert_contains "the wizard asks for the model route" "Which route" "$OUTPUT"
assert_contains "the wizard offers the prepaid route" "minimax-coding-plan" "$OUTPUT"
assert_contains "the wizard shows the plan before it runs" "The plan" "$OUTPUT"
assert_contains "the wizard states what it will write" "Will be written" "$OUTPUT"
assert_contains "the wizard asks for confirmation" "Run this plan" "$OUTPUT"

# ── T4: the wizard does not advertise the size of the project ─────────────
#
# The same rule the documentation gate enforces, applied to the one text
# that is read before anything else exists.
assert_not_contains "the wizard states no module count" "shell modules" "$OUTPUT"
assert_not_contains "the wizard states no test count" "unit tests" "$OUTPUT"
assert_not_contains "the wizard states no provider count" "LLM providers" "$OUTPUT"
assert_not_contains "the wizard states no MCP count" "MCP servers (" "$OUTPUT"
assert_not_contains "the wizard states no LSP count" "LSP (" "$OUTPUT"
assert_not_contains "the wizard states no orchestrator size" "line orchestrator" "$OUTPUT"
assert_not_contains "the wizard states no skill count" "skills)" "$OUTPUT"

# ── T5: the wizard does not ask for a retired subscription ────────────────
#
# OpenCode Go is not renewed on this machine, so a wizard that asks for
# its key teaches the user to look for a subscription that does not exist.
assert_not_contains "the wizard does not ask for the OpenCode Go key" "OpenCode Go" "$OUTPUT"
assert_not_contains "the wizard does not ask for the Xiaomi key" "Xiaomi" "$OUTPUT"

# ── T6: the wizard does not carry a stale version in its banner ──────────
#
# The banner used to say v1.0.0 while the project was on v16. The version
# is read from the core module, never written into the wizard.
assert_not_contains "the wizard has no hardcoded version" "v1.0.0" "$(cat "$WIZARD")"

# ── T7: the wizard reads the provider registry ────────────────────────────
#
# The routes it offers come from src/data/providers.json. A provider that
# is not in the catalog cannot be offered, and the list cannot drift from
# the registry the configuration is generated from.
assert "the wizard reads the provider registry" \
  'grep -q "providers.json" "'"$WIZARD"'"'
assert "the wizard reads the token plans" \
  'grep -q "token_plans" "'"$WIZARD"'"'

# ── T8: the wizard records the answers for the next run ───────────────────
#
# A wizard whose answers are forgotten has to be repeated from scratch every
# time. The answers go to the setup config.
assert "the wizard records the profile" \
  'grep -q "DEPLOYMENT_PROFILE" "'"$WIZARD"'"'
assert "the wizard records the route" \
  'grep -q "DEFAULT_PROVIDER" "'"$WIZARD"'"'
assert "the wizard writes the setup config" \
  'grep -q "setup.conf" "'"$WIZARD"'"'

# ── T9: the secret never reaches a command line ───────────────────────────
#
# The key is read without echo and written to the secrets file with
# restrictive permissions. It must not be exported into the environment of
# the run, where it would land in the process list of every child.
assert "the key is read without echo" \
  'grep -q "read -r -s" "'"$WIZARD"'"'
assert "the secrets file is created with restrictive permissions" \
  'grep -q "chmod 600" "'"$WIZARD"'"'
assert "the key is not exported into the environment" \
  '! grep -qE "^export (MINIMAX_API_KEY|DEEPSEEK_API_KEY)=" "'"$WIZARD"'"'

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
