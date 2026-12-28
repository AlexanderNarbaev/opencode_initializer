#!/usr/bin/env bash
# test_wizard_registry.sh — the wizard offers what the registry holds.
#
# The wizard is the first thing a person sees, and it is the first
# thing that has to be right: it asks the questions, and the answers
# decide what the machine becomes.
#
# It used to name two routes in the code, while the registry held a
# third one - the token plan of Xiaomi, which was not renewed on this
# machine. A wizard that offers what the code names is a wizard that is
# out of date the moment the registry changes.
#
# It also used to offer every route of the catalog as if every one of
# them worked here. The catalog holds every provider that can be
# renewed; the machine holds the keys that were given to it. A route
# without a key is offered with that fact stated.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
WIZARD="$PROJECT_DIR/src/modes/interactive.sh"
REGISTRY="$PROJECT_DIR/src/data/providers.json"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

# The output of the wizard is written to a file, and the file is read.
#
# A pipeline that ends in "grep -q" stops the reader at the first
# match: the writer dies of the signal, and under "pipefail" the
# pipeline fails - so the check reports the opposite of what it found.
# The mirrors are not resolved in a test: the resolution asks the
# network eight times, and a check that has to answer the network is a
# check that waits for the network.
export SKIP_MIRROR_RESOLVE=true
wizard_home="$(mktemp -d)"
trap 'rm -rf "$wizard_home"' EXIT
export HOME="$wizard_home" WIZARD_PLAN_ONLY=true
while IFS= read -r name; do
  case "$name" in *_API_KEY|*_TOKEN_PLAN_KEY) unset "$name" ;; esac
done < <(compgen -e)
export SECRETS_FILE="$HOME/secrets.env" SETUP_CONF="$HOME/setup.conf"

echo "=== The wizard offers what the registry holds ==="

[ -f "$WIZARD" ] && pass "the wizard exists" || fail "the wizard exists"
[ -f "$REGISTRY" ] && pass "the registry exists" || fail "the registry exists"

# ── The routes come from the registry ──────────────────────────────────────
if grep -q 'PROVIDERS_JSON' "$WIZARD"; then
  pass "the wizard reads the registry of the providers"
else
  fail "the wizard reads the registry of the providers"
fi

# ── The routes are not named in the code ───────────────────────────────────
#
# The names of the routes are the names of the registry. A route that
# is named in the code is a route that the registry does not decide.
#
# The two names that are allowed here are the two that the wizard
# itself names in the fallback - the one case where the registry could
# not be read.
# The fallback - the one case where the registry could not be read - is
# the only place where a route is named in the code.
_fallback_block="$(awk '
  /_wiz_route_lines="minimax-coding-plan/ { inblock = 1 }
  inblock && /^fi$/ { inblock = 0; next }
  !inblock { print }
' "$WIZARD")"

_fallback_file="$(mktemp)"
printf '%s' "$_fallback_block" > "$_fallback_file"
if grep -qE 'minimax-coding-plan|deepseek' "$_fallback_file"; then
  fail "the routes are not named in the code"
else
  pass "the routes are not named in the code"
fi

if grep -q 'The registry could not be read' "$WIZARD"; then
  pass "the fallback of the registry says what it is"
else
  fail "the fallback of the registry says what it is"
fi

# ── The name of the variable of the key is the one of the registry ─────────
if grep -q '_wiz_key_env' "$WIZARD" && grep -q 'api_key_env' "$WIZARD"; then
  pass "the name of the variable of the key comes from the registry"
else
  fail "the name of the variable of the key comes from the registry"
fi

# ── A route without a key is offered with that fact stated ────────────────
if grep -q '_wiz_route_configured' "$WIZARD"; then
  pass "the wizard knows which routes have a key"
else
  fail "the wizard knows which routes have a key"
fi

if grep -q 'a key is needed' "$WIZARD"; then
  pass "a route without a key says so"
else
  fail "a route without a key says so"
fi

# ── The menu is a menu ─────────────────────────────────────────────────────
#
# The options are an array: the function that asks takes them as
# arguments, and a single string with newlines in it was printed as
# one option - so the menu showed a number against the first route and
# nothing against the others.
if grep -q '_wiz_choices=()' "$WIZARD"; then
  pass "the options of the menu are an array"
else
  fail "the options of the menu are an array"
fi

# ── The value of a variable is read by its name ────────────────────────────
#
# The indirect expansion of bash is not what it looks like: "${!name}"
# is the value of the variable whose name is held in "name" - so the key
# of a provider was never read, and every person who ran the wizard was
# asked for a key the machine already had.
# The comment that explains the trap names it - the code may not.
#
# Both forms are the trap: "${!name}" is the value of the variable
# whose name is held in "name", and "${!name:-}" is the same thing with
# a default that bash does not take.
if grep -vE '^\s*#' "$WIZARD" | grep -qE '\$\{![a-zA-Z_][a-zA-Z0-9_]*(:?[-=][^}]*)?\}'; then
  fail "the value of a variable is read by its name"
else
  pass "the value of a variable is read by its name"
fi

if grep -q '_wiz_var_value' "$WIZARD"; then
  pass "the value of a variable is read by a helper"
else
  fail "the value of a variable is read by a helper"
fi

# The name of a variable comes from the registry, so it is checked
# before it is used.
if grep -qE '\[A-Za-z_\]\*\)' "$WIZARD" && grep -q '\*\[!A-Za-z0-9_\]\*' "$WIZARD"; then
  pass "the name of a variable is checked before it is used"
else
  fail "the name of a variable is checked before it is used"
fi

# ── The key that is already on the machine is not asked for again ──────────
if grep -q '_wiz_secret_value' "$WIZARD"; then
  pass "the key that is already on the machine is read"
else
  fail "the key that is already on the machine is read"
fi

# ── The wizard runs ────────────────────────────────────────────────────────
#
# It is run with the answers of a person who pressed enter at every
# question. It has to reach the plan, which is what the person reads
# before anything changes.
output="$(printf '\n\n\n\n\n\n\n\n\n\n\n' \
  | WIZARD_PLAN_ONLY=true timeout 240 bash "$PROJECT_DIR/setup.sh" --interactive 2>&1 || true)"

_out_file="$(mktemp)"
printf '%s' "$output" > "$_out_file"

if grep -q 'Available routes' "$_out_file"; then
  pass "the wizard offers the routes"
else
  fail "the wizard offers the routes"
fi

if grep -q 'Routes without a key' "$_out_file"; then
  pass "the wizard separates the routes without a key"
else
  fail "the wizard separates the routes without a key"
fi

if grep -q 'Run this plan' "$_out_file"; then
  pass "the wizard reaches the plan"
else
  fail "the wizard reaches the plan"
fi

# The wizard must not die with an error of the shell.
#
# The run itself ends with the error of the machine - there is no
# terminal to give the password of the administrator in - and that is
# not the wizard's doing. What must not happen is the wizard dying of
# its own: an unbound variable, a syntax error, a failure in a line.
if grep -qE 'unbound variable|syntax error|invalid indirect expansion' "$_out_file"; then
  fail "the wizard does not die"
else
  pass "the wizard does not die"
fi

rm -f "$_fallback_file" "$_out_file"

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
