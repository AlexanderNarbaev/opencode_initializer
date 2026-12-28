#!/usr/bin/env bash
# The modes that look at the machine - the health of it, the plan of the
# run - take minutes, and the bound of the run is one bound for every
# file of the suite.
# TEST_TIMEOUT=900
# tests/integration/test_modes.sh — Mode-specific integration tests
# Exercise setup and dev commands in an isolated home on all runners.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); echo -e "  \033[32m✓\033[0m $1"; }
fail() { FAIL=$((FAIL + 1)); echo -e "  \033[31m✗\033[0m $1"; }

echo "=== Mode-Specific Integration Tests ==="

# The modes that write - the CI mode writes a configuration of its own -
# run against a home of their own.
#
# The test used the home of the machine, and the CI mode replaced the
# configuration of the agent with a minimal one: the configuration of a
# machine that had seven plugins, fourteen MCP servers and sixteen
# agents was replaced with a configuration of one MCP server and no
# plugin, and the next run of the agent found a machine that was
# almost bare.
MODES_HOME="$(mktemp -d /tmp/modes-test.XXXXXX)"
mkdir -p "$MODES_HOME/.config/opencode"
cleanup_modes_home() { rm -rf "$MODES_HOME"; }
trap cleanup_modes_home EXIT
export HOME="$MODES_HOME"
unset SECRETS_FILE SETUP_CONF XDG_CONFIG_HOME XDG_DATA_HOME XDG_STATE_HOME XDG_CACHE_HOME
# Exercise disconnected mode dispatch. A user's tool wrappers can otherwise
# bootstrap runtimes or contact public registries during a health check.
export UV_OFFLINE=1 npm_config_offline=true SKIP_MIRROR_RESOLVE=true
mkdir -p "$HOME/.local/bin"
for probe in uvx curl jbang; do
  printf '%s\n' '#!/bin/sh' 'exit 1' > "$HOME/.local/bin/$probe"
done
printf '%s\n' '#!/bin/sh' 'echo "rustc 1.90.0"' > "$HOME/.local/bin/rustc"
printf '%s\n' '#!/bin/sh' 'echo "2.4.4"' > "$HOME/.local/bin/opencode"
printf '%s\n' '#!/bin/sh' 'exit 1' > "$HOME/.local/bin/npm"
chmod +x "$HOME/.local/bin/"*
export PATH="$HOME/.local/bin:$PATH"

# Test: health mode
echo ""
echo "--- Health Mode ---"

test_health_mode() {
  # The health of the machine is asked for once.
  #
  # It was asked for twice - once to see that it runs and once to see
  # what it says - and the health of the machine takes the better part
  # of a minute to answer: the test spent twice the time on the same
  # question.
  if output=$(timeout 120 bash "$PROJECT_ROOT/setup.sh" --health 2>&1); then
    pass "health mode runs successfully"
  else
    fail "health mode failed"
  fi

  if grep -Eq 'Health: [0-9]+ passed, [0-9]+ failed' <<< "$output"; then
    pass "health mode produces output"
  else
    fail "health mode produced no diagnostic summary"
  fi
}

test_health_mode

# Test: ci mode
echo ""
echo "--- CI Mode ---"

test_ci_mode() {
  # Inspect the generated config without reinstalling tools. The clean-machine
  # test exercises the installation itself in a separate Debian container.
  local ci_home="$MODES_HOME/ci"
  mkdir -p "$ci_home/.cache/opencode-setup" "$ci_home/.bun/bin" \
    "$ci_home/.bun/install/global/node_modules/@modelcontextprotocol/server-filesystem" \
    "$ci_home/.bun/install/global/node_modules/@upstash/context7-mcp"
  for step in step_system step_node step_python step_opencode step_mcp_ci; do
    echo "$step" >> "$ci_home/.cache/opencode-setup/progress"
  done
  command -v node >/dev/null || { fail "ci configuration test requires Node"; return; }
  local ci_config="$ci_home/.config/opencode/opencode.json" binary location
  ln -s /bin/true "$ci_home/.bun/bin/mcp-server-filesystem"
  # A non-executable file must not mask a usable launcher at another path.
  touch "$ci_home/.bun/bin/context7-mcp"
  # The current executable takes precedence when both names are present.
  for location in .bun/bin/c7-mcp-server .local/node/bin/context7-mcp .npm-global/bin/context7-mcp .bun/bin/context7-mcp; do
    binary="$ci_home/$location"
    mkdir -p "$(dirname "$binary")"
    ln -sf /bin/true "$binary"
    rm -f "$ci_config"
    if HOME="$ci_home" timeout 300 bash "$PROJECT_ROOT/setup.sh" --ci >/dev/null 2>&1 &&
        jq -e --arg bin "$ci_home/.bun/bin" --arg executable "$binary" '
          (.agents.build.permissions | length > 0) and
          any(.policies[]; .action == "plugin.use" and .resource == "*" and .effect == "deny") and
          .mcp.filesystem.command == [$bin + "/mcp-server-filesystem"] and
          .mcp.context7.command == [$executable]
        ' "$ci_config" >/dev/null; then
      pass "ci mode generated agent rules and MCP commands with $binary"
    else
      fail "ci mode configuration with $binary"
    fi
  done
  rm -rf "$ci_home"
}

test_ci_mode

# Test: dry-run mode
echo ""
echo "--- Dry-Run Mode ---"

test_dry_run_mode() {
  # Progress file must not gain completed steps during a dry-run
  # (_step_done is a no-op while DRY_RUN=true).
  local progress_file="$HOME/.cache/opencode-setup/progress"
  local before=""
  if [ -f "$progress_file" ]; then
    before="$(grep -v -E '^(step_wal_fix|step_error_recovery)$' "$progress_file" 2>/dev/null || true)"
  fi
  # Test that dry-run mode runs without error
  # The full 48-step dry-run takes ~2 min on this host (measured 126s);
  # the timeout is overridable via DRY_RUN_TIMEOUT for slower machines.
  local plan
  if plan=$(timeout "${DRY_RUN_TIMEOUT:-240}" bash "$PROJECT_ROOT/setup.sh" --dry-run 2>&1) &&
      grep -Fq '[DRY] OpenCode CLI' <<< "$plan"; then
    pass "dry-run mode runs successfully"
  else
    fail "dry-run mode failed"
  fi
  
  # Test that dry-run mode doesn't make changes: no step may be marked as done.
  # The WAL checkpoint bookkeeping keys (step_wal_fix / step_error_recovery) are
  # appended even in dry-run mode, so they are filtered out before comparing.
  if [ -f "$progress_file" ]; then
    local after=""
    after="$(grep -v -E '^(step_wal_fix|step_error_recovery)$' "$progress_file" 2>/dev/null || true)"
    if [ "$before" = "$after" ]; then
      pass "dry-run mode doesn't make changes (no progress steps recorded)"
    else
      fail "dry-run mode recorded progress steps"
    fi
  else
    pass "dry-run mode doesn't make changes (no progress file created)"
  fi
}

test_dry_run_mode

# Test: help mode
echo ""
echo "--- Help Mode ---"

test_help_mode() {
  # Test that help mode runs without error
  help_output=$(timeout 60 bash "$PROJECT_ROOT/setup.sh" --help 2>&1)
  if [ $? -eq 0 ]; then
    pass "help mode runs successfully"
  else
    fail "help mode failed"
  fi
  
  # Test that help mode produces output
  output="$help_output"
  if [ -n "$output" ]; then
    pass "help mode produces output"
  else
    fail "help mode produces no output"
  fi
}

test_help_mode

# Test: dev CLI modes
echo ""
echo "--- Dev CLI Modes ---"

test_dev_cli_modes() {
  # Test dev health
  local result
  if result=$(timeout 300 bash "$PROJECT_ROOT/dev.sh" health 2>&1) &&
      grep -Eq 'Health: [0-9]+ passed, [0-9]+ failed' <<< "$result"; then
    pass "dev health runs successfully"
  else
    fail "dev health failed"
  fi
  
  # Test dev list
  if result=$(timeout 60 bash "$PROJECT_ROOT/dev.sh" list 2>&1) &&
      grep -Fq 'Installed components:' <<< "$result"; then
    pass "dev list runs successfully"
  else
    fail "dev list failed"
  fi
  
  # Test dev version-check
  if result=$(timeout 240 bash "$PROJECT_ROOT/dev.sh" version-check 2>&1) &&
      grep -Eq '[0-9]+ update\(s\) available' <<< "$result"; then
    pass "dev version-check runs successfully"
  else
    fail "dev version-check failed"
  fi
}

test_dev_cli_modes

# Summary
echo ""
echo "━━━ Results: $PASS passed, $FAIL failed ━━━"
[ "$FAIL" -eq 0 ] && [ "$PASS" -eq 13 ] || exit 1
