#!/usr/bin/env bash
# ============================================================================
# Integration test for 18-opencode-json.sh — opencode.json generation
# Tests: Python config contains all expected sections, lsp_check calls,
#        plugin detection, MCP config structure
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
TESTS_PASS=0; TESTS_FAIL=0

assert() {
  local desc="$1" condition="$2"
  if (eval "$condition") &>/dev/null; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $desc" >&2
  fi
}

echo "=== Testing opencode.json generation ==="

JSON_GEN="$PROJECT_DIR/src/lib/18-opencode-json.sh"

# ── Structure checks ────────────────────────────────────────────────────────
assert "18-opencode-json.sh exists" "test -f \"$JSON_GEN\""
assert "Python inline block exists" "grep -q \"python3 <<'PYGEN'\" \"$JSON_GEN\""
assert "generate_opencode_json function" "grep -q 'generate_opencode_json()' \"$JSON_GEN\""

# ── MCP detection ───────────────────────────────────────────────────────────
EXPECTED_MCPS="context7 filesystem agentic-tools codegraph playwright agent-browser loopsense github postgres gitlab google-maps sequential-thinking memorylayer chrome-devtools git memory fetch time redis brave-search sqlite excalidraw context7-official notion"
for mcp in $EXPECTED_MCPS; do
  assert "MCP detection for $mcp" "grep -qE 'mcps\\[.${mcp}.\\]' \"$JSON_GEN\""
done
assert "Remote MCPs included (sentry)" "grep -qE 'sentry.*remote' \"$JSON_GEN\""
assert "Remote MCPs included (grep)" "grep -qE '\\\"grep\\\".*remote' \"$JSON_GEN\""

# ── LSP detection ───────────────────────────────────────────────────────────
EXPECTED_LSP="gopls rust-analyzer typescript pyright omnisharp yaml marksman taplo lua zls bash dockerfile css html json"
for lsp in $EXPECTED_LSP; do
  assert "LSP detection for $lsp" "grep -qE 'lsp_check.*\\\"$lsp\\\"' \"$JSON_GEN\""
done

# ── Plugin detection ────────────────────────────────────────────────────────
# ── Plugin architecture (tier-based registry, v2.0+) ─────────────────────
# Plugin names live in the installer (12-mcp-lsp.sh) + tier registry
# (~/.config/opencode/plugins.json); the generator only reads the registry.
assert "Plugin registry loader" "grep -q 'load_plugin_registry' \"$JSON_GEN\""
assert "Registry path plugins.json" "grep -q 'plugins.json' \"$JSON_GEN\""
assert "Tier: always" "grep -q '\"always\"' \"$JSON_GEN\""
assert "Tier: conditional" "grep -q '\"conditional\"' \"$JSON_GEN\""
assert "Tier: on_demand" "grep -q '\"on_demand\"' \"$JSON_GEN\""

MCP_LSP="$PROJECT_DIR/src/lib/12-mcp-lsp.sh"
REGISTRY="$PROJECT_DIR/src/data/plugins.json"

# The list of the plugins is read from the registry of the project, and
# the registry says which of them load on the version of OpenCode that
# is installed.
#
# The list used to be written in the module, and it named the plugins
# of the first version: nine of them do not load on the second one, and
# each of them is an error in the log of the agent and nothing else.
assert "the list of the plugins is read from the registry" "grep -q 'src/data/plugins.json' \"$MCP_LSP\""
assert "the registry is read" "grep -q 'plugins.json' \"$MCP_LSP\""

# The plugins that load are in the registry.
for plug in "@tarquinen/opencode-dcp" opencode-token-tracker opencode-auto-fallback opencode-supermemory opencode-swarm opencode-goal-plugin opencode-orchestrator; do
  assert "the registry names the plugin that loads: $plug" "grep -qF '\"$plug\"' \"$REGISTRY\""
done

# The plugins that do not load are in the registry as well - with the
# channel that says so.
for plug in opencode-codegraph opencode-vibeguard opencode-devcontainers opencode-scheduler opencode-background-agents opencode-conductor opencode-zellij-namer opencode-websearch-cited opencode-daytona; do
  assert "the registry names the plugin that does not load: $plug" "grep -qF '\"$plug\"' \"$REGISTRY\""
done

# ── Provider config ─────────────────────────────────────────────────────────
assert "Provider builder exists" "grep -q '_build_providers()' \"$JSON_GEN\""
for prov in deepseek opencode xai mimo minimax; do
  assert "Provider: $prov" "grep -qE '\\\"$prov\\\"' \"$JSON_GEN\""
done
assert "Provider fallback chains exist" "grep -q 'fallback' \"$JSON_GEN\""

# ── Config structure ────────────────────────────────────────────────────────
for key in model small_model default_agent autoupdate compaction provider tool_output watcher experimental lsp plugin mcp; do
  assert "Config includes $key" "grep -qE '\\\"$key\\\"' \"$JSON_GEN\""
done
assert "Config includes agent section" "grep -qE '\"agent\"' \"$JSON_GEN\""

# ── Cold-start test ─────────────────────────────────────────────────────────
assert "Cold-start verification exists" "grep -q 'cold-start' \"$JSON_GEN\""
assert "Cold-start iterates MCPs" "grep -q 'for mcp_name in' \"$JSON_GEN\""

# ── Valid JSON output marker ────────────────────────────────────────────────
assert "VALID marker exists" "grep -q 'VALID:' \"$JSON_GEN\""

echo
echo "=== test_opencode_json_gen.sh: $TESTS_PASS passed, $TESTS_FAIL failed ==="
[ "$TESTS_FAIL" -eq 0 ] || exit 1
