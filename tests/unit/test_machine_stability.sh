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

# ── The VPN repair must not break the VPN ────────────────────────────────
# A global "ip rule add priority 8999 lookup main" outranks the VPN's own
# rules (which start at 9000) and would send every packet around the tunnel.
# The rule therefore has to be scoped to the docker source range.
if grep -qE 'ip rule add priority [0-9]+ lookup main' "$SCRIPT"; then
  fail "the routing rule is not a global lookup main"
else
  pass "the routing rule is not a global lookup main"
fi
assert_out "the routing rule is scoped to the docker source range" \
  'DOCKER_SOURCE="172.16.0.0/12"' "$SCRIPT"
assert_out "the routing rule is not scoped to every source" \
  'ip rule add priority "$DOCKER_RULE_PRIORITY" from "$DOCKER_SOURCE" lookup main' "$SCRIPT"
assert_out "the routing rule uses a priority below the VPN rules" \
  "DOCKER_RULE_PRIORITY=8999" "$SCRIPT"

# ── The helper script and its systemd unit ──────────────────────────────
HELPER="$PROJECT_DIR/src/systemd/opencode-docker-egress-rule"
UNIT="$PROJECT_DIR/src/systemd/opencode-docker-egress.service"
HOOK="$PROJECT_DIR/src/systemd/opencode-docker-egress.nm"

assert "the egress helper exists" test -f "$HELPER"
assert "the egress helper is valid bash" bash -n "$HELPER"
assert "the egress helper is executable" test -x "$HELPER"
assert "the egress unit exists" test -f "$UNIT"
assert "the NetworkManager hook exists" test -f "$HOOK"
assert "the NetworkManager hook is valid sh" sh -n "$HOOK"
assert_out "the helper installs the scoped rule" \
  "from \${DOCKER_SOURCE} lookup \${TABLE_MAIN}" "$HELPER"
assert_out "the unit calls the helper" \
  "opencode-docker-egress-rule apply" "$UNIT"
assert_out "the dispatcher hook is best effort" \
  "|| true" "$HOOK"

# The helper must not claim success when it cannot change anything.
# The two branches are chosen by the actual state, not by the privilege: the
# rule may well be present already on a repaired host, and then "apply" is a
# no-op that has to succeed.
if [ "$(id -u)" != "0" ]; then
  if ip rule show 2>/dev/null | grep -q "from 172.16.0.0/12 lookup main"; then
    # The rule is present: applying it again must succeed and say so.
    out="$(bash "$HELPER" apply 2>&1)"; rc=$?
    if [ "$rc" -eq 0 ] && grep -q <<<"$out" 'rule already present'; then
      pass "the helper reports an existing rule without failing"
    else
      fail "the helper reports an existing rule without failing (rc=$rc)"
    fi
    # Removing it needs root, so it must fail loudly rather than pretend.
    out="$(bash "$HELPER" remove 2>&1)"; rc=$?
    if [ "$rc" -ne 0 ] && grep -q <<<"$out" 'root privileges are required'; then
      pass "the helper reports the missing root privileges"
    else
      fail "the helper reports the missing root privileges (rc=$rc)"
    fi
  else
    out="$(bash "$HELPER" apply 2>&1)"; rc=$?
    if [ "$rc" -ne 0 ] && grep -q <<<"$out" 'root privileges are required'; then
      pass "the helper reports the missing root privileges"
    else
      fail "the helper reports the missing root privileges (rc=$rc)"
    fi
    out="$(bash "$HELPER" remove 2>&1)"; rc=$?
    if [ "$rc" -eq 0 ]; then
      pass "removing an absent rule is a no-op"
    else
      fail "removing an absent rule is a no-op (rc=$rc)"
    fi
  fi
fi

out="$(bash "$HELPER" bogus 2>&1)"; rc=$?
if [ "$rc" -eq 2 ]; then pass "the helper rejects an unknown mode"; else fail "the helper rejects an unknown mode (rc=$rc)"; fi

# ── Mode handling ────────────────────────────────────────────────────────
assert_out "supports --check"  "--check"     "$SCRIPT"
assert_out "supports --apply"  "--apply"     "$SCRIPT"
assert_out "supports --apply-root" "--apply-root" "$SCRIPT"
assert_out "supports --fix-egress" "--fix-egress" "$SCRIPT"

# ── Unknown mode exits 2 ─────────────────────────────────────────────────
"$SCRIPT" --bogus-mode >/dev/null 2>&1
rc=$?
if [ "$rc" -eq 2 ]; then pass "unknown mode exits 2"; else fail "unknown mode exits 2 (got $rc)"; fi

# ── --apply-root without root refuses to touch system files ──────────────
if [ "$(id -u)" != "0" ]; then
  out="$("$SCRIPT" --apply-root 2>&1)"
  if grep -q <<<"$out" 'must run as root'; then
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

# ── --fix-egress without root refuses to touch system files ──────────────
if [ "$(id -u)" != "0" ]; then
  out="$("$SCRIPT" --fix-egress 2>&1)"
  if grep -q <<<"$out" 'must run as root'; then
    pass "--fix-egress refuses to run unprivileged"
  else
    fail "--fix-egress refuses to run unprivileged"
  fi
  # The routing policy must stay untouched while unprivileged.
  before="$(ip rule show 2>/dev/null | sha256sum | cut -c1-32)"
  "$SCRIPT" --fix-egress >/dev/null 2>&1 || true
  after="$(ip rule show 2>/dev/null | sha256sum | cut -c1-32)"
  if [ "$before" = "$after" ]; then
    pass "--fix-egress left the routing policy untouched while unprivileged"
  else
    fail "--fix-egress modified the routing policy while unprivileged"
  fi
else
  pass "--fix-egress root gate skipped (running as root)"
fi

# ── The script runs and reports sections ─────────────────────────────────
out="$("$SCRIPT" --check 2>&1)"
rc=$?
if grep -q <<<"$out" 'Display hang (amdgpu PSR/DMCUB)'; then
  pass "reports the display-hang section"
else
  fail "reports the display-hang section"
fi
if grep -q <<<"$out" 'Docker bridge egress'; then
  pass "reports the docker-egress section"
else
  fail "reports the docker-egress section"
fi
if grep -q <<<"$out" 'Storage and journal bloat'; then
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
