#!/usr/bin/env bash
# update-platform-manifest.sh — regenerate the machine-readable inventory.
#
# src/data/platform-manifest.json is a contract for tooling, not prose: the
# counts in it are the ones a program reads. That makes it the opposite of
# the documentation - it must carry the numbers - and it also makes it a
# thing that goes stale the moment the code moves.
#
# So the numbers are regenerated from the code instead of being maintained
# by hand, and scripts/check-doc-counts.sh fails when they disagree.
#
# Usage:
#   bash scripts/update-platform-manifest.sh          # rewrite the manifest
#   bash scripts/update-platform-manifest.sh --check  # report, change nothing
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

MANIFEST="src/data/platform-manifest.json"

# The forges of the organization.
#
# The forges are the places where the work of the machine becomes visible
# to the people, and the count of them is a contract for the tooling.
FORGES=0
if [ -f src/data/forges.json ]; then
  FORGES=$(jq -r '.forges | length // 0' src/data/forges.json 2>/dev/null || echo 0)
fi

[ -f "$MANIFEST" ] || { echo "missing $MANIFEST" >&2; exit 1; }

# ── Ground truth from the code ───────────────────────────────────────────
MODULES=$(find src/lib -maxdepth 1 -name '*.sh' | wc -l | tr -d ' ')
TESTS=$(find tests/unit tests/integration tests/e2e -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
UNIT=$(find tests/unit -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
INTG=$(find tests/integration -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
E2E=$(find tests/e2e -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
PROVIDERS=$(jq '.providers | length' src/data/providers.json)
MCP=$(jq '.mcp | length' opencode.json)
MCP_ACTIVE=$(jq '[.mcp[] | select(.enabled != false)] | length' opencode.json)
LSP=$(jq '.lsp | length' opencode.json)
PLUGINS=$(jq '.plugin | length' opencode.json)
ORCH=$(wc -l < setup.sh | tr -d ' ')

# The version of the manifest is the version of the project.
#
# The manifest carried a version of its own, and the version of the
# manifest was the version of the project as it was when the manifest
# was last written. The gate that says that the places agree caught it,
# and the catch was right: the manifest is a contract for the tools, and
# a contract that says a version of the project that is not the version
# of the project is a contract that lies.
VERSION=$(jq -r '.version' package.json)

# jq rewrites the file, so the key order and the formatting of the untouched
# parts are preserved by writing the values back into the existing document
# rather than by building a new one.
TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT

jq --arg version "$VERSION" \
   --argjson modules "$MODULES" \
   --argjson tests "$TESTS" \
   --argjson unit "$UNIT" \
   --argjson intg "$INTG" \
   --argjson e2e "$E2E" \
   --argjson providers "$PROVIDERS" \
   --argjson mcp "$MCP" \
   --argjson mcp_active "$MCP_ACTIVE" \
   --argjson lsp "$LSP" \
   --argjson plugins "$PLUGINS" \
   --argjson orch "$ORCH" \
   --argjson forges "$FORGES" \
   '.version = $version
    | .modules.count = $modules
    | .tests.test_files = ($tests | tostring)
    | .tests.suites.unit = ($unit | tostring)
    | .tests.suites.integration = $intg
    | .tests.suites.e2e = $e2e
    | .providers.total = $providers
    | .mcp_servers = $mcp
    | .mcp_servers_active = $mcp_active
    | .lsp_servers = $lsp
    | .plugins = $plugins
    | .orchestrator_lines = $orch
    | .forges.total = $forges' \
   "$MANIFEST" > "$TMP"

if [ "${1:-}" = "--check" ]; then
  if diff -q "$MANIFEST" "$TMP" >/dev/null 2>&1; then
    echo "platform-manifest: OK (up to date)"
    exit 0
  fi
  echo "platform-manifest: STALE — run: bash scripts/update-platform-manifest.sh" >&2
  diff "$MANIFEST" "$TMP" | head -20 >&2
  exit 1
fi

cp "$TMP" "$MANIFEST"
echo "platform-manifest: updated (modules=$MODULES tests=$TESTS providers=$PROVIDERS mcp=$MCP/$MCP_ACTIVE lsp=$LSP plugins=$PLUGINS orchestrator=$ORCH)"
