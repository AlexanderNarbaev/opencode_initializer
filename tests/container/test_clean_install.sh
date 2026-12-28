#!/usr/bin/env bash
# TEST_TIMEOUT=900
# Exercise the installer on fresh Debian machines with no host tools or credentials.
# Usage: bash tests/container/test_clean_install.sh [--keep] [--network]
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
IMAGE="debian:bookworm-slim"
KEEP=false
for arg in "$@"; do
  case "$arg" in
    --keep) KEEP=true ;;
    --network) : ;;  # Network access is already required to install packages.
    *) echo "Unknown option: $arg" >&2; exit 2 ;;
  esac
done

if ! docker info >/dev/null 2>&1; then
  echo "Clean install requires a working Docker daemon" >&2
  exit 2
fi

# Pass only the test script on stdin. Each run starts with a new filesystem.
run_in_container() {
  local name="opencode-init-clean-$$-$1"
  local options=(--rm)
  if [ "$KEEP" = true ]; then
    options=(--name "$name")
    echo "Keeping $name after the test"
  fi
  docker run -i "${options[@]}" \
    -v "$PROJECT_DIR:/src:ro" -w /src \
    -e HOME=/root -e SKIP_MIRROR_RESOLVE=true -e OPENCODE_ALLOW_ROOT=1 \
    -e DEBIAN_FRONTEND=noninteractive "$IMAGE" bash -euo pipefail -c '
      apt-get -o Acquire::Retries=2 update -qq
      apt-get -o Acquire::Retries=2 install -y -qq --no-install-recommends ca-certificates curl git jq >/dev/null
      exec bash -euo pipefail -s
    '
}

echo "=== Clean-machine install ($IMAGE) ==="
echo "--- Health report ---"
run_in_container health <<'HEALTH'
report="$(bash setup.sh --health </dev/null)"
grep -Eq 'Health: [0-9]+ passed, [0-9]+ failed' <<< "$report"
HEALTH
echo "PASS: health produced a diagnostic summary"

echo "--- Real headless installation ---"
run_in_container ci <<'CI'
config="$HOME/.config/opencode/opencode.json"
test ! -e "$config"
bash setup.sh --ci </dev/null > /tmp/ci.log 2>&1
grep -Fq 'CI opencode.json generated' /tmp/ci.log
grep -Fxq step_mcp_ci "$HOME/.cache/opencode-setup/progress"
if grep -Fxq step_mcp "$HOME/.cache/opencode-setup/progress" || [ -e "$HOME/.cache/chroma/onnx_models" ]; then
  echo "The headless install ran a workstation-only step" >&2
  exit 1
fi
if grep -Eq '— FAILED |CI opencode.json generation failed' /tmp/ci.log; then
  echo "A headless setup step failed" >&2
  exit 1
fi
# Check the outcome directly. The installer also reports non-fatal download errors.
export PATH="$HOME/.local/bin:$HOME/.n/bin:$HOME/.bun/bin:$HOME/.opencode/bin:$PATH"
for tool in bash curl git jq python3 node opencode bun; do
  command -v "$tool" >/dev/null || { echo "Missing after --ci: $tool" >&2; exit 1; }
  "$tool" --version >/dev/null
  echo "  Installed: $tool"
done
jq -e '
  (.agents.build.permissions | length > 0) and
  any(.policies[]; .action == "plugin.use" and .resource == "*" and .effect == "deny") and
  any(.policies[]; .action == "provider.use" and .resource == "*" and .effect == "deny")
' "$config" >/dev/null
for service in filesystem context7; do
  executable="$(jq -r --arg service "$service" '.mcp[$service] | select(.enabled == true) | .command[0]' "$config")"
  if [ ! -x "$executable" ]; then
    echo "Missing executable for $service in the generated configuration" >&2
    exit 1
  fi
  case "$service:${executable##*/}" in
    filesystem:mcp-server-filesystem|context7:context7-mcp|context7:c7-mcp-server) ;;
    *) echo "Unexpected MCP executable for $service" >&2; exit 1 ;;
  esac
  echo "  Configured executable: $service"
done

# A known invalid argument must fail for the expected reason, even on a configured host.
rc=0
diagnostic="$(bash setup.sh --ci --invalid-clean-install-option </dev/null 2>&1)" || rc=$?
test "$rc" = 1
grep -Fq 'Unknown: --invalid-clean-install-option' <<< "$diagnostic"
CI
echo "PASS: --ci installed the tools and agent rules, and rejected an invalid argument"

echo "--- Dry-run on a fresh machine ---"
run_in_container preview <<'PREVIEW'
plan="$(bash setup.sh --dry-run </dev/null)"
grep -Fq '[DRY] OpenCode CLI' <<< "$plan"
test ! -e "$HOME/.config/opencode/opencode.json"
PREVIEW
echo "PASS: preview included the agent and left the configuration absent"

echo "--- Generated configuration and repeat run ---"
run_in_container config <<'CONFIG'
config="$HOME/.config/opencode/opencode.json"
bash setup.sh --fix-config </dev/null >/dev/null
test -s "$config"
sed '/^[[:space:]]*\/\//d' "$config" | jq -e '
  (.agents.build.permissions | length > 0) and (.policies | length > 0) and (has("agent") | not)
' >/dev/null
first="$(sha256sum "$config")"
bash setup.sh --fix-config </dev/null >/dev/null
test "$(sha256sum "$config")" = "$first"
CONFIG
echo "PASS: --fix-config produced valid and repeatable agent configuration"
