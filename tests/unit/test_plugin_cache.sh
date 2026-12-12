#!/usr/bin/env bash
# The cache of the plugins of OpenCode holds the versions that were
# installed once.
#
# OpenCode loads a plugin from that cache as well as from the global
# installation, so a cache that holds an older version loads the older
# version too - and the agent ran two copies of the same plugin, one
# of them from a version that was replaced weeks ago.
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); echo "  ok   $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL $1"; }

# ── The module knows how to clear the cache ─────────────────────────────────
if grep -q '_prune_plugin_cache' "$PROJECT_DIR/src/lib/12-mcp-lsp.sh"; then
  pass "the module clears the cache of the plugins"
else
  fail "the module clears the cache of the plugins"
fi

# ── The clearing keeps what the machine has ────────────────────────────────
sandbox="$(mktemp -d /tmp/plugin-cache.XXXXXX)"
trap 'rm -rf "$sandbox"' EXIT

mkdir -p "$sandbox/home/.cache/opencode/packages/opencode-swarm@7.197.3"
mkdir -p "$sandbox/home/.cache/opencode/packages/opencode-current@1.0.0"
mkdir -p "$sandbox/home/.npm-global/lib/node_modules/opencode-swarm"
cat > "$sandbox/home/.npm-global/lib/node_modules/opencode-swarm/package.json" <<'JSON'
{"name": "opencode-swarm", "version": "7.207.9"}
JSON

HOME="$sandbox/home" bash -c '
  source "'"$PROJECT_DIR"'/src/lib/helpers.sh" >/dev/null 2>&1 || true
  source "'"$PROJECT_DIR"'/src/lib/12-mcp-lsp.sh" >/dev/null 2>&1 || true
  _prune_plugin_cache >/dev/null 2>&1 || true
' >/dev/null 2>&1

if [ -d "$sandbox/home/.cache/opencode/packages/opencode-swarm@7.197.3" ]; then
  fail "the version that is not the one that is installed is gone"
else
  pass "the version that is not the one that is installed is gone"
fi

if [ -d "$sandbox/home/.cache/opencode/packages/opencode-current@1.0.0" ]; then
  pass "the version that is installed is still there"
else
  fail "the version that is installed is still there"
fi

# ── The download cache is cleared as well ──────────────────────────────────
mkdir -p "$sandbox/home/.cache/opencode/npm/opencode-swarm@7.197.3"
HOME="$sandbox/home" bash -c '
  source "'"$PROJECT_DIR"'/src/lib/helpers.sh" >/dev/null 2>&1 || true
  source "'"$PROJECT_DIR"'/src/lib/12-mcp-lsp.sh" >/dev/null 2>&1 || true
  _prune_plugin_cache >/dev/null 2>&1 || true
' >/dev/null 2>&1

if [ -d "$sandbox/home/.cache/opencode/npm/opencode-swarm@7.197.3" ]; then
  fail "the archive of the version that is not installed is gone"
else
  pass "the archive of the version that is not installed is gone"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ]
