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

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
