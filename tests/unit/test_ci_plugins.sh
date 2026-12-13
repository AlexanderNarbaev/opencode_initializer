#!/usr/bin/env bash
# The agent of the runner of a pipeline is the agent of a machine.
#
# The mode of the runner installed the agent and the servers that
# matter, and no plugin: the agent of the pipeline had no record of what
# it spent and no way to go on when the provider that was chosen was
# gone.
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); echo "  ok   $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL $1"; }

# ── The mode of the runner installs the plugins ─────────────────────────────
if grep -q '12-mcp-lsp.sh' "$PROJECT_DIR/src/modes/ci.sh"; then
  pass "the mode of the runner installs the plugins"
else
  fail "the mode of the runner installs the plugins"
fi

# ── The configuration of the mode of the runner names the plugins ─────────
if grep -q '_ci_plugins()' "$PROJECT_DIR/src/modes/ci.sh"; then
  pass "the configuration of the mode of the runner names the plugins"
else
  fail "the configuration of the mode of the runner names the plugins"
fi

# ── The list comes from the registry of the plugins ───────────────────────
registry_count="$(python3 -c "
import json, os
path = os.path.join('''$PROJECT_DIR''', 'src', 'data', 'plugins.json')
with open(path) as handle:
    data = json.load(handle)
items = data.get('plugins') or []
names = [str(i.get('name')) for i in items
         if isinstance(i, dict) and str(i.get('channel')) == 'v2' and i.get('name')]
print(len(names))
" 2>/dev/null || echo 0)"

if [ "${registry_count:-0}" -gt 0 ]; then
  pass "the registry of the plugins holds the plugins of the version of the agent"
else
  fail "the registry of the plugins holds the plugins of the version of the agent"
fi

# ── A machine without a network takes the plugin from the bundle ─────────
#
# The bundle carries the tree of the plugins as npm installs it, and
# the tree is placed where the global installation of npm keeps its
# packages.
if grep -q 'offline-bundle/bundle/plugins/node_modules' "$PROJECT_DIR/src/lib/helpers.sh"; then
  pass "a machine without a network takes the plugin from the bundle"
else
  fail "a machine without a network takes the plugin from the bundle"
fi

if grep -q 'NPM_GLOBAL.*lib/node_modules' "$PROJECT_DIR/src/lib/helpers.sh"; then
  pass "the plugin of the bundle is placed where the agent looks for it"
else
  fail "the plugin of the bundle is placed where the agent looks for it"
fi

# ── The mode of the runner installs the servers that matter ───────────────
if grep -q 'CI_ESSENTIAL_MCP_NAMES' "$PROJECT_DIR/src/lib/12-mcp-lsp.sh"; then
  pass "the mode of the runner installs the servers that matter"
else
  fail "the mode of the runner installs the servers that matter"
fi

if grep -q 'CI_ESSENTIAL_MCP_NAMES=' "$PROJECT_DIR/src/lib/00-core.sh"; then
  pass "the list of the servers of the runner is named"
else
  fail "the list of the servers of the runner is named"
fi

# ── The list of the plugins is read in one place ──────────────────────────
#
# It was read by a program of its own, and that program failed when the
# Python of the machine was not in the path of the moment - so the
# configuration of the agent was written without a plugin.
plugin_reads="$(grep -c "plugins.json" "$PROJECT_DIR/src/modes/ci.sh" || echo 0)"
if [ "$plugin_reads" -eq 1 ]; then
  pass "the list of the plugins is read in one place"
else
  fail "the list of the plugins is read in one place (found $plugin_reads)"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ]
