#!/usr/bin/env bash
# test_background_output.sh — nothing keeps the output of a step open.
#
# A step collects the output of its module through a pipe. The pipe is
# closed when every process that writes to it is gone. So a background
# process that inherits the output of the step and outlives it holds
# the pipe open, and the step waits for a process that never ends.
#
# The installation hung at the last step for exactly this reason, and
# the run looked complete: every step was reported as done, and the
# summary never came.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
HELPERS="$PROJECT_DIR/src/lib/helpers.sh"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== Nothing keeps the output of a step open ==="

[ -f "$HELPERS" ] && pass "the helpers exist" || fail "the helpers exist"

# ── The spinner ends with the shell that started it ───────────────────────
if grep -q 'local parent=\$PPID' "$HELPERS" && grep -q 'kill -0 "\$parent"' "$HELPERS"; then
  pass "the spinner watches the shell that started it"
else
  fail "the spinner watches the shell that started it"
fi

# ── The spinner that is left behind does not hold the pipe ───────────────
#
# The check is done by running it: the shell fails between the start and
# the stop, and the collection of the output has to end anyway.
sandbox="$(mktemp -d /tmp/spinner-output.XXXXXX)"
cat > "$sandbox/failing.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail
source "$HELPERS"
_spin_start "the spinner is left behind"
false
EOF
chmod +x "$sandbox/failing.sh"

if timeout 20 bash -c 'out=$(bash "'"$sandbox"'/failing.sh" 2>&1) || true; echo done' >/dev/null 2>&1; then
  pass "the collection of the output ends when the shell fails"
else
  fail "the collection of the output ends when the shell fails"
fi

rm -rf "$sandbox"

# ── The background services do not write to the output of the step ───────
#
# The proxy of the search and the panel of the machine both outlive the
# installation, so both write to their own log.
for module in "src/lib/24-websearch.sh" "src/lib/00t-gui-dashboard.sh"; do
  path="$PROJECT_DIR/$module"
  [ -f "$path" ] || { fail "$module exists"; continue; }

  # Every background launch in the module has to send its output away
  # from the output of the step.
  #
  # A background launch is a line that ends with "&". The "&&" of a
  # condition is not a background launch, and neither is the "&" of a
  # redirection.
  leaked="$(grep -nE '[^&>] +&$' "$path" \
    | grep -vE '>>|2>&1|&>/dev/null|>&[0-9]|&&' \
    | wc -l | tr -d ' ')"

  if [ "$leaked" -eq 0 ]; then
    pass "$module sends the output of its background services away"
  else
    fail "$module sends the output of its background services away ($leaked found)"
  fi
done

# ── The step waits for the jobs by their own numbers ──────────────────────
if grep -qE '^\s*wait\s*$' "$PROJECT_DIR/setup.sh"; then
  fail "the installer has no bare wait"
else
  pass "the installer has no bare wait"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
