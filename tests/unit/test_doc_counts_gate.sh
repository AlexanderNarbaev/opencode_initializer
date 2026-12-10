#!/usr/bin/env bash
# ============================================================================
# Unit tests for scripts/check-doc-counts.sh.
#
# The gate used to check that the numbers in the prose matched the numbers in
# the code. That was a treadmill: every commit that touched the code had to
# touch the prose too, and the prose was the only place the inventory lived.
#
# The gate now enforces the opposite rule: the prose must not advertise the
# size of the project at all, and a reader who needs the exact inventory is
# pointed at a command that prints it from the code. The structural checks
# (the two OpenCode configs agree, every enabled provider exists, every task
# route names a model of its own provider) stay.
#
# T1: syntax.  T2: executable bit.  T3: the gate passes on the current tree.
# T4: the gate actually FAILS when a volatile number reappears - without this
#     the gate could pass by doing nothing.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
GATE="$PROJECT_DIR/scripts/check-doc-counts.sh"

PASS=0; FAIL=0
pass() { echo "PASS: $1"; PASS=$((PASS + 1)); }
fail() { echo "FAIL: $1"; FAIL=$((FAIL + 1)); }

# T1 — syntax
if bash -n "$GATE" 2>/dev/null; then pass "check-doc-counts.sh syntax OK"; else fail "check-doc-counts.sh syntax FAIL"; fi

# T2 — executable bit
if [ -x "$GATE" ]; then pass "check-doc-counts.sh is executable"; else fail "check-doc-counts.sh not executable"; fi

# T3 — gate passes on the current tree
if bash "$GATE" >/dev/null 2>&1; then pass "check-doc-counts.sh exits 0 (clean tree)"; else fail "check-doc-counts.sh exited non-zero"; fi

# T4 — the gate must fail when a volatile number is put back.
#
# The test writes a temporary file that the gate reads, and restores the
# original afterwards. A gate that cannot fail is worse than no gate: it
# looks like protection and is not.
TARGET="$PROJECT_DIR/docs/reference/index.en.md"
BACKUP="$(mktemp)"
cp "$TARGET" "$BACKUP"

restore() { cp "$BACKUP" "$TARGET"; }
cleanup() { cp "$BACKUP" "$TARGET"; rm -f "$BACKUP"; }
trap cleanup EXIT

# The claim the gate must reject: a count of modules in prose.
printf '\nA stale claim: 42 modules of shell code.\n' >>"$TARGET"
if bash "$GATE" >/dev/null 2>&1; then
  fail "the gate accepted a volatile number"
else
  pass "the gate rejects a volatile number"
fi

# The same claim inside a table row - the tables are where the inventory
# claims actually lived, so the gate must look there too.
restore
printf '\n| Modules | 42 |\n' >>"$TARGET"
if bash "$GATE" >/dev/null 2>&1; then
  fail "the gate accepted a volatile number in a table row"
else
  pass "the gate rejects a volatile number in a table row"
fi

# A technical identifier must NOT trip the gate: ports and language versions
# are identifiers, not inventory, and they do not go stale.
restore
printf '\nThe service listens on port 5432 and Node.js 24 is installed.\n' >>"$TARGET"
if bash "$GATE" >/dev/null 2>&1; then
  pass "the gate accepts technical identifiers"
else
  fail "the gate rejected a technical identifier"
fi

restore

# ── The gate must mean the same thing on every awk ──────────────────────
# The gate ran clean on the development host and failed on the CI runner.
# The host has mawk, the runner has gawk, and the two disagree about what a
# backslash in an -v value means: gawk turns "\|" into "|", which in a POSIX
# ERE is an empty alternative and so matches every line, while mawk leaves
# the value alone. The gate reported every line of every document as a
# violation on one machine and passed on another.
#
# The pattern is therefore passed through the environment, which every
# implementation hands over verbatim, and it carries no backslash escapes.
if ! grep -qE "awk -v pat=" "$GATE"; then
  pass "the pattern is passed through the environment, not -v"
else
  fail "the pattern is still passed through -v"
fi

if grep -q "ENVIRON" "$GATE"; then
  pass "the pattern is read from the environment"
else
  fail "the pattern is not read from the environment"
fi

# No escape sequence in the pattern list: the implementations disagree about
# them, so a pattern must not contain one.
volatile_block="$(sed -n '/^declare -a VOLATILE=/,/^)/p' "$GATE")"
if ! grep -qF '\' <<< "$volatile_block"; then
  pass "the pattern list carries no backslash escapes"
else
  fail "the pattern list carries a backslash escape"
fi

# The pipe in the table pattern is written as a bracket expression, which
# every implementation reads the same way.
# The escaped pipe is the hazard: a backslash before a pipe inside a
# pattern means something different to grep than to awk, so the pattern
# is written as a bracket expression instead.
if ! grep -qF '\\|' <<< "$volatile_block"; then
  pass "the table pattern avoids the escaped pipe"
else
  fail "the table pattern uses an escaped pipe"
fi

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
