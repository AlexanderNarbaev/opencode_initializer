#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_doctor_fix.sh — the repairs the health check knows how to
# make.
#
# The complaint this answers is the one about a diagnostic that only
# reports: "the check tells me what is wrong, and then I have to work out
# how to fix it."
#
# The properties:
#
#   1. A missing directory is created.
#   2. A file with the wrong permissions is corrected - the secrets file
#      has to be readable by its owner and by nobody else.
#   3. A broken link is removed, because it stands in the path of every
#      command that goes through it.
#   4. A generated file is produced again.
#   5. Nothing is installed and nothing is removed. A repair that
#      downloads a toolchain is an install with extra steps, and the
#      installer knows the order the pieces have to go in.
#   6. The repair is reachable from both entry points.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
FIXER="$PROJECT_DIR/src/lib/63-doctor-fix.sh"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

SANDBOX="$(mktemp -d)"
cleanup() { rm -rf "$SANDBOX"; }
trap cleanup EXIT

export HOME="$SANDBOX/home"
mkdir -p "$HOME"
export SCRIPT_DIR="$PROJECT_DIR"

# shellcheck source=/dev/null
source "$PROJECT_DIR/src/lib/helpers.sh" 2>/dev/null || true
# shellcheck source=/dev/null
source "$FIXER"
set +e

# ── T1: the fixer exists and parses ───────────────────────────────────────
if [ -f "$FIXER" ]; then pass "the fixer exists"; else fail "the fixer is missing"; fi
if bash -n "$FIXER" 2>/dev/null; then pass "the fixer parses"; else fail "the fixer does not parse"; fi

# ── T2: a missing directory is created ───────────────────────────────────
OUTPUT="$(_doctor_fix_all 2>&1)"
if [ -d "$HOME/.config/opencode" ] && [ -d "$HOME/.config/opencode-setup" ] && \
   [ -d "$HOME/.cache/opencode-setup" ] && [ -d "$HOME/.local/bin" ]; then
  pass "the missing directories are created"
else
  fail "the missing directories were not created"
fi

if printf '%s' "$OUTPUT" | grep -q "create "; then
  pass "the repair says what it did"
else
  fail "the repair did not report anything"
fi

# ── T3: the secrets file gets the right permissions ──────────────────────
# The keys live in this file. It has to be readable by its owner and by
# nobody else.
mkdir -p "$HOME/.config/opencode"
printf 'API_KEY=***\n' > "$HOME/.config/opencode/secrets.env"
chmod 644 "$HOME/.config/opencode/secrets.env"
_doctor_fix_all >/dev/null 2>&1
mode="$(stat -c '%a' "$HOME/.config/opencode/secrets.env" 2>/dev/null || stat -f '%Lp' "$HOME/.config/opencode/secrets.env" 2>/dev/null || echo "")"
if [ "$mode" = "600" ]; then
  pass "the secrets file is readable by its owner only"
else
  fail "the secrets file permissions are $mode instead of 600"
fi

# The value is never printed, not even by the repair.
OUTPUT="$(_doctor_fix_all 2>&1)"
if printf '%s' "$OUTPUT" | grep -qF '***'; then
  fail "the repair printed the content of the secrets file"
else
  pass "the repair does not print the content of the secrets file"
fi

# ── T4: a broken link is removed ─────────────────────────────────────────
# A symlink that points nowhere is left behind by an interrupted install,
# and it stands in the path of every command that goes through it.
mkdir -p "$HOME/.local/bin"
ln -sf "$HOME/.local/bin/does-not-exist" "$HOME/.local/bin/opencode"
_doctor_fix_all >/dev/null 2>&1
if [ -L "$HOME/.local/bin/opencode" ]; then
  fail "the broken link was left in place"
else
  pass "the broken link is removed"
fi

# A link that points somewhere is left alone - it is not broken.
ln -sf "$HOME/.local/bin" "$HOME/.local/bin/codegraph"
_doctor_fix_all >/dev/null 2>&1
if [ -L "$HOME/.local/bin/codegraph" ]; then
  pass "a link that points somewhere is left alone"
else
  fail "a working link was removed"
fi

# ── T5: the shell profile loads the secrets ──────────────────────────────
mkdir -p "$HOME"
printf '# my profile\nexport EDITOR=vim\n' > "$HOME/.bashrc"
_doctor_fix_all >/dev/null 2>&1
if grep -q 'opencode/secrets.env' "$HOME/.bashrc" 2>/dev/null; then
  pass "the shell profile is taught to load the secrets"
else
  fail "the shell profile was not taught to load the secrets"
fi

# Running it twice does not add the line twice.
_doctor_fix_all >/dev/null 2>&1
count="$(grep -c 'opencode/secrets.env' "$HOME/.bashrc" 2>/dev/null || echo 0)"
if [ "$count" -le 1 ]; then
  pass "the repair is idempotent"
else
  fail "the repair added the line $count times"
fi

# ── T6: nothing is installed and nothing is removed ──────────────────────
# The repair says so itself, and the words are the contract.
if grep -q 'not installed here' "$FIXER"; then
  pass "the repair states that it installs nothing"
else
  fail "the repair does not state that it installs nothing"
fi

if grep -qE '\bapt-get\b|\bapt install\b|\bdnf install\b|\bpacman -S\b|\bnpm install\b|\bpip install\b' "$FIXER"; then
  fail "the repair contains an installation command"
else
  pass "the repair contains no installation command"
fi

# ── T7: the repair is reachable from both entry points ───────────────────
if grep -q "doctor-fix.sh" "$PROJECT_DIR/src/modes/health.sh"; then
  pass "the health mode loads the repairs"
else
  fail "the health mode does not load the repairs"
fi

if grep -q "doctor-fix.sh" "$PROJECT_DIR/dev.sh"; then
  pass "the dev CLI loads the repairs"
else
  fail "the dev CLI does not load the repairs"
fi

if grep -q -- "--health-fix" "$PROJECT_DIR/setup.sh"; then
  pass "the orchestrator has the flag"
else
  fail "the orchestrator has no flag"
fi

# The doctor command has to pass its arguments through, or "doctor --fix"
# would never reach the repair.
if grep -q 'doctor) cmd_doctor "\${@}"' "$PROJECT_DIR/dev.sh"; then
  pass "the doctor command passes its arguments through"
else
  fail "the doctor command does not pass its arguments through"
fi

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
