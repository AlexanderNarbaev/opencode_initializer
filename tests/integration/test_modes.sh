#!/usr/bin/env bash
# The modes that look at the machine - the health of it, the plan of the
# run - take minutes, and the bound of the run is one bound for every
# file of the suite.
# TEST_TIMEOUT=900
# tests/integration/test_modes.sh — Mode-specific integration tests
# Tests: health, ci, interactive, upgrade modes
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

PASS=0
FAIL=0
SKIP=0

pass() { PASS=$((PASS + 1)); echo -e "  \033[32m✓\033[0m $1"; }
fail() { FAIL=$((FAIL + 1)); echo -e "  \033[31m✗\033[0m $1"; }
skip() { SKIP=$((SKIP + 1)); echo -e "  \033[33m⊘\033[0m $1 (skipped)"; }

# Skip heavy mode tests in CI
if [ "${CI:-false}" = "true" ] || [ "${GITHUB_ACTIONS:-false}" = "true" ]; then
  IS_CI=true
else
  IS_CI=false
fi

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
  if [ "$IS_CI" = "true" ]; then
    skip "health mode (CI)"
    return
  fi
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

  if [ -n "$output" ]; then
    pass "health mode produces output"
  else
    fail "health mode produces no output"
  fi
}

test_health_mode

# Test: ci mode
echo ""
echo "--- CI Mode ---"

test_ci_mode() {
  if [ "$IS_CI" = "true" ]; then
    skip "ci mode (CI)"
    return
  fi
  # The CI mode is checked by the container test: it installs the
  # agent, the Node, the Python, the Bun and the servers that matter,
  # and it does the work of a machine that has never seen the
  # installer - which takes minutes, not seconds.
  #
  # Here the mode is checked for what it does to the configuration of
  # the agent: the mode writes a configuration of its own, and that
  # configuration has to be complete - the rules of the agent and the
  # limit on the providers are what keeps a repository from loading a
  # plugin of its own on the machine of the runner.
  #
  # The installation itself is checked by the container test, which
  # has the time for it. Here the mode is checked for the
  # configuration it writes: the mode writes a configuration of its
  # own, and that configuration has to be complete - the rules of the
  # agent and the limit on the providers are what keeps a repository
  # from loading a plugin of its own on the machine of the runner.
  local ci_home
  ci_home="$(mktemp -d "${TMPDIR:-/tmp}/modes-ci.XXXXXX")"
  # The steps of the installation are marked as done.
  #
  # The installation on a machine that has nothing takes minutes - the
  # Node, the Python, the agent, the Bun and the servers that matter -
  # and the test is about the configuration that the mode writes, not
  # about the installation. The installation is checked by the
  # container test, which has the time for it.
  mkdir -p "$ci_home/.cache/opencode-setup" \
    "$ci_home/.bun/install/global/node_modules/@modelcontextprotocol/server-filesystem" \
    "$ci_home/.bun/install/global/node_modules/@upstash/context7-mcp"
  for step in step_system step_node step_python step_opencode step_mcp; do
    echo "$step" >> "$ci_home/.cache/opencode-setup/progress"
  done
  # The Node of the machine is given to the installation.
  #
  # The mode of the CI writes the configuration, and the test is about
  # the configuration and not about the installation: the installation of
  # a machine that has nothing takes minutes — the Node, the Python, the
  # agent, the Bun and the servers that matter — and the test would
  # time out on a slow network instead of saying what it means to say.
  #
  # The Node of the machine is put on the path of the installation, and
  # the step of the Node sees that the state is there and skips it.
  local ci_path="$PATH"
  if command -v npm >/dev/null 2>&1; then
    ci_path="$(dirname "$(command -v npm)"):$ci_path"
  fi

  # The agent of the machine stands in for the installed one.
  #
  # The mode of the CI writes the configuration, and the test is about
  # the configuration and not about the installation. The installation of
  # the agent is a download of hundreds of megabytes, and the test would
  # time out on a slow network instead of saying what it means to say.
  #
  # The stand-in says the version that the project wants, and the step
  # of the agent sees that the state is there and skips it.
  local ci_bin="$ci_home/.local/bin"
  mkdir -p "$ci_bin"
  local wanted_opencode
  wanted_opencode="$(sed -nE 's/.*"opencode"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' \
    "$PROJECT_ROOT/src/data/tool-versions.json" 2>/dev/null | head -1)"
  {
    printf '#!/usr/bin/env bash\n'
    printf 'if [ "${1:-}" = "--version" ]; then echo "opencode%s"; exit 0; fi\n' "${wanted_opencode:-0.0.0}"
    printf 'exit 0\n'
  } > "$ci_bin/opencode"
  chmod +x "$ci_bin/opencode"
  ci_path="$ci_bin:$ci_path"
  if HOME="$ci_home" PATH="$ci_path" CI_MODE=true MODE=ci timeout 300 bash "$PROJECT_ROOT/setup.sh" --ci >/dev/null 2>&1; then
    local ci_config="$ci_home/.config/opencode/opencode.json"
    if [ ! -f "$ci_config" ]; then
      fail "ci mode wrote no configuration"
    elif ! grep -q '"plugin.use"' "$ci_config"; then
      fail "ci mode wrote a configuration without the rules that stop a repository from loading its own plugins"
    elif ! grep -q '"agents"' "$ci_config"; then
      fail "ci mode wrote a configuration without the rules of the agent"
    else
      pass "ci mode runs successfully"
    fi
  else
    fail "ci mode failed"
  fi
  rm -rf "$ci_home"
}

test_ci_mode

# Test: dry-run mode
echo ""
echo "--- Dry-Run Mode ---"

test_dry_run_mode() {
  if [ "$IS_CI" = "true" ]; then
    skip "dry-run mode (CI)"
    return
  fi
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
  if timeout "${DRY_RUN_TIMEOUT:-240}" bash "$PROJECT_ROOT/setup.sh" --dry-run >/dev/null 2>&1; then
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
  if [ "$IS_CI" = "true" ]; then
    skip "dev health (CI)"
    skip "dev list (CI)"
    skip "dev version-check (CI)"
    return
  fi
  # Test dev health
  if timeout 300 bash "$PROJECT_ROOT/dev.sh" health >/dev/null 2>&1; then
    pass "dev health runs successfully"
  else
    fail "dev health failed"
  fi
  
  # Test dev list
  if timeout 60 bash "$PROJECT_ROOT/dev.sh" list >/dev/null 2>&1; then
    pass "dev list runs successfully"
  else
    fail "dev list failed"
  fi
  
  # Test dev version-check
  if timeout 240 bash "$PROJECT_ROOT/dev.sh" version-check >/dev/null 2>&1; then
    pass "dev version-check runs successfully"
  else
    fail "dev version-check failed"
  fi
}

test_dev_cli_modes

# Summary
echo ""
echo "━━━ Results: $PASS passed, $FAIL failed, $SKIP skipped ━━━"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
