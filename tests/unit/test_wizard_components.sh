#!/usr/bin/env bash
# test_wizard_components.sh — the wizard is driven by the registry, and
# it does not grow the file of the secrets.
#
# The wizard is the first thing a person sees, and the first thing that
# has to be right: it asks the questions, and the answers decide what
# the machine becomes.
#
# Two things were wrong:
#
#   * the components were named in the code, so a component that was
#     added to the project was not offered until the wizard was changed
#     too, and the two lists drifted apart;
#   * the file of the secrets was rewritten on every run, with the
#     value that was read from it - and a value that was written twice
#     grew with every run, until the file was so big that every
#     command of the machine failed with "argument list too long".
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
WIZARD="$PROJECT_DIR/src/modes/interactive.sh"
REGISTRY="$PROJECT_DIR/src/data/components.json"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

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

echo "=== The wizard is driven by the registry ==="

[ -f "$WIZARD" ] && pass "the wizard exists" || fail "the wizard exists"
[ -f "$REGISTRY" ] && pass "the registry of the components exists" || fail "the registry of the components exists"

# ── The registry is read ───────────────────────────────────────────────────
if grep -q 'COMPONENTS_JSON' "$WIZARD"; then
  pass "the wizard reads the registry of the components"
else
  fail "the wizard reads the registry of the components"
fi

# ── Every component of the registry has a variable and a title ────────────
if command -v jq >/dev/null 2>&1; then
  missing="$(jq -r '
    (.components // [])[]
    | select((.id // "") == "" or (.title // "") == ""
             or (.variable // "") == "" or (.description // "") == "")
    | .id' "$REGISTRY" 2>/dev/null)"
  if [ -z "$missing" ]; then
    pass "every component of the registry is complete"
  else
    fail "every component of the registry is complete ($missing)"
  fi

  # The variable of a component is unique: two components with the same
  # variable answer each other.
  dupes="$(jq -r '
    (.components // [])[] | (.variable // ("DO_" + (.id | ascii_upcase)))
    | select(. != null)' "$REGISTRY" 2>/dev/null | sort | uniq -d)"
  if [ -z "$dupes" ]; then
    pass "the variable of every component is its own"
  else
    fail "the variable of every component is its own ($dupes)"
  fi
fi

# ── The groups are asked in the order of the registry ─────────────────────
if grep -q '_wiz_group "\$_title"' "$WIZARD"; then
  pass "the groups are asked from the registry"
else
  fail "the groups are asked from the registry"
fi

# ── The plan shows the components of the registry ─────────────────────────
if grep -q '_wiz_show "\$_short"' "$WIZARD"; then
  pass "the plan shows the components of the registry"
else
  fail "the plan shows the components of the registry"
fi

# ── The plan reads the value of the variable that was set ─────────────────
#
# The indirect expansion of bash was used: "${!2}" is the value of the
# variable whose name is held in the second argument - and there is no
# variable called "2" - so every component of the plan was shown as
# "no" and the answer of the person was lost.
if grep -vE '^\s*#' "$WIZARD" | grep -qE '\$\{![0-9]'; then
  fail "the plan reads the value of the variable"
else
  pass "the plan reads the value of the variable"
fi

if grep -q '_wiz_var_value "\$2"' "$WIZARD"; then
  pass "the plan reads the value through the helper"
else
  fail "the plan reads the value through the helper"
fi

# ── The wizard runs, and the file of the secrets does not grow ────────────
#
# The file of the secrets is the one that grew: it was rewritten with
# the value that was read from it, and every run made it longer until
# every command of the machine failed with "argument list too long".
sandbox="$(mktemp -d /tmp/wizard-keys.XXXXXX)"
secrets="$sandbox/secrets.env"
printf 'MINIMAX_API_KEY=test-key-value\n' > "$secrets"

before="$(wc -c < "$secrets" | tr -d ' ')"

# The wizard is run three times: a file that grows with every run is a
# file that nobody notices until every command of the machine fails with
# "argument list too long".
for _run in 1 2 3; do
  SECRETS_FILE="$secrets" timeout 300 bash -c '
    printf "\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n" \
      | SECRETS_FILE="$1" WIZARD_PLAN_ONLY=true bash "$2" --interactive >/dev/null 2>&1
  ' _ "$secrets" "$PROJECT_DIR/setup.sh" || fail "wizard preview failed"
done

after="$(wc -c < "$secrets" | tr -d ' ')"

if [ "$before" = "$after" ]; then
  pass "the file of the secrets does not grow ($before bytes)"
else
  fail "the file of the secrets does not grow ($before -> $after)"
fi

# The key is still there, and it is still the key.
if grep -q '^MINIMAX_API_KEY=test-key-value$' "$secrets"; then
  pass "the key is still in the file"
else
  fail "the key is still in the file"
fi

# The mode of the file is restrictive.
mode="$(stat -c '%a' "$secrets" 2>/dev/null || stat -f '%Lp' "$secrets" 2>/dev/null || echo '')"
if [ "$mode" = "600" ]; then
  pass "the file of the secrets is readable by its owner only"
else
  fail "the file of the secrets is readable by its owner only ($mode)"
fi

# ── A value that was already too long is not read and not written ────────
#
# The file used to be rewritten with the value that was read from it,
# and a value that was written twice grew with every run.
sandbox2="$(mktemp -d /tmp/wizard-keys2.XXXXXX)"
secrets2="$sandbox2/secrets.env"
python3 -c "
import sys
key = 'sk-test-' + 'x' * 8192
open(sys.argv[1], 'w').write('MINIMAX_API_KEY=' + key + '\n')
" "$secrets2"

before2="$(wc -c < "$secrets2" | tr -d ' ')"
SECRETS_FILE="$secrets2" timeout 300 bash -c '
  printf "\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n" \
    | SECRETS_FILE="$1" WIZARD_PLAN_ONLY=true bash "$2" --interactive >/dev/null 2>&1
' _ "$secrets2" "$PROJECT_DIR/setup.sh" || fail "the long key preview must exit successfully"
after2="$(wc -c < "$secrets2" | tr -d ' ')"

if [ "$before2" = "$after2" ]; then
  pass "a value that is already too long is left alone ($before2 bytes)"
else
  fail "a value that is already too long is left alone ($before2 -> $after2)"
fi

# The value that is too long is not written back either: the file that
# grew is the one that broke the machine.
if [ "$(awk -F= '/^MINIMAX_API_KEY=/ { print length($2) }' "$secrets2" | head -1)" -gt 4096 ]; then
  # The value in the file is the long one - it is left as it is, and it
  # is not made longer.
  pass "the long value is not made longer"
else
  fail "the long value is not made longer"
fi

# ── A key that cannot be read is not removed ──────────────────────────────
#
# The file of the secrets was rewritten with the value that was read
# from it, and a value that was read as empty - because it was too
# long to be a key - was written back as empty. The key was gone, and
# the machine asked for it again at every run.
sandbox3="$(mktemp -d /tmp/wizard-keys3.XXXXXX)"
secrets3="$sandbox3/secrets.env"
printf 'MINIMAX_API_KEY=test-key-value\nDEEPSEEK_API_KEY=second-key\n' > "$secrets3"

SECRETS_FILE="$secrets3" timeout 300 bash -c '
  printf "\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n" \
    | SECRETS_FILE="$1" WIZARD_PLAN_ONLY=true bash "$2" --interactive >/dev/null 2>&1
' _ "$secrets3" "$PROJECT_DIR/setup.sh" || fail "wizard preview failed"

if grep -q '^MINIMAX_API_KEY=test-key-value$' "$secrets3"; then
  pass "the key that is on the machine is still there"
else
  fail "the key that is on the machine is still there"
fi

if grep -q '^DEEPSEEK_API_KEY=second-key$' "$secrets3"; then
  pass "the other key of the machine is still there"
else
  fail "the other key of the machine is still there"
fi

# ── A value that is too long to be a key does not remove the key ──────────
#
# The value was read as empty - because it was too long to be a key -
# and the empty value was written back over the key that was there.
sandbox4="$(mktemp -d /tmp/wizard-keys4.XXXXXX)"
secrets4="$sandbox4/secrets.env"
python3 -c "
import sys
open(sys.argv[1], 'w').write('MINIMAX_API_KEY=' + 'x' * 9000 + '\n')
" "$secrets4"

cp "$secrets4" "$sandbox4/before"
SECRETS_FILE="$secrets4" timeout 300 bash -c '
  printf "\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n" \
    | SECRETS_FILE="$1" WIZARD_PLAN_ONLY=true bash "$2" --interactive >/dev/null 2>&1
' _ "$secrets4" "$PROJECT_DIR/setup.sh" || fail "wizard preview failed"

if [ -s "$secrets4" ]; then
  pass "the file of a long value is not emptied"
else
  fail "the file of a long value is not emptied"
fi

if cmp -s "$secrets4" "$sandbox4/before" \
   && [ "$(grep -c 'MINIMAX_API_KEY' "$secrets4")" -ge 1 ]; then
  pass "the line of the long value is still there"
else
  fail "the line of the long value is still there"
fi

rm -rf "$sandbox4"

rm -rf "$sandbox2" "$sandbox3" "$sandbox"

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
