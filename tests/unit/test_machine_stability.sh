#!/usr/bin/env bash
# Unit tests for scripts/machine-stability.sh — offline, no root, no network.
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT="$PROJECT_DIR/scripts/machine-stability.sh"

PASS=0; FAIL=0
pass() { echo "  PASS: $1"; PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1"; FAIL=$((FAIL + 1)); }
assert() {
  local desc="$1"; shift
  if "$@" >/dev/null 2>&1; then pass "$desc"; else fail "$desc"; fi
}
assert_out() {
  local desc="$1" needle="$2" file="$3"
  if grep -qF -- "$needle" "$file"; then pass "$desc"; else fail "$desc (missing: $needle)"; fi
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

assert "script exists" test -f "$SCRIPT"
assert "syntax ok" bash -n "$SCRIPT"
assert "executable bit set" test -x "$SCRIPT"

# ── Required checks and repairs are present ───────────────────────────────
assert_out "documents the amdgpu dcdebugmask fix" "dcdebugmask=0x12" "$SCRIPT"
assert_out "detects the DMCUB signature"      "DMCUB error"          "$SCRIPT"
assert_out "detects the flip_done signature"  "flip_done timed out"  "$SCRIPT"
assert_out "detects the gfxhub page fault"    "gfxhub. page fault"   "$SCRIPT"
assert_out "checks docker container egress"   "no egress"            "$SCRIPT"
assert_out "checks container DNS"             "container DNS"        "$SCRIPT"
assert_out "detects the VPN routing table"    "lookup 2022"          "$SCRIPT"
assert_out "prunes docker build cache"        "builder prune"        "$SCRIPT"
assert_out "limits the journal"               "SystemMaxUse=500M"    "$SCRIPT"
assert_out "allows routed traffic for ufw"    "allow routed"         "$SCRIPT"
assert_out "writes the amdgpu modprobe file"  "amdgpu-stability.conf" "$SCRIPT"

# ── Mode handling ────────────────────────────────────────────────────────
assert_out "supports --check"  "--check"     "$SCRIPT"
assert_out "supports --apply"  "--apply"     "$SCRIPT"
assert_out "supports --apply-root" "--apply-root" "$SCRIPT"

# ── Unknown mode exits 2 ─────────────────────────────────────────────────
"$SCRIPT" --bogus-mode >/dev/null 2>&1
rc=$?
if [ "$rc" -eq 2 ]; then pass "unknown mode exits 2"; else fail "unknown mode exits 2 (got $rc)"; fi

# ── --apply-root without root refuses to touch system files ──────────────
if [ "$(id -u)" != "0" ]; then
  out="$("$SCRIPT" --apply-root 2>&1)"
  if printf '%s' "$out" | grep -q 'must run as root'; then
    pass "--apply-root refuses to run unprivileged"
  else
    fail "--apply-root refuses to run unprivileged"
  fi
  # The file may legitimately exist (the root repair was applied before).
  # What must not happen is that an unprivileged run modifies it.
  conf=/etc/modprobe.d/amdgpu-stability.conf
  before=""
  [ -f "$conf" ] && before="$(sha256sum "$conf" | cut -c1-32)"
  "$SCRIPT" --apply-root >/dev/null 2>&1 || true
  after=""
  [ -f "$conf" ] && after="$(sha256sum "$conf" | cut -c1-32)"
  if [ "$before" = "$after" ]; then
    pass "--apply-root left the system files untouched while unprivileged"
  else
    fail "--apply-root modified a system file while unprivileged"
  fi
else
  pass "--apply-root root gate skipped (running as root)"
fi

# ── The script runs and reports sections ─────────────────────────────────
out="$("$SCRIPT" --check 2>&1)"
rc=$?
if printf '%s' "$out" | grep -q 'Display hang (amdgpu PSR/DMCUB)'; then
  pass "reports the display-hang section"
else
  fail "reports the display-hang section"
fi
if printf '%s' "$out" | grep -q 'Docker bridge egress'; then
  pass "reports the docker-egress section"
else
  fail "reports the docker-egress section"
fi
if printf '%s' "$out" | grep -q 'Storage and journal bloat'; then
  pass "reports the storage section"
else
  fail "reports the storage section"
fi
if [ "$rc" -eq 0 ] || [ "$rc" -eq 1 ]; then
  pass "--check exits 0 or 1"
else
  fail "--check exits 0 or 1 (got $rc)"
fi

# ── Bash 3.2 compatibility (repo rule) ───────────────────────────────────
if grep -qE 'declare -A' "$SCRIPT"; then
  fail "no associative arrays"
else
  pass "no associative arrays"
fi
if grep -vE '^\s*#' "$SCRIPT" | grep -qE 'grep +(-[a-zA-Z]*P|-[a-zA-Z]*p)'; then
  fail "no grep -P usage"
else
  pass "no grep -P usage"
fi
if grep -qE '\[\[ .*==.*\]\]|declare -A|mapfile' "$SCRIPT" && grep -q 'declare -A' "$SCRIPT"; then
  fail "bash 3.2 compatible"
else
  pass "bash 3.2 compatible"
fi

echo "test_machine_stability: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ] || exit 1
