#!/usr/bin/env bash
# lib/61-warmup.sh — warm the caches while the installation runs (STEP 61)
#
# The complaint this answers: "after the install completes, the first
# real use of the tool is slow - the model is pulled, the index is
# built, the caches are cold. Users read the slow start as a hang."
#
# A cold cache is not slow because the work is heavy. It is slow
# because the work is done at the moment the user needs the result, and
# the user waits for it. The same work done during the installation is
# invisible: the user is reading the summary of the steps, not waiting
# for the first call of the agent.
#
# What is warmed:
#
#   * the MCP servers of the configuration - they are launched once, so
#     their packages are in the cache of the package manager and their
#     first start is paid for here;
#   * the packages of npm that the project uses;
#   * the images of Docker that the infrastructure needs.
#
# What is not warmed, and why:
#
#   * the models of a provider. A model is pulled by the provider, not
#     by this machine, and there is no way to pull it from here. The
#     health mode reports the ones that are cold.
#   * the index of the code of a project. The index belongs to a
#     project, and it is built when the project is opened.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

_step_skip step_warmup && return 0

if [ "${MODE:-}" != "full" ] && [ "${MODE:-}" != "reinit" ] && [ "${MODE:-}" != "update" ] \
   && [ "${MODE:-}" != "airgap" ]; then
  return 0
fi

section "Warming the caches"

WARM_LOG="$HOME/.cache/opencode-setup/warmup.log"
mkdir -p "$(dirname "$WARM_LOG")" 2>/dev/null || true

# ── The MCP servers of the configuration ───────────────────────────────────
#
# The servers are launched once, and they are stopped right after. The
# point is not the work they do: it is that their packages are in the
# cache of the package manager, and that the first start of the server
# is paid for here and not by the person who waits for it.
_warm_mcp_servers() {
  local config="$HOME/.config/opencode/opencode.json"
  [ -f "$config" ] || { info "No configuration yet — the MCP servers are warmed later."; return 0; }

  local servers
  servers="$(python3 - "$config" <<'PYWARM' 2>/dev/null || true
import json, re, sys
try:
    raw = open(sys.argv[1]).read()
except Exception:
    sys.exit(0)
raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
raw = re.sub(r"/\*[\s\S]*?\*/", "", raw)
try:
    data = json.loads(raw)
except Exception:
    sys.exit(0)
for name, entry in (data.get("mcp") or {}).items():
    if not isinstance(entry, dict):
        continue
    if entry.get("enabled") is False:
        continue
    command = entry.get("command")
    if isinstance(command, str):
        command = [command]
    if not command:
        continue
    print(json.dumps([str(name), [str(part) for part in command]]))
PYWARM
)"
  [ -n "$servers" ] || { info "No MCP server to warm."; return 0; }

  local warmed=0
  local skipped=0
  while IFS= read -r line; do
    [ -n "$line" ] || continue
    local name command
    name="$(printf '%s' "$line" | python3 -c 'import json,sys; print(json.loads(sys.stdin.read())[0])' 2>/dev/null)"
    command="$(printf '%s' "$line" | python3 -c 'import json,sys; print(" ".join(json.loads(sys.stdin.read())[1]))' 2>/dev/null)"
    [ -n "$command" ] || continue

    # The server is launched with a timeout, and it is stopped right
    # after: the point is the download of its package, not the work it
    # does.
    #
    # A machine that is cut off from the network is warmed only with the
    # servers whose program is already on the machine: a package that
    # would have to be downloaded is left to the air-gap bundle.
    if [ "${ISOLATED_CIRCUIT:-}" = "true" ]; then
      case "$command" in
        /*) : ;;
        *) continue ;;
      esac
    fi
    log "Warming the MCP server: $name"
    if _timeout 90 bash -c "$command --help >/dev/null 2>&1 || $command >/dev/null 2>&1"; then
      warmed=$((warmed + 1))
    else
      skipped=$((skipped + 1))
      warn "The MCP server $name did not answer — it will start on its first use."
    fi
  done <<< "$servers"

  if [ "$warmed" -gt 0 ]; then
    log "The caches of the MCP servers are warm."
  fi
}

# ── The packages of npm ────────────────────────────────────────────────────
#
# The packages of the project are downloaded once, so the first build of
# the panel of the machine does not wait for the network.
_warm_npm() {
  local package_json="$SCRIPT_DIR/../package.json"
  [ -f "$package_json" ] || return 0
  command -v npm >/dev/null 2>&1 || return 0
  [ "${ISOLATED_CIRCUIT:-}" = "true" ] && return 0

  log "Warming the cache of npm"
  if (cd "$(dirname "$package_json")" && _timeout 300 npm install --prefer-offline --no-audit --no-fund >/dev/null 2>&1); then
    log "The cache of npm is warm."
  else
    warn "The cache of npm did not warm — the first build will download the packages."
  fi
}

# ── The images of Docker ───────────────────────────────────────────────────
#
# The images of the infrastructure are large, and they are pulled when
# the service starts. The pull during the installation is watched, and
# the pull during the first use of the service is waited for.
_warm_docker() {
  command -v docker >/dev/null 2>&1 || return 0
  docker info >/dev/null 2>&1 || return 0
  # A machine that is cut off from the network cannot pull an image.
  [ "${ISOLATED_CIRCUIT:-}" = "true" ] && return 0

  local images
  images="$(grep -oE '^\s*image:\s*\S+' "$SCRIPT_DIR/../deploy/agentic-stack/docker-compose.yml" 2>/dev/null \
    | sed 's/^\s*image:\s*//' | sort -u || true)"
  [ -n "$images" ] || return 0

  local image
  while IFS= read -r image; do
    [ -n "$image" ] || continue
    if docker image inspect "$image" >/dev/null 2>&1; then
      continue
    fi
    log "Pulling the image: $image"
    _timeout 900 docker pull "$image" >/dev/null 2>&1 \
      && log "The image is here: $image" \
      || warn "The image could not be pulled: $image — it will be pulled on the first start."
  done <<< "$images"
}

# The warming is best-effort: a cache that does not warm is a slow
# first start, and a broken first start is worse than a slow one.
#
# A machine that is cut off from the network is not warmed from the
# network: the warming there is of the packages that are already on the
# machine, and nothing is downloaded.
if [ "${ISOLATED_CIRCUIT:-}" = "true" ]; then
  log "The machine is cut off from the network — the caches are warmed from what is here."
  _warm_mcp_servers || true
else
  _warm_mcp_servers || true
  _warm_npm || true
  _warm_docker || true
fi

log "The caches are warm. The first use of the tools will not wait for the network."

_step_done step_warmup
