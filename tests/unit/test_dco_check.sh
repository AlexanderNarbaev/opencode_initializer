#!/usr/bin/env bash
# test_dco_check.sh — the sign-off check accepts a signed commit and
# rejects one without.
#
# The workflow that used this check printed "CLA check passed" and
# checked nothing. The test pins the behaviour that matters: a commit
# without a sign-off is rejected, and the message says how to fix it.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
GATE="$PROJECT_DIR/scripts/check-dco.sh"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== DCO sign-off check ==="

[ -f "$GATE" ] && pass "the check exists" || fail "the check exists"
[ -x "$GATE" ] && pass "the check is executable" || fail "the check is executable"

# A repository of its own, with a commit that is signed and one that is
# not.
sandbox="$(mktemp -d /tmp/dco-check.XXXXXX)"
git -C "$sandbox" init -q -b main
git -C "$sandbox" config user.name "Test Author"
git -C "$sandbox" config user.email "test@example.com"

git -C "$sandbox" commit -q --allow-empty --signoff -m "signed"

# The base of the check is the main branch, so the sandbox has one:
# the first commit is the base, and the ones after it are the commits
# that are checked.
git -C "$sandbox" branch -M main
git -C "$sandbox" update-ref refs/remotes/origin/main HEAD

git -C "$sandbox" commit -q --allow-empty -m "unsigned"

# The check reads the repository it is in, so the sandbox is checked
# by a copy of it that points at the sandbox.
sed "s|PROJECT_DIR=\"\$(dirname \"\$SCRIPT_DIR\")\"|PROJECT_DIR=\"$sandbox\"|" "$GATE" \
  > "$sandbox/gate.sh"
chmod +x "$sandbox/gate.sh"

# ── A commit without a sign-off is rejected ───────────────────────────────
output="$(bash "$sandbox/gate.sh" 2>&1)"
if [ $? -ne 0 ]; then
  pass "a commit without a sign-off is rejected"
else
  fail "a commit without a sign-off is rejected"
fi

case "$output" in
  *"git commit --amend --signoff"*)
    pass "the rejection says how to sign the commit"
    ;;
  *)
    fail "the rejection says how to sign the commit"
    ;;
esac

# ── A commit with a sign-off is accepted ──────────────────────────────────
git -C "$sandbox" reset -q --hard HEAD~1
output="$(bash "$sandbox/gate.sh" 2>&1)"
if [ $? -eq 0 ]; then
  pass "a commit with a sign-off is accepted"
else
  fail "a commit with a sign-off is accepted"
fi

# ── The sign-off has to name the author ───────────────────────────────────
git -C "$sandbox" commit -q --allow-empty --amend -m "no address"
output="$(bash "$sandbox/gate.sh" 2>&1)"
if [ $? -ne 0 ]; then
  pass "a sign-off without an address is rejected"
else
  fail "a sign-off without an address is rejected"
fi

rm -rf "$sandbox"

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
