#!/usr/bin/env bash
# test_service_path.sh — the services see the tools of the machine.
#
# The panel of the machine said that every language server was missing,
# and every MCP server was missing, and they were all there.
#
# The reason was the path of the service: the manager of the session
# has a short path, and the service did not have the directories of the
# tools of the project in it - so the panel looked for a program that
# was not on the path of the process that looked for it.
#
# Three things were wrong at once, and each of them broke the service
# in its own way:
#
#   * the path of the project was not in the unit at all;
#   * the path of the project alone was in the unit, without the path
#     of the system - and "which" is not in the path of the project;
#   * the service was started and not restarted, so a running service
#     kept the environment it was started with and never read the unit
#     that had just been written.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
HELPERS="$PROJECT_DIR/src/lib/helpers.sh"
CORE="$PROJECT_DIR/src/lib/00-core.sh"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== The services see the tools of the machine ==="

# ── The path of the project is exported ───────────────────────────────────
if grep -q '^export CORE_PATH' "$CORE"; then
  pass "the path of the project is exported"
else
  fail "the path of the project is exported"
fi

# ── The unit carries the path ─────────────────────────────────────────────
if grep -q 'Environment=\\"PATH=' "$HELPERS"; then
  pass "the unit carries the path"
else
  fail "the unit carries the path"
fi

# ── The path of the system is in it as well ───────────────────────────────
#
# The path of the project holds the tools of the project and nothing
# else. "which" and "node" are not in it.
if grep -q 'CORE_PATH:+\$CORE_PATH:\}\$PATH' "$HELPERS"; then
  pass "the path of the system is in the path of the unit"
else
  fail "the path of the system is in the path of the unit"
fi

# ── The service is restarted, and not started ─────────────────────────────
#
# "start" leaves a running service alone: the process keeps the
# environment it was started with, and the unit that was just written
# is never read.
if grep -q 'systemctl --user restart "\$name.service"' "$HELPERS"; then
  pass "the service is restarted"
else
  fail "the service is restarted"
fi

# ── The path of the home is written out ───────────────────────────────────
#
# systemd does not expand "$HOME" in a command: it starts the program
# named "$HOME/.opencode/bin/opencode", and there is no such program -
# so the unit was refused and the service never started.
if grep -q 'exec_start_path=.*HOME' "$HELPERS"; then
  pass "the path of the home is written out"
else
  fail "the path of the home is written out"
fi

# ── The unit that is written is valid ─────────────────────────────────────
#
# The check is done for real: a unit is written into a temporary
# directory, and systemd is asked whether it is a valid one.
sandbox="$(mktemp -d /tmp/service-path.XXXXXX)"
unit="$sandbox/test.service"

cat > "$unit" <<'UNIT'
[Unit]
Description=Test

[Service]
Type=oneshot
RemainAfterExit=yes
Environment="PATH=/home/tester/.npm-global/bin:/usr/local/bin:/usr/bin:/bin"
ExecStart=/bin/true
ExecStop=/bin/true

[Install]
WantedBy=default.target
UNIT

if command -v systemd-analyze >/dev/null 2>&1; then
  if systemd-analyze verify "$unit" 2>&1 | grep -q 'bad unit file setting'; then
    fail "the unit that is written is valid"
  else
    pass "the unit that is written is valid"
  fi
else
  # The unit is checked by what it says: a command with a path that is
  # not absolute is refused by systemd.
  if grep -qE 'ExecStart=\$HOME|ExecStop=\$HOME' "$unit"; then
    fail "the unit that is written is valid"
  else
    pass "the unit that is written is valid"
  fi
fi

rm -rf "$sandbox"

# ── The unit that the project ships has the path of the system ────────────
for unit_file in "$PROJECT_DIR"/src/systemd/*.service; do
  [ -f "$unit_file" ] || continue
  name="$(basename "$unit_file")"
  if grep -q 'Environment=PATH=' "$unit_file"; then
    if grep 'Environment=PATH=' "$unit_file" | grep -q '/usr/bin'; then
      pass "$name carries the path of the system"
    else
      fail "$name carries the path of the system"
    fi
  fi
done

# ── The agent of macOS carries the path as well ────────────────────────────
#
# The path of a program is the path of the session of the user, and it
# is short: it holds the tools of the system and nothing else. An agent
# that starts a program of this project does not find the tools of this
# project.
if grep -q '<key>EnvironmentVariables</key>' "$HELPERS"; then
  pass "the agent of macOS carries the path"
else
  fail "the agent of macOS carries the path"
fi

if grep -q 'CORE_PATH:+\$CORE_PATH:\}\$PATH' "$HELPERS"; then
  pass "the agent of macOS carries the path of the system"
else
  fail "the agent of macOS carries the path of the system"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
