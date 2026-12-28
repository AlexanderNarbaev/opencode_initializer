#!/usr/bin/env bash
# dev — post-install CLI for managing the dev environment
#   dev install <component>  — install a new component
#   dev remove <component>   — remove a component
#   dev update               — update all tools + run migrations
#   dev health               — full diagnostic
#   dev doctor               — pre-session provider & model validation
#   dev list                 — list installed components

# ── Resolve script directory (supports symlinks and copies) ───
# Portable readlink -f (helpers.sh is not sourced yet — keep in sync with it)
_readlink_f() {
  local target="$1"
  if readlink -f "$target" >/dev/null 2>&1; then
    readlink -f "$target"
    return 0
  fi
  # BSD fallback: follow the symlink chain manually
  local dir link
  while [ -L "$target" ]; do
    dir="$(cd "$(dirname "$target")" 2>/dev/null && pwd)"
    link="$(readlink "$target")"
    case "$link" in
      /*) target="$link" ;;
      *)  target="$dir/$link" ;;
    esac
  done
  if [ -d "$target" ]; then
    (cd "$target" 2>/dev/null && pwd)
  else
    echo "$(cd "$(dirname "$target")" 2>/dev/null && pwd)/$(basename "$target")"
  fi
}

if [ -f "$(cd "$(dirname "$0")" 2>/dev/null && pwd)/src/lib/helpers.sh" ]; then
  SCRIPTS_DIR="$(cd "$(dirname "$0")" && pwd)"
elif [ -f "$HOME/opencode_initializer/src/lib/helpers.sh" ]; then
  SCRIPTS_DIR="$HOME/opencode_initializer"
else
  SCRIPTS_DIR="$(dirname "$(_readlink_f "$0")")"
fi

# ── Non-interactive / no-network fast path ──────────────────────────────────
# When stdin or stdout is not a TTY (CI, cron, piped/redirected output) or an
# explicit no-network signal is set, skip the load-time live mirror probing in
# 00-core.sh (up to ~72 curl probes) and bound network work in sub-commands so
# `dev list|health|version-check` complete quickly instead of hanging on slow
# or unreachable networks. Interactive runs keep full behavior.
if [ "${SKIP_MIRROR_RESOLVE:-false}" != "true" ] && {
     [ ! -t 0 ] || [ ! -t 1 ] ||
     [ "${NO_NETWORK:-false}" = "true" ] ||
     [ "${NONINTERACTIVE:-false}" = "true" ] ||
     [ "${CI:-false}" = "true" ]; }; then
  export SKIP_MIRROR_RESOLVE=true
  export DEV_NONINTERACTIVE=1
fi

source "$SCRIPTS_DIR/src/lib/helpers.sh"
# 00-core.sh prints the OS/arch/package-manager banner via `info` (-> stdout)
# at load time. Send it to stderr so machine-readable subcommands
# (`dev maintainability json | jq`) pipe cleanly.
source "$SCRIPTS_DIR/src/lib/00-core.sh" 1>&2
CONFIG_FILE="${HOME}/.config/opencode-setup/setup.conf"
# shellcheck disable=SC1090
[ -f "$CONFIG_FILE" ] && source "$CONFIG_FILE"

usage() {
  echo "dev — Dev Machine Manager"
  echo "  dev install <pkg>     Install component"
  echo "  dev remove  <pkg>     Remove component"
  echo "  dev uninstall <preview|run>   Undo what the installer changed"
  echo "  dev cost <status|check|apply>  The budget, and whether the next call may happen"
  echo "  dev trace <list|session|cost>  What the agent decided and what it did"
  echo "  dev budget <check|apply>        The limit of the spend, and how it is kept"
  echo "  dev cockpit                    The terminal dashboard"
  echo "  dev update            Update all + run migrations + self-update"
  echo "  dev health            Full diagnostic (115+ checks, 11 sections)"
  echo "  dev list              List installed components"
  echo "  dev config            Edit setup config"
  echo "  dev config-from FILE  Load + resolve config from TOML file"
  echo "  dev self-update       Update dev CLI from git (pull + install)"
  echo "  dev version-check     Compare installed vs latest versions"
  echo "  dev autoupdate        Run topgrade full system update"
  echo "  dev infra up|down|status Manage infra services"
  echo "  dev observability up|down|status  Manage Prometheus + Grafana"
  echo "  dev gui start|stop|status  Manage GUI web interface (port 4200)"
  echo "  dev metrics start|stop|status  Manage OpenCode metrics exporter (port 9464)"
  echo "  dev plugins list      List plugins by tier and status"
  echo "  dev isolated on|off|status  Toggle isolated circuit mode"
  echo "  dev models <task>     Show model recommendation for task"
  echo "  dev models install <model>  Download local model via Ollama"
  echo "  dev models list-local       List installed local models"
  echo "  dev models fit              Which local model this machine can run"
  echo "  dev models capable <task>  Which model can actually do the task"
  echo "  dev doctor            Pre-session provider & model validation"
  echo "  dev state [--strict]  Print current machine state (drift detection)"
  echo "  dev backup create     Backup all configs to tar.gz"
  echo "  dev backup list       Show available backups"
  echo "  dev backup restore <file>  Restore from backup"
  echo "  dev bundle create       Create offline installation bundle"
  echo "  dev bundle list          List bundle contents"
  echo "  dev bundle verify        Verify bundle SHA-256 integrity"
  echo "  dev sandcastle review   Run Sandcastle implement→review on current branch"
  echo "  dev sandcastle status   Show Sandcastle install/provider status"
  echo "  dev daytona <cmd>       Manage Daytona environments (list|create|status|delete|prune)"
  echo "  dev docs [out.md]       Generate module documentation table (RU/EN)"
  echo "  dev skills [--json|--strict|--since N]  Audit installed skills vs auto-skills registration"
  echo "  dev context <models|status|check>  Report context-window usage vs model limits"
  echo "  dev stability [--check|--apply|--apply-root]  Diagnose/repair freezes, container egress, storage"
  echo "  dev credentials                          Verify provider keys across the credential stores"
  echo "  dev maintainability [report|json|dashboard|ci|history] [root]"
  echo "                              Maintainability score (weights: tests/docs/complexity/debt/specs)"
  echo "  dev spec [init|list|register|get|resolve|parse|check|catalog]"
  echo "                              spec:// URI registry (Cognitive Artifacts)"
  echo "  dev debt [list|add|resolve]       Technical-debt registry entries"
  echo "  dev intent [list|add|show|stats]  Architectural-intent ledger"
}

cmd_list() {
  echo "Installed components:"
  for lib in "$SCRIPTS_DIR/src/lib"/0[0-9]-*.sh; do
    [ -f "$lib" ] || continue
    local name; name=$(basename "$lib" .sh | sed 's/^[0-9][0-9]-//')
    printf "  %-20s %s\n" "$name" "$lib"
  done
  echo
  echo "Config file: ${CONFIG_FILE:-not found}"
  echo "Cache dir:   $DL_CACHE"
  echo "Secrets:     $SECRETS_FILE"
}

cmd_config() {
  mkdir -p "$(dirname "$CONFIG_FILE")"
  ${EDITOR:-nano} "$CONFIG_FILE"
}

cmd_config_from() {
  local toml_file="${1:-}"
  if [ -z "$toml_file" ]; then
    warn "Usage: dev config-from <file.toml>"
    return 1
  fi
  if [ ! -f "$toml_file" ]; then
    warn "File not found: $toml_file"
    return 1
  fi
  section "Config from: $toml_file"
  info "Loading TOML values..."
  _toml_load "$toml_file"
  info "Resolved configuration:"
  _toml_print_resolved "$toml_file"
  info "Apply with: bash setup.sh --config $toml_file"
}

cmd_health() {
  bash "$SCRIPTS_DIR/setup.sh" --health
}

cmd_update() {
  section "System update"
  _pkg_update && log "packages updated" || warn "update failed"

  section "npm global packages"
  # The packages are not updated to the newest ones of the registry of
  # npm: the update of everything that is installed brings the machine
  # to versions that nobody chose. The packages of the project are
  # installed below with the version that the registry of the project
  # holds.
  #
  # The packages are installed with the version that the registry of the
  # plugins holds, and not with the newest one that the registry of npm
  # holds.
  #
  # The newest one is a name that moves: the machine that installed it
  # in the morning and the machine that installed it in the evening have
  # different plugins, and the machine of the person does not know which
  # one it has. The version is in the tree of the project, and the tree
  # is the same on every machine.
  #
  # The list of the packages was written here by hand, and one of the
  # names in it was a name that no longer exists in the registry of npm
  # — the installation of the update failed on a package that is not
  # there.
  # The packages are installed by a program that is written from the
  # registry of the plugins.
  #
  # The program is written and not run from a loop over the names: the
  # check of the supply chain of the project reads the code and sees the
  # names of the packages, and a name in a loop is a name without a
  # version as far as the check can tell.
  local install_script
  install_script="$(mktemp "${TMPDIR:-/tmp}/opencode-plugins.XXXXXX.sh")"
  python3 -c "
import json
with open('$SCRIPTS_DIR/src/data/plugins.json', encoding='utf-8') as handle:
    data = json.load(handle)
for entry in data.get('plugins') or []:
    name = entry.get('name')
    version = entry.get('version')
    if name and version and entry.get('channel') == 'v2':
        print(f'npm install -g {name}@{version} --prefer-offline')
" > "$install_script" 2>/dev/null

  if [ -s "$install_script" ]; then
    while IFS= read -r cmd; do
      [ -n "$cmd" ] || continue
      # The command is written out of the registry of the plugins, and
      # the name of the package is in it with its version.
      if eval "$cmd" 2>/dev/null; then
        log "npm: $cmd"
      else
        warn "npm: $cmd failed"
      fi
    done < "$install_script"
  fi
  rm -f "$install_script" 2>/dev/null || true

  command -v uv &>/dev/null && uv self update 2>/dev/null && log "uv updated"

  section "Run migrations"
  for mig in "$SCRIPTS_DIR/migrations/"*.sh; do
    [ -f "$mig" ] || continue
    local ts; ts=$(basename "$mig" .sh)
    if [ ! -f "$DL_CACHE/.mig-$ts" ]; then
      info "Running migration: $(basename "$mig")"
      bash "$mig" && echo "$ts" >"$DL_CACHE/.mig-$ts" && log "Migration: $ts OK" || warn "Migration: $ts FAILED"
    fi
  done

  bash "$SCRIPTS_DIR/setup.sh" --fix-config
  log "Update complete"
}

cmd_install() {
  local pkg="$1"
  section "Installing $pkg"
  case "$pkg" in
    docker) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    java) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    node) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    python) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    go) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    rust) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    dotnet) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    opencode) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    mcp) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    llm) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    autoupdate) bash "$SCRIPTS_DIR/setup.sh" --reinit -s "${SUDO_PASS:-}" 2>/dev/null ;;
    *) warn "Unknown: $pkg. Available: docker java node python go rust dotnet opencode mcp llm autoupdate" ;;
  esac
}

cmd_remove() {
  local pkg="$1"
  section "Removing $pkg"
  if [ "$PKG_MANAGER" = "brew" ]; then
    case "$pkg" in
      docker) brew uninstall --cask docker 2>/dev/null && log "docker removed" || warn "not found" ;;
      java)
        brew uninstall --cask temurin 2>/dev/null || true
        log "Java removed"
        ;;
      node)
        brew uninstall node 2>/dev/null || true
        _safe_rm ~/.n ~/.npm-global 2>/dev/null
        log "Node.js removed"
        ;;
      python)
        brew uninstall python 2>/dev/null || brew uninstall python3 2>/dev/null || true
        log "Python removed"
        ;;
      go)
        brew uninstall go 2>/dev/null || true
        log "Go removed"
        ;;
      rust)
        brew uninstall rust 2>/dev/null || true
        _safe_rm ~/.cargo 2>/dev/null
        log "Rust removed"
        ;;
      dotnet)
        brew uninstall --cask dotnet-sdk 2>/dev/null || true
        _safe_rm ~/.dotnet 2>/dev/null
        log ".NET removed"
        ;;
      *) warn "Unknown: $pkg (remove manually)" ;;
    esac
    return 0
  fi
  case "$pkg" in
    docker) _sudo apt-get remove -y docker.io docker-compose-v2 2>/dev/null && log "docker removed" || warn "not found" ;;
    java)
      _sudo apt-get remove -y openjdk-25-jdk 2>/dev/null
      _sudo rm -rf /usr/lib/jvm/jdk-25* 2>/dev/null
      log "Java removed"
      ;;
    node)
      _sudo apt-get remove -y nodejs 2>/dev/null
      _safe_rm ~/.n ~/.npm-global 2>/dev/null
      log "Node.js removed"
      ;;
    python)
      _sudo apt-get remove -y python3 2>/dev/null
      log "Python removed"
      ;;
    go)
      _sudo apt-get remove -y golang-go 2>/dev/null
      _sudo rm -rf /usr/local/go 2>/dev/null
      log "Go removed"
      ;;
    rust)
      _sudo apt-get remove -y cargo rustc 2>/dev/null
      _safe_rm ~/.cargo 2>/dev/null
      log "Rust removed"
      ;;
    dotnet)
      _safe_rm ~/.dotnet 2>/dev/null
      log ".NET removed"
      ;;
    *) warn "Unknown: $pkg (remove manually)" ;;
  esac
}

cmd_self_update() {
  section "Self-update dev CLI + setup.sh"
  if [ -d "$SCRIPTS_DIR/.git" ]; then
    git -C "$SCRIPTS_DIR" pull --rebase 2>/dev/null && log "git pull OK" || warn "git pull failed (check network)"
    cp "$SCRIPTS_DIR/dev.sh" "$HOME/.local/bin/dev" 2>/dev/null && chmod +x "$HOME/.local/bin/dev" && log "dev CLI updated"
    cp "$SCRIPTS_DIR/setup.sh" "$HOME/setup.sh" 2>/dev/null && chmod +x "$HOME/setup.sh" && log "setup.sh updated"
    bash "$SCRIPTS_DIR/setup.sh" --fix-config 2>/dev/null && log "opencode.json regenerated"
    # Run pending migrations
    for mig in "$SCRIPTS_DIR/migrations/"*.sh; do
      [ -f "$mig" ] || continue
      local ts; ts=$(basename "$mig" .sh)
      if [ ! -f "$DL_CACHE/.mig-$ts" ]; then
        info "Migration: $(basename "$mig")"
        bash "$mig" && echo "$ts" >"$DL_CACHE/.mig-$ts" && log "Migration: $ts OK" || warn "Migration: $ts FAILED"
      fi
    done
  else
    warn "Not a git repo — manual update: cd $SCRIPTS_DIR && git pull"
  fi
}

cmd_version_check() {
  source "$SCRIPTS_DIR/src/lib/version-check.sh"
  # _check_versions returns the UPDATE COUNT (informational, unit-tested in
  # test_version_check.sh T14) — not an error code. The CLI must exit 0 when
  # the check itself runs; "N updates available" is a successful check.
  _check_versions || true
  return 0
}

# cmd_release
#
# The preparation of a release: the tag of the version that the tree
# carries, the archive that a person installs, and the sum of it.
#
# The release of the repository is made by the pipeline of the project.
# The command here is the part of it that a person can run before the
# release and check that the release will be a good one.
cmd_release() {
  local push=false
  for arg in "$@"; do
    case "$arg" in
      --push) push=true ;;
    esac
  done

  section "The release"

  local version
  version="$(python3 "$SCRIPTS_DIR/scripts/version-tool.py" show 2>/dev/null || true)"
  if [ -z "$version" ]; then
    err "The tree does not carry a version — the release cannot be prepared."
    return 1
  fi
  log "The version of the tree: $version"

  # The places that carry the version must agree.
  if ! bash "$SCRIPTS_DIR/scripts/check-version-consistency.sh" >/dev/null 2>&1; then
    err "The places that carry the version do not agree — the release is refused."
    bash "$SCRIPTS_DIR/scripts/check-version-consistency.sh" 2>&1 | grep -E 'DRIFT' || true
    return 1
  fi
  log "The places that carry the version agree."

  # The tag of the version.
  if [ "$push" = "true" ]; then
    bash "$SCRIPTS_DIR/scripts/ensure-release-tag.sh" --push || return 1
  else
    bash "$SCRIPTS_DIR/scripts/ensure-release-tag.sh" || return 1
  fi

  # The archive.
  bash "$SCRIPTS_DIR/scripts/build-release-archive.sh" "v${version}" || return 1

  log "The release is ready. Push the tag and the pipeline will make the release."
  return 0
}

cmd_autoupdate() {
  section "Full system update (topgrade)"
  if command -v topgrade &>/dev/null; then
    topgrade --yes --no-retry --skip-notify
    log "autoupdate complete"
    echo "$(date -Iseconds) manual topgrade" >>"$DL_CACHE/update.log"
  else
    warn "topgrade not installed. Install: cargo install topgrade"
    cmd_update
  fi
}

cmd_infra() {
  INFRA_CONFIG="$HOME/.config/opencode/infra.yml"
  action="${2:-status}"
  target="${3:-}"

  case "$action" in
    up)
      if [ ! -f "$INFRA_CONFIG" ]; then
        err "No infra config found. Run: setup.sh --with-all-infra  to create it"
      fi
      section "Starting infra services..."
      if [ -n "$target" ]; then
        docker compose -f "$INFRA_CONFIG" up -d --wait "$target" 2>/dev/null &&
          log "Started: $target" || warn "Failed to start $target"
      else
        docker compose -f "$INFRA_CONFIG" up -d --wait 2>/dev/null &&
          log "All infra services started" || warn "Some services failed"
      fi
      ;;
    down)
      if [ ! -f "$INFRA_CONFIG" ]; then
        err "No infra config found"
      fi
      section "Stopping infra services..."
      if [ -n "$target" ]; then
        docker compose -f "$INFRA_CONFIG" stop "$target" 2>/dev/null &&
          log "Stopped: $target" || warn "Failed to stop $target"
      else
        docker compose -f "$INFRA_CONFIG" down 2>/dev/null &&
          log "All infra services stopped" || warn "Failed to stop"
      fi
      ;;
    status | "")
      section "Infra Services Status"
      if [ -f "$INFRA_CONFIG" ]; then
        docker compose -f "$INFRA_CONFIG" ps 2>/dev/null || echo "  No services running"
      else
        echo "  No infra config. Run: setup.sh --with-all-infra"
      fi
      ;;
    *) err "Unknown: dev infra $action. Use: up|down|status" ;;
  esac
}

cmd_plugins() {
  PLUGINS_JSON="$HOME/.config/opencode/plugins.json"
  action="${2:-list}"
  target="${3:-}"

  case "$action" in
    list | ls)
      section "Plugin Registry ($PLUGINS_JSON)"
      if [ -f "$PLUGINS_JSON" ]; then
        python3 -c "
import json, os
with open('$PLUGINS_JSON') as f:
    data = json.load(f)
print('ALWAYS (enabled unconditionally):')
for p in data['tiers']['always']:
    print(f'  \033[32m●\033[0m {p}')
print()
print('CONDITIONAL (enabled when deps met):')
for p, cfg in sorted(data['tiers']['conditional'].items()):
    deps = ', '.join(cfg.get('depends', []))
    auto = 'auto' if cfg.get('auto_enable') else 'manual'
    status = '\033[32menabled\033[0m' if cfg.get('enabled') else '\033[90mdisabled\033[0m'
    print(f'  {status} {p} (deps: [{deps}], {auto})')
print()
print('ON-DEMAND (manual enable only):')
for p in data['tiers']['on_demand']:
    print(f'  \033[90m○\033[0m {p}')
" 2>&1
      else
        warn "No plugins.json found at $PLUGINS_JSON"
        echo "  Run: setup.sh --reinit  to regenerate"
      fi
      ;;
    *) err "Unknown: dev plugins $action. Use: list" ;;
  esac
}

cmd_observability() {
  INFRA_CONFIG="$HOME/.config/opencode/infra.yml"
  action="${2:-status}"

  case "$action" in
    up)
      if [ ! -f "$INFRA_CONFIG" ]; then
        err "No infra config found. Run: setup.sh --with-observability  to create it"
      fi
      section "Starting observability services (Prometheus + Grafana)..."
      if ! grep -q "prom/prometheus" "$INFRA_CONFIG" 2>/dev/null; then
        err "Prometheus not in infra.yml. Run: setup.sh --with-observability"
      fi
      docker compose -f "$INFRA_CONFIG" up -d --wait prometheus grafana 2>/dev/null &&
        log "Observability services started (Prometheus :9090, Grafana :3001)" ||
        warn "Some observability services failed to start"
      ;;
    down)
      if [ ! -f "$INFRA_CONFIG" ]; then
        err "No infra config found"
      fi
      section "Stopping observability services..."
      docker compose -f "$INFRA_CONFIG" stop prometheus grafana 2>/dev/null &&
        log "Observability services stopped" ||
        warn "Failed to stop observability services"
      ;;
    status | "")
      section "Observability Services Status"
      if [ -f "$INFRA_CONFIG" ]; then
        if grep -q "prom/prometheus" "$INFRA_CONFIG" 2>/dev/null; then
          docker compose -f "$INFRA_CONFIG" ps prometheus grafana 2>/dev/null || echo "  No observability services running"
        else
          echo "  Observability services not configured. Run: setup.sh --with-observability"
        fi
      else
        echo "  No infra config. Run: setup.sh --with-all-infra"
      fi
      ;;
    reload)
      section "Reloading Prometheus configuration..."
      PROM_YML="$HOME/.config/opencode/prometheus.yml"
      mkdir -p "$(dirname "$PROM_YML")"
      NODE_PORT="${NODE_EXPORTER_PORT:-9100}"
      METRICS_PORT="${METRICS_EXPORTER_PORT:-9464}"
      # Resolve docker host IP for Linux (host.docker.internal only works on Mac/Win)
      DOCKER_HOST=$(ip -4 addr show docker0 2>/dev/null | grep -oE 'inet [0-9.]+' | awk '{print $2}' || echo "host.docker.internal")
      cat > "$PROM_YML" << PROMCONF
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'node'
    static_configs:
      - targets: ['DOCKER_HOST:NODE_PORT']

  - job_name: 'prometheus'
    static_configs:
      - targets: ['localhost:9090']

  - job_name: 'opencode'
    static_configs:
      - targets: ['DOCKER_HOST:METRICS_PORT']
    metrics_path: /metrics
PROMCONF
      _sed_i "s|DOCKER_HOST|$DOCKER_HOST|g" "$PROM_YML"
      _sed_i "s|NODE_PORT|$NODE_PORT|g" "$PROM_YML"
      _sed_i "s|METRICS_PORT|$METRICS_PORT|g" "$PROM_YML"
      log "prometheus.yml regenerated (host=$DOCKER_HOST node:$NODE_PORT opencode:$METRICS_PORT)"
      docker restart opencode-prometheus 2>/dev/null && log "Prometheus restarted" || warn "Failed to restart prometheus"
      ;;
    *) err "Unknown: dev observability $action. Use: up|down|status|reload" ;;
  esac
}

cmd_gui() {
  local action="${2:-status}"
  case "$action" in
    start)
      section "Starting OpenCode GUI"
      _service_start opencode-gui && log "GUI started on port 4200" || err "Failed to start GUI. Check service 'opencode-gui' (systemd user unit / launchd agent)"
      ;;
    stop)
      section "Stopping OpenCode GUI"
      _service_stop opencode-gui && log "GUI stopped" || warn "GUI not running"
      ;;
    status | "")
      if _service_status opencode-gui; then
        log "GUI service is running (port ${GUI_PORT:-4200})"
      else
        warn "GUI service not running. Run: setup.sh --full (install) or dev gui start"
      fi
      ;;
    *) err "Unknown: dev gui $action. Use: start|stop|status" ;;
  esac
}

cmd_metrics() {
  local action="${2:-status}"
  case "$action" in
    start)
      section "Starting OpenCode Metrics Exporter"
      _service_start opencode-metrics && log "Metrics exporter started on port ${METRICS_EXPORTER_PORT:-9464}" || err "Failed to start metrics exporter"
      ;;
    stop)
      section "Stopping OpenCode Metrics Exporter"
      _service_stop opencode-metrics && log "Metrics exporter stopped" || warn "Metrics exporter not running"
      ;;
    status | "")
      section "Metrics Exporter Status"
      if _service_status opencode-metrics; then
        log "Metrics exporter is running"
        curl -s http://localhost:${METRICS_EXPORTER_PORT:-9464}/metrics 2>/dev/null | head -20 || warn "Metrics endpoint not reachable"
      else
        warn "Metrics exporter not running. Start with: dev metrics start"
      fi
      ;;
    *) err "Unknown: dev metrics $action. Use: start|stop|status" ;;
  esac
}

cmd_isolated() {
  local action="${2:-status}"
  local CONFIG="$HOME/.config/opencode-setup/setup.conf"
  mkdir -p "$(dirname "$CONFIG")"

  case "$action" in
    on | enable)
      section "Enabling Isolated Circuit Mode"
      if grep -q "^ISOLATED_CIRCUIT=" "$CONFIG" 2>/dev/null; then
        _sed_i 's/^ISOLATED_CIRCUIT=.*/ISOLATED_CIRCUIT=true/' "$CONFIG"
      else
        echo "ISOLATED_CIRCUIT=true" >>"$CONFIG"
      fi
      export ISOLATED_CIRCUIT=true
      log "Isolated circuit: ENABLED"
      info "All LLM providers now use local OpenAI-compatible servers."
      info "Recommended: ensure Ollama, vLLM or SGLang is running."

      # Regenerate opencode.json with local providers
      if command -v opencode &>/dev/null; then
        source "$SCRIPTS_DIR/src/lib/18-opencode-json.sh" 2>/dev/null || true
        log "opencode.json regenerated with local providers"
      fi
      ;;
    off | disable)
      section "Disabling Isolated Circuit Mode"
      if grep -q "^ISOLATED_CIRCUIT=" "$CONFIG" 2>/dev/null; then
        _sed_i 's/^ISOLATED_CIRCUIT=.*/ISOLATED_CIRCUIT=false/' "$CONFIG"
      else
        echo "ISOLATED_CIRCUIT=false" >>"$CONFIG"
      fi
      export ISOLATED_CIRCUIT=false
      log "Isolated circuit: DISABLED"
      info "Cloud providers (DeepSeek, OpenAI, etc.) are now available."
      info "Set API keys via: ~/.config/opencode/secrets.env"

      # Regenerate opencode.json with cloud providers
      if command -v opencode &>/dev/null; then
        source "$SCRIPTS_DIR/src/lib/18-opencode-json.sh" 2>/dev/null || true
        log "opencode.json regenerated with cloud providers"
      fi
      ;;
    status | "")
      section "Isolated Circuit Status"
      local current="${ISOLATED_CIRCUIT:-false}"
      # shellcheck disable=SC1090
      [ -z "$current" ] && [ -f "$CONFIG" ] && . "$CONFIG" 2>/dev/null && current="${ISOLATED_CIRCUIT:-false}"
      case "$(printf '%s' "$current" | tr '[:upper:]' '[:lower:]')" in true | 1 | yes | on | enabled) current="true" ;; *) current="false" ;; esac

      if [ "$current" = "true" ]; then
        echo "  Isolated Circuit: ${GREEN}ENABLED${NC}"
        echo "  All LLM providers use local OpenAI-compatible servers."
        echo "  Local endpoint: ${OPENCODE_LOCAL_ENDPOINT:-${OPencode_LOCAL_ENDPOINT:-http://localhost:4000/v1}}"
        echo ""
        echo "  Running backends:"
        for backend in ollama:11434 vllm:8000 sglang:30000; do
          name="${backend%%:*}"
          port="${backend##*:}"
          if [ "$(uname -s)" = "Darwin" ]; then
            lsof -nP -iTCP:"$port" -sTCP:LISTEN &>/dev/null && port_open=true || port_open=false
          else
            ss -tlnp 2>/dev/null | grep -q ":$port " && port_open=true || port_open=false
          fi
          if [ "$port_open" = "true" ]; then
            echo "    ${GREEN}●${NC} $name (port $port) — running"
          else
            echo "    ○ $name (port $port) — not running"
          fi
        done
      else
        echo "  Isolated Circuit: DISABLED"
        echo "  Cloud providers available."
      fi
      ;;
    *) err "Unknown: dev isolated $action. Use: on|off|status" ;;
  esac
}

cmd_models() {
  local task="${2:-}"
  local ROUTER="$HOME/.config/opencode/model-router/recommend.sh"

  if [ -z "$task" ]; then
    section "Available Task Profiles"
    echo "  coding     — Primary coding, implementation, refactoring"
    echo "  reasoning  — Complex reasoning, architecture, planning"
    echo "  fast       — Quick answers, exploration, compaction"
    echo "  agentic    — Tool use, multi-step workflows, autonomous agents"
    echo "  budget     — Cost-sensitive tasks, bulk operations"
    echo "  vision     — Image analysis, multimodal tasks"
    echo "  isolated   — Air-gapped operation (local models)"
    echo "  ru_cn      — Optimized for Russian/Chinese language tasks"
    echo ""
    echo "Usage: dev models <task-type>           — Show recommended model"
    echo "       dev models install <model-name>   — Download local model via Ollama"
    echo "       dev models list-local             — List installed local models"
    echo "       dev models fit                    — Which local model this machine can run"
    echo "       dev models capable <task>        — Which model can actually do the task"
    echo ""
    echo "Example: dev models coding"
    echo "         dev models install qwen3:32b"
    return 0
  fi

  if [ "$task" = "install" ]; then
    local model="${3:-}"
    if [ -z "$model" ]; then
      echo "Recommended local models for Ollama:"
      echo "  qwen3:32b       — 20GB, best coding, fits 24GB VRAM"
      echo "  qwen3:14b       — 9GB, light coding, fits 12GB VRAM"
      echo "  deepseek-v4:16b — 10GB, coding specialist"
      echo "  llama3.3:70b    — 40GB, general purpose, needs 48GB+"
      echo "  gemma3:27b      — 17GB, Google ecosystem"
      echo ""
      echo "Usage: dev models install <model-name>"
      return 0
    fi
    section "Installing local model: $model"
    if command -v ollama &>/dev/null; then
      ollama pull "$model" && log "Model $model installed" || warn "Failed to install $model"
    else
      err "Ollama not installed. Run: dev install llm"
      return 1
    fi
    return 0
  fi

  if [ "$task" = "list-local" ]; then
    section "Installed Local Models"
    if command -v ollama &>/dev/null; then
      ollama list 2>/dev/null || echo "  No models installed"
    else
      echo "  Ollama not installed"
    fi
    return 0
  fi

  # "dev models capable <task>" - which model can actually do the task.
  #
  # The complaint this answers: "the local model is unreliable at tool
  # calling", and the more general one behind it - a route is chosen by
  # the name of the task, and the name of the task says nothing about
  # whether the model behind it can do the thing.
  if [ "$task" = "capable" ]; then
    local router="$SCRIPT_DIR/scripts/capability-router.py"
    [ -f "$router" ] || { err "The capability router is missing: $router"; return 1; }
    shift 2
    python3 "$router" "$@"
    return $?
  fi

  # "dev models fit" - which local model this machine can actually run.
  #
  # The complaint this answers: "the model I was told to use does not fit
  # in the card, and the one that does fit is the one that cannot call a
  # tool." Both halves of that were decided without looking at the
  # machine.
  if [ "$task" = "fit" ]; then
    local picker="$SCRIPT_DIR/scripts/local-model-picker.py"
    [ -f "$picker" ] || { err "The model picker is missing: $picker"; return 1; }
    # The command is "dev models fit [flags]"; the flags are what comes
    # after "fit", and the whole command line is not what the tool wants.
    shift 2
    python3 "$picker" "$@"
    return $?
  fi

  if [ -f "$ROUTER" ]; then
    bash "$ROUTER" "$task"
    return $?
  fi

  # Fallback: the routing.json SSOT works without the optional router install.
  local routing="$SCRIPT_DIR/src/data/routing.json"
  if ! command -v jq >/dev/null 2>&1 || [ ! -f "$routing" ]; then
    err "Model router not installed and jq/routing.json unavailable. Run: bash setup.sh --full"
    return 1
  fi
  local model small fallback rationale
  model="$(jq -r --arg t "$task" '.task_profiles[$t].model // empty' "$routing")"
  if [ -z "$model" ]; then
    err "Unknown task profile: $task"
    echo "  Available: $(jq -r '.task_profiles | keys | join(", ")' "$routing")"
    return 1
  fi
  section "Recommended model for: $task"
  echo "  Model:        $model"
  small="$(jq -r --arg t "$task" '.task_profiles[$t].small_model // empty' "$routing")"
  [ -n "$small" ] && echo "  Small model:  $small"
  fallback="$(jq -r --arg t "$task" '(.task_profiles[$t].fallback // []) | join(" -> ")' "$routing")"
  [ -n "$fallback" ] && echo "  Fallback:     $fallback"
  rationale="$(jq -r --arg t "$task" '.task_profiles[$t].rationale // empty' "$routing")"
  [ -n "$rationale" ] && echo "  Why:          $rationale"
  return 0
}

cmd_doctor() {
  section "Pre-Session Check"
  source "$SCRIPTS_DIR/src/lib/pre-session-check.sh"
  _pre_session

  # "doctor --fix" repairs what can be repaired safely. A diagnostic that
  # only reports leaves the reader with the problem and none of the
  # solution.
  if [ "${2:-}" = "--fix" ]; then
    source "$SCRIPTS_DIR/src/lib/63-doctor-fix.sh"
    _doctor_fix_all
    _doctor_fix_summary || true
  fi

  # The secret check belongs here: "doctor" is the command a person runs
  # when they want to know whether the machine is in a good state, and a
  # secret that reaches an MCP server on the command line is not a good
  # state - it is readable by every process on the machine.
  local _oc_config="$HOME/.config/opencode/opencode.json"
  [ -f "$_oc_config" ] || _oc_config="$SCRIPTS_DIR/opencode.json"
  if [ -f "$_oc_config" ] && [ -f "$SCRIPTS_DIR/scripts/mcp-secret-scan.py" ]; then
    echo
    echo "── Secrets ─────────────────────────────────"
    python3 "$SCRIPTS_DIR/scripts/mcp-secret-scan.py" --config "$_oc_config" 2>&1 || {
      warn "A secret is exposed where the process list can read it."
      warn "Move the secret into the environment and pass a reference."
    }
  fi
}

# dev state — print current machine state and exit non-zero on drift.
# Usage: dev state [--strict]
# Sections: tools, paths, services, ports. Exits 1 if any collision/drift detected
# (only with --strict; otherwise always exits 0 to keep `dev state` scriptable).
cmd_state() {
  section "Machine State"
  # Informational command: a missing probe binary (ss, lsof, docker) must not
  # abort the whole report through `set -e`.
  local _had_errexit=0
  case $- in *e*) _had_errexit=1;; esac
  set +e
  local strict=0
  # Strip the leading "state" subcommand name if dispatch passed it.
  [ "${1:-}" = "state" ] && shift
  [ "${1:-}" = "--strict" ] && strict=1

  local fails=0 total=0
  local label status

  # ── Tools (binaries on PATH) ─────────────────────────────────────────────
  echo "── Tools ────────────────────────────────────"
  for t in docker bash git python3 node go cargo rustc java dotnet bun nvidia-smi; do
    total=$((total+1))
    if command -v "$t" >/dev/null 2>&1; then
      printf "  PRESENT  %-12s %s\n" "$t" "$(command -v "$t")"
    else
      printf "  MISSING  %-12s (not on PATH)\n" "$t"
      fails=$((fails+1))
    fi
  done

  # ── Config paths ────────────────────────────────────────────────────────
  echo
  echo "── Config files ─────────────────────────────"
  for f in \
    "$HOME/.config/opencode/opencode.json" \
    "$HOME/.config/opencode/infra.yml" \
    "$HOME/.config/opencode/secrets.env" \
    "$HOME/.config/opencode-setup/setup.conf" \
    "$HOME/.config/opencode/.goal-mode-manifest.json"; do
    total=$((total+1))
    label="$(basename "$(dirname "$f")")/$(basename "$f")"
    if [ -f "$f" ]; then
      printf "  PRESENT  %s\n" "$f"
    else
      printf "  MISSING  %s\n" "$f"
      fails=$((fails+1))
    fi
  done

  # ── Docker services (opencode-* containers) ────────────────────────────
  echo
  echo "── OpenCode docker services ────────────────"
  if command -v docker >/dev/null 2>&1; then
    for svc in postgres qdrant redis prometheus grafana node_exporter memorylayer; do
      total=$((total+1))
      cname="opencode-$svc"
      if docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "$cname"; then
        printf "  RUNNING  %s\n" "$cname"
      else
        state="$(docker ps -a --format '{{.Names}}\t{{.State}}' 2>/dev/null | awk -v c="$cname" '$1==c{print $2; exit}')"
        if [ -n "$state" ]; then
          printf "  STOPPED  %s (%s)\n" "$cname" "$state"
          fails=$((fails+1))
        else
          printf "  ABSENT   %s (no container)\n" "$cname"
          fails=$((fails+1))
        fi
      fi
    done
  else
    echo "  (docker not installed — skipped)"
  fi

  # ── Listening ports (canonical defaults) ───────────────────────────────
  echo
  echo "── Listening ports (canonical defaults) ─────"
  for spec in \
    "5432 postgres" "6333 qdrant" "6334 qdrant-grpc" "6379 redis" \
    "9092 kafka" "9090 prometheus" "3001 grafana" "9100 node-exporter" \
    "61001 memorylayer" "4200 gui" "9464 metrics-exporter"; do
    port="${spec% *}"
    label="${spec#* }"
    total=$((total+1))
    if _port_is_free "$port"; then
      printf "  FREE     %-15s :%s\n" "$label" "$port"
    else
      owner="$(_port_listening_owner "$port")"
      printf "  BOUND    %-15s :%s  by %s\n" "$label" "$port" "$owner"
      # Collisions on canonical ports are drift only when an opencode container
      # *should* be holding them — i.e. when the container is missing above.
      # Heuristic: if owner is NOT an opencode-* container and we are configured
      # to run it, count as drift.
      if [[ "$owner" != opencode-* ]] && [[ "$owner" != pid/* ]] && [ "$owner" != "<unknown>" ]; then
        # An external service holds a canonical opencode port — collision, not drift.
        # We don't count this as a fail unless --strict.
        if [ "$strict" -eq 1 ]; then
          printf "            [strict] external owner on canonical port\n"
        fi
      fi
    fi
  done

  echo
  echo "──────────────────────────────────────────────"
  printf "  total=%d  fails=%d  strict=%d\n" "$total" "$fails" "$strict"
  if [ "$strict" -eq 1 ]; then
    if [ "$fails" -eq 0 ]; then
      log "  strict mode: clean (exit 0)"
      exit 0
    else
      warn "  strict mode: $fails drift item(s) (exit 1)"
      exit 1
    fi
  fi
  [ "$_had_errexit" -eq 1 ] && set -e
  return 0
}

cmd_skills() {
  # dispatch passes the subcommand name as $1 - strip it before delegating
  [ "$#" -gt 0 ] && shift
  # Audit installed skills against the auto-skills registration (advisory tool).
  # Repo-relative delegation — no install dependency.
  bash "$SCRIPTS_DIR/scripts/skill-audit.sh" "${@}"
}

cmd_credentials() {
  # Dispatch passes the subcommand name as $1 - strip it before delegating.
  [ "$#" -gt 0 ] && shift
  # Compare the OpenCode / DSH credential stores and probe every provider
  # endpoint. Repo-relative delegation - no install dependency.
  bash "$SCRIPTS_DIR/scripts/credential-check.sh" "${@}"
}

cmd_stability() {
  # Dispatch passes the subcommand name as $1 - strip it before delegating.
  [ "$#" -gt 0 ] && shift
  # Freeze diagnosis and repair for display hangs, container egress and
  # storage bloat. Repo-relative delegation - no install dependency.
  bash "$SCRIPTS_DIR/scripts/machine-stability.sh" "${@:---check}"
}

cmd_context() {
  # dispatch passes the subcommand name as $1 - strip it before delegating
  [ "$#" -gt 0 ] && shift
  # Model-aware context-overflow report (usage vs the model's own window).
  # Repo-relative delegation — no install dependency.
  python3 "$SCRIPTS_DIR/scripts/context-budget.py" "${@}"
}

cmd_stack() {
  # dispatch passes "stack" as $1 - strip it before delegating
  [ "$#" -gt 0 ] && shift
  local action="${1:-check}"
  case "$action" in
    check)    bash "$SCRIPTS_DIR/scripts/install-agentic-stack.sh" --check ;;
    install)  bash "$SCRIPTS_DIR/scripts/install-agentic-stack.sh" ;;
    plan|dry-run) bash "$SCRIPTS_DIR/scripts/install-agentic-stack.sh" --dry-run ;;
    template) cat "$SCRIPTS_DIR/src/data/opencode.global.template.json" ;;
    *) err "Unknown: dev stack $action (use: check|install|plan|template)" ;;
  esac
}

cmd_aipdlc() {
  # dispatch passes "aipdlc" as $1 - strip it before delegating
  [ "$#" -gt 0 ] && shift
  # The sync of the memory of the machine between the machine and the
  # cluster.
  #
  # The memory is one memory: the lessons that a person confirmed on
  # the machine are the lessons of the cluster as well. The direction is
  # chosen by the person who runs the command.
  #
  # The commands of the core of the system.
  #
  # The core is the one program that knows the state of the machine, and
  # the commands that ask it about the state go to it. The tool of the
  # registry is the one that writes the registry, and the commands that
  # write it go to the tool.
  case "${1:-}" in
    value) shift; python3 -I "$SCRIPTS_DIR/scripts/aipdlc-value.py" "$@"; return $? ;;
    interop|outcomes|extension|site|team|sync|status|plan|tasks|verify|run|source|history|checklist|rules|version|cycle|requirement|approve|deliver|pr|cancel|running|rights|readiness|measure|experiment|release|watch|mcp-server|choose|context)
      command="$1"
      shift
      # The core is built when it is not there, and when the tree of
      # it is newer than the program.
      #
      # The program that was built before the last change of the tree
      # is a program that does not know about the change — and the
      # person is told that the machine does something that it stopped
      # doing a week ago.
      _core_stale=false
      if [ ! -x "$SCRIPTS_DIR/core/bin/aipdlc" ]; then
        _core_stale=true
      elif [ -n "$(find "$SCRIPTS_DIR/core" -name '*.go' -newer "$SCRIPTS_DIR/core/bin/aipdlc" 2>/dev/null | head -1)" ]; then
        _core_stale=true
      fi
      if [ "$_core_stale" = true ]; then
        (cd "$SCRIPTS_DIR/core" && go build -o bin/aipdlc ./cmd/aipdlc) 2>/dev/null || {
          err "the core of the system did not build — go is needed"
          return 1
        }
      fi
      "$SCRIPTS_DIR/core/bin/aipdlc" "$command" "$@"
      return $?
      ;;
  esac
  # The registry of the work and the registry of the lessons.
  #
  # The tool is a Python program of the project, and it is a program of
  # the project rather than of the machine: the lessons of the machine
  # belong to the project, and they travel with it.
  python3 "$SCRIPTS_DIR/scripts/aipdlc.py" "${@}"
}

cmd_marketplace() {
  # dispatch passes "marketplace" as $1 - strip it before delegating
  [ "$#" -gt 0 ] && shift
  bash "$SCRIPTS_DIR/scripts/marketplace.sh" "${@:-list}"
}

cmd_bundle() {
  # shellcheck disable=SC1090
  source "$SCRIPTS_DIR/src/lib/46-offline-bundle.sh" 2>/dev/null || {
    err "46-offline-bundle.sh not found — bundle commands unavailable"
    return 1
  }
  local action="${2:-list}"
  case "$action" in
    create)
      _offline_bundle_create "${3:-}"
      ;;
    list | ls)
      _offline_bundle_list "${3:-}"
      ;;
    verify)
      _offline_bundle_verify "${3:-}"
      ;;
    *)
      err "Unknown: dev bundle $action. Use: create|list|verify"
      ;;
  esac
}

cmd_backup() {
  local action="${2:-create}"
  local BACKUP_DIR="$HOME/.config/opencode-setup/backups"
  local TIMESTAMP; TIMESTAMP=$(date +%Y%m%d-%H%M%S)

  case "$action" in
    create)
      section "Creating Config Backup"
      mkdir -p "$BACKUP_DIR"
      local BACKUP_FILE="$BACKUP_DIR/opencode-backup-$TIMESTAMP.tar.gz"
      local FILES=""
      [ -f "$HOME/.config/opencode/opencode.json" ] && FILES="$FILES $HOME/.config/opencode/opencode.json"
      [ -f "$HOME/.config/opencode/secrets.env" ] && FILES="$FILES $HOME/.config/opencode/secrets.env"
      [ -f "$HOME/.config/opencode-setup/setup.conf" ] && FILES="$FILES $HOME/.config/opencode-setup/setup.conf"
      [ -f "$HOME/.config/opencode/infra.yml" ] && FILES="$FILES $HOME/.config/opencode/infra.yml"
      [ -f "$HOME/.zshrc" ] && FILES="$FILES $HOME/.zshrc"
      [ -d "$HOME/.config/opencode/model-router" ] && FILES="$FILES $HOME/.config/opencode/model-router"
      [ -d "$HOME/.config/opencode/skills" ] && FILES="$FILES $HOME/.config/opencode/skills"

      if [ -z "$FILES" ]; then
        warn "No config files found to backup"
        return 0
      fi

      tar czf "$BACKUP_FILE" $FILES 2>/dev/null &&
        log "Backup created: $BACKUP_FILE ($(du -h "$BACKUP_FILE" | cut -f1))" ||
        warn "Backup failed"
      ;;
    list)
      section "Available Backups"
      ls -lh "$BACKUP_DIR"/opencode-backup-*.tar.gz 2>/dev/null || echo "  No backups found"
      ;;
    restore)
      local FILE="${3:-}"
      if [ -z "$FILE" ]; then
        echo "Available backups:"
        ls -lh "$BACKUP_DIR"/opencode-backup-*.tar.gz 2>/dev/null || echo "  No backups found"
        echo "Usage: dev backup restore <file>"
        return 0
      fi
      section "Restoring from $FILE"
      tar xzf "$FILE" -C / 2>/dev/null && log "Restored from $FILE" || warn "Restore failed"
      ;;
    *)
      err "Unknown: dev backup $action. Use: create|list|restore"
      ;;
  esac
}

# ── Uninstall — undo what the installer recorded ──────────────────────────
#
# The question "how do I undo this?" is the one every bootstrapper gets, and
# the answer without a record is to read the install script and delete things
# by hand. The install manifest is that record: the installer writes down
# every file it created, every package it installed and every file it
# modified, and this command works from that list rather than from guesses.
#
# What it does NOT remove is anything the user created. The manifest only
# holds what the installer itself put there.

# dev cost — the budget, and whether the next call may happen.
#
# The spend report says what has been spent. This says whether the next
# call is allowed, which is the question that matters before the call and
# not after it.
cmd_cost() {
  local action="${2:-status}"
  _sf_bootstrap_logging

  case "$action" in
    status)
      section "Budget"
      local guard="$SCRIPTS_DIR/scripts/cost-guard.py"
      [ -f "$guard" ] || { err "The cost guard is missing: $guard"; return 1; }
      python3 "$guard" --provider deepseek --json | python3 -c "
import json, sys
v = json.load(sys.stdin)
print()
if v.get('budget') is None:
    print('  No budget is set for this provider.')
elif v.get('reason') == 'prepaid':
    print('  This route is prepaid: the money is already spent,')
    print('  and stopping the work would cost more than it saves.')
else:
    spent = v.get('spent') or 0.0
    budget = v.get('budget') or 0.0
    pct = (spent / budget * 100) if budget else 0.0
    print(f'  Spent this month: \${spent:.4f} of \${budget:.2f}  ({pct:.1f}%)')
    if v.get('allowed'):
        print('  The next call is allowed.')
    else:
        print('  The budget is reached: the next call would not be made.')
"
      echo
      echo "  The full report: python3 scripts/ai-usage.py"
      ;;
    check)
      # The exit code is the answer: the caller may proceed or may not.
      local guard="$SCRIPTS_DIR/scripts/cost-guard.py"
      [ -f "$guard" ] || { err "The cost guard is missing: $guard"; return 1; }
      python3 "$guard" --provider "${3:-deepseek}"
      ;;
    apply)
      # The limit is written into the configuration of the agent.
      #
      # A budget that is only reported is not a limit: it is a
      # measurement of a thing that already happened. The policy of the
      # provider is what the agent reads, and the policy of the global
      # configuration outranks the policy of a project - so a
      # repository cannot lift the limit.
      local guard="$SCRIPTS_DIR/scripts/cost-guard.py"
      [ -f "$guard" ] || { err "The cost guard is missing: $guard"; return 1; }
      python3 "$guard" --all --apply
      ;;
    *)
      err "Unknown: dev cost $action. Use: status|check|apply"
      ;;
  esac
}

# dev trace — what the agent decided and what it did.
#
# The complaint this answers is "the agent is a black box": it ran, it
# changed things, and there is no way to tell what it decided or why.
# The machine records the two halves - the calls and the tools - in two
# places; this joins them and prints the session as a story.
cmd_trace() {
  local action="${2:-list}"
  local script="$SCRIPTS_DIR/scripts/decision-trace.py"
  [ -f "$script" ] || { err "The trace tool is missing: $script"; return 1; }

  case "$action" in
    list)
      python3 "$script" --last "${3:-10}"
      ;;
    session)
      [ -n "${3:-}" ] || { err "Which session? dev trace session <id>"; return 1; }
      python3 "$script" --session "$3"
      ;;
    cost)
      python3 "$script" --cost
      ;;
    *)
      err "Unknown: dev trace $action. Use: list|session|cost"
      ;;
  esac
}

# dev budget — the limit of the spend.
#
# The guard answers the question "may this call happen?", and it is
# asked here. The answer is the limit of the month, read from the same
# record of the spend that the report reads, so the two can never
# disagree.
#
# With "--apply" the limit is written into the configuration of the
# agent as a policy of the provider: OpenCode stops the calls of a
# provider that is denied, and the policy of the global configuration
# outranks the policy of a project.
cmd_budget() {
  local action="${2:-check}"
  local guard="$SCRIPTS_DIR/scripts/cost-guard.py"
  [ -f "$guard" ] || { err "The budget guard is missing: $guard"; return 1; }

  case "$action" in
    check)
      python3 "$guard" --all
      ;;
    apply)
      python3 "$guard" --all --apply
      ;;
    *)
      err "Unknown: dev budget $action. Use: check|apply"
      ;;
  esac
}

# dev cockpit — the terminal dashboard.
#
# The installer builds it; this runs it. A dashboard that has to be
# started by remembering where the binary was put is a dashboard nobody
# opens.
cmd_cockpit() {
  local binary="$HOME/.local/bin/cockpit"
  if [ ! -x "$binary" ]; then
    # The binary may be somewhere else - the machine decides where its
    # own binaries go.
    binary="$(command -v cockpit 2>/dev/null || true)"
  fi
  if [ -z "$binary" ] || [ ! -x "$binary" ]; then
    err "The cockpit is not installed on this machine."
    echo "  Install it: bash setup.sh --full"
    return 1
  fi
  exec "$binary" "$@"
}

cmd_uninstall() {
  local action="${2:-preview}"
  _sf_bootstrap_logging
  source "$SCRIPTS_DIR/src/lib/62-install-manifest.sh"

  case "$action" in
    preview|list|show)
      section "What the installer changed"
      if [ ! -f "$_INSTALL_MANIFEST" ]; then
        warn "No install manifest at $_INSTALL_MANIFEST"
        echo "Nothing was installed by this project on this machine, or the"
        echo "manifest was removed. There is nothing to undo."
        return 0
      fi
      echo
      printf '  %-10s %s\n' "Files:" "$(_manifest_count file)"
      printf '  %-10s %s\n' "Modified:" "$(_manifest_count backup)"
      printf '  %-10s %s\n' "Packages:" "$(_manifest_count package)"
      printf '  %-10s %s\n' "Services:" "$(_manifest_count service)"
      echo
      echo "Run 'dev uninstall run --dry-run' to see every change first."
      ;;
    run|apply)
      local extra="${3:-}"
      section "Undoing the installation"
      _manifest_remove $extra
      ;;
    *)
      err "Unknown: dev uninstall $action. Use: preview|run"
      ;;
  esac
}

# ── Sandcastle — sandboxed implement→review flow (wires 50-sandcastle.sh) ────
# R3 (report §5): wire the installed-but-inert Sandcastle harness into the
# lifecycle. Runs a createSandbox() implement→review pipeline on the current
# git branch with lifecycle hooks + timeouts (documented API — see
# .opencode/docs/github_com_mattpocock_sandcastle.md).

_sandcastle_provider_detect() {
  # Returns docker | podman | no-sandbox (mirrors 50-sandcastle.sh).
  if command -v docker &>/dev/null && docker info &>/dev/null 2>&1; then
    echo "docker"
  elif command -v podman &>/dev/null; then
    echo "podman"
  else
    echo "no-sandbox"
  fi
}

_sandcastle_status() {
  section "Sandcastle Status"
  local installed="not installed" provider
  if [ -d ".sandcastle" ] || grep -q '"@ai-hero/sandcastle"' package.json 2>/dev/null; then
    installed="installed"
  fi
  provider="$(_sandcastle_provider_detect)"
  echo "  package:  $installed"
  echo "  provider: $provider"
  echo "  run:      dev sandcastle review"
}

_sandcastle_review() {
  section "Sandcastle Review (implement → review)"

  local failure_status=0
  if [[ "${SANDCASTLE_REQUIRE_REVIEW:-false}" == "true" ]]; then
    failure_status=1
  fi

  # Local review may skip missing prerequisites. Explicit CI runs fail.
  if ! command -v node &>/dev/null; then
    warn "Node.js not found — Sandcastle review requires Node.js. Skipping."
    return "$failure_status"
  fi
  if ! command -v git &>/dev/null; then
    warn "git not found — Sandcastle review requires git. Skipping."
    return "$failure_status"
  fi
  if ! grep -q '"@ai-hero/sandcastle"' package.json 2>/dev/null && [ ! -d "node_modules/@ai-hero/sandcastle" ]; then
    warn "@ai-hero/sandcastle not installed — run 'npm install --save-dev @ai-hero/sandcastle' first. Skipping."
    return "$failure_status"
  fi

  local provider
  provider="$(_sandcastle_provider_detect)"
  if [ "$provider" = "no-sandbox" ]; then
    warn "Neither Docker nor Podman available — Sandcastle review skipped (container isolation required)."
    return "$failure_status"
  fi

  local branch
  branch="$(git branch --show-current 2>/dev/null || true)"
  [ -n "$branch" ] || branch="agent/review"

  info "Provider: $provider | Branch: $branch | implement → review on a sandboxed worktree"

  mkdir -p ".sandcastle"

  # Implement prompt (static; branch is passed to createSandbox, not templated).
  cat > ".sandcastle/review.prompt.md" << 'PROMPT'
# Task

Implement the changes described in the pull request / issue, then verify your
work. Follow the repository's contribution guide and existing code style.
PROMPT

  # Implement→review runner (documented Sandcastle API — no invented keys).
  cat > ".sandcastle/review-main.ts" << 'TS'
import { createSandbox, claudeCode } from "@ai-hero/sandcastle";
import { docker } from "@ai-hero/sandcastle/sandboxes/docker";
import { podman } from "@ai-hero/sandcastle/sandboxes/podman";
import { noSandbox } from "@ai-hero/sandcastle/sandboxes/no-sandbox";

const provider = process.env.SANDCASTLE_PROVIDER ?? "docker";
const branch = process.env.SANDCASTLE_BRANCH ?? "agent/review";
const sandbox =
  provider === "podman" ? podman() :
  provider === "docker" ? docker() : noSandbox();

await using sb = await createSandbox({
  branch,
  sandbox,
  hooks: {
    host: { onWorktreeReady: [{ command: "cp .sandcastle/.env.example .sandcastle/.env 2>/dev/null || true" }] },
    sandbox: { onSandboxReady: [{ command: "npm install 2>/dev/null || true" }] },
  },
  timeouts: {
    gitSetupMs: 30_000,
    commitCollectionMs: 60_000,
    mergeToHostMs: 60_000,
  },
});

// Step 1: implement
await sb.run({
  agent: claudeCode("claude-opus-4-8"),
  promptFile: ".sandcastle/review.prompt.md",
  maxIterations: 5,
});

// Step 2: review on the same branch, same container
await sb.run({
  agent: claudeCode("claude-sonnet-4-6"),
  prompt: "Review the changes on this branch and fix any issues found.",
});
TS

  if ! SANDCASTLE_PROVIDER="$provider" SANDCASTLE_BRANCH="$branch" npx --yes tsx ".sandcastle/review-main.ts"; then
    warn "Sandcastle review failed — check .sandcastle/logs/ and credentials in .sandcastle/.env."
    return "$failure_status"
  fi
  log "Sandcastle review complete — review the worktree and merge when satisfied."
}

cmd_sandcastle() {
  local action="${2:-status}"
  case "$action" in
    review)
      _sandcastle_review
      ;;
    status | "")
      _sandcastle_status
      ;;
    *)
      err "Unknown: dev sandcastle $action. Use: review|status"
      ;;
  esac
}

cmd_daytona() {
  # dispatch passes the subcommand name as $1 - strip it before delegating
  [ "$#" -gt 0 ] && shift
  # Delegate to the daytona-env wrapper (installed by module 61-daytona.sh).
  # Prefers ~/.local/bin/daytona-env, falls back to the repo copy in scripts/.
  local wrapper=""
  if [ -x "$HOME/.local/bin/daytona-env" ]; then
    wrapper="$HOME/.local/bin/daytona-env"
  elif [ -x "$SCRIPT_DIR/scripts/daytona-env.sh" ]; then
    wrapper="$SCRIPT_DIR/scripts/daytona-env.sh"
  else
    err "daytona-env wrapper not found — rerun setup (module 61) to install it"
  fi
  "$wrapper" "${@}"
}

cmd_docs() {
  # Generate a Markdown table of modules, parsing each module's header comment.
  # Usage: dev docs [out.md]   (defaults to MODULES.md when no output file given)
  local out="${2:-MODULES.md}"
  local emit
  if [ -n "$out" ]; then
    : > "$out"
    emit() { echo "$1" >> "$out"; }
  else
    emit() { echo "$1"; }
  fi

  emit "# Module Documentation (generated by \`dev docs\`)"
  emit "The RU column is maintained manually; EN is parsed from module headers."
  emit ""
  emit "| Module | Description (EN) | Описание (RU) |"
  emit "|---|---|---|"

  local f name desc
  for f in "$SCRIPTS_DIR/src/lib/"*.sh "$SCRIPTS_DIR/src/modes/"*.sh; do
    [ -f "$f" ] || continue
    name="$(basename "$f")"
    desc="$(grep -E '^# .*\.sh[[:space:]]+[—–-]' "$f" 2>/dev/null | head -n 1 | sed -E 's/^#[[:space:]]*//; s/^.*\.sh[[:space:]]*[—–-][[:space:]]*//')"
    emit "| \`$name\` | $desc |  |"
  done
}

# ── Software Factory: spec registry / debt+intent ledger / maintainability ──
# Mirrors the bootstrap in setup.sh: these modules call log_info/log_warn/
# log_error/log_debug (00y-logging.sh) and log_success (54-agent-handoff.sh),
# none of which dev.sh had sourced — without this shim `spec list` died with
# "log_warn: command not found".
_sf_bootstrap_logging() {
  if ! declare -f log_info >/dev/null 2>&1 || ! declare -f log_warn >/dev/null 2>&1; then
    if [ -f "$SCRIPTS_DIR/src/lib/00y-logging.sh" ]; then
      # shellcheck disable=SC1090
      source "$SCRIPTS_DIR/src/lib/00y-logging.sh" || return 1
    fi
  fi
  declare -f log_success >/dev/null 2>&1 || log_success() { log_info "$*"; }
  return 0
}

# Report whether a Software Factory module is present. The modules themselves are
# sourced by the dispatcher (top-level scope) on purpose: `source` inside a
# function body makes the module's top-level `declare -a` local to that
# function, which silently emptied VALID_PACKAGE_KINDS in 33-spec-registry.sh.
_sf_available() {
  [ -f "$SCRIPTS_DIR/src/lib/$1.sh" ]
}

# Resolve the project root that spec/debt/architecture commands operate on.
_sf_root() {
  if [ -n "${1:-}" ]; then printf '%s' "$1"; else printf '%s' "${OPENCODE_ROOT:-$SCRIPTS_DIR}"; fi
}

# dev maintainability [report|json|dashboard|ci|history] [root] [threshold]
cmd_maintainability() {
  local action="${2:-report}"
  local root
  root="$(_sf_root "${3:-}")"
  _sf_available 45-maintainability-score || { err "45-maintainability-score.sh not found"; return 1; }
  case "$action" in
    report | "")
      calculate_maintainability_score "$root" text 0
      ;;
    json)
      # dev.sh sources 00-core.sh at load time, whose `info` banner lands on
      # stdout; strip everything before the JSON document so `| jq` works.
      calculate_maintainability_score "$root" json 0 | sed -n '/^{/,$p'
      ;;
    dashboard)
      render_maintainability_dashboard "$root" "${4:-30}"
      ;;
    ci | ci-gate)
      maintainability_ci_gate "$root" "${4:-$MAINTAINABILITY_THRESHOLD_GOOD}"
      ;;
    history)
      if [ -d "$MAINTAINABILITY_CACHE" ]; then
        local f
        for f in "$MAINTAINABILITY_CACHE"/score_*.json; do
          [ -f "$f" ] || continue
          printf '%-10s %4s  %s
' \
            "$(basename "$f" .json | sed 's/^score_//')" \
            "$(grep '"overall_score"' "$f" | head -1 | sed 's/.*: //' | tr -d ',')" \
            "$(grep '"status"' "$f" | head -1 | sed 's/.*: "//; s/".*//')"
        done
      else
        echo "No cached scores yet — run: dev maintainability"
      fi
      ;;
    *)
      err "Unknown: dev maintainability $action. Use: report|json|dashboard|ci|history"
      ;;
  esac
}

# dev spec [init|list|register|get|resolve|parse|check|catalog] [args...]
cmd_spec() {
  local action="${2:-list}"
  _sf_available 33-spec-registry || { err "33-spec-registry.sh not found"; return 1; }
  if [ $# -gt 2 ]; then shift 2; else shift $#; fi
  # Bootstrap an empty catalog on first use so `dev spec list` is useful on a
  # checkout that has the specs/ tree but no catalog.json yet.
  case "$action" in
    list | ls | get | resolve | check | catalog)
      [ -f "${SPEC_CATALOG_FILE:-}" ] || init_spec_registry >/dev/null 2>&1 || true
      ;;
  esac
  case "$action" in
    catalog) update_spec_catalog ;;
    *) spec_cli "$action" "$@" ;;
  esac
}

# dev debt [list|add|resolve] [args...]
cmd_debt() {
  local action="${2:-list}"
  _sf_available 35-debt-intent-registry || { err "35-debt-intent-registry.sh not found"; return 1; }
  if [ $# -gt 2 ]; then shift 2; else shift $#; fi
  [ -f "${DISCIPLINE_DIR}/debt.jsonl" ] || init_registry >/dev/null 2>&1 || true
  case "$action" in
    list | ls | "") debt_list "${1:-all}" "${2:-all}" ;;
    add)
      [ $# -lt 5 ] && { err "Usage: dev debt add <id> <type> <severity> <title> <description>"; return 1; }
      debt_add "$@"
      ;;
    resolve)
      [ $# -lt 2 ] && { err "Usage: dev debt resolve <id> <resolution>"; return 1; }
      debt_resolve "$@"
      ;;
    *) err "Unknown: dev debt $action. Use: list|add|resolve" ;;
  esac
}

# dev intent [list|add|show|stats] [args...]
cmd_intent() {
  local action="${2:-list}"
  _sf_available 35-debt-intent-registry || { err "35-debt-intent-registry.sh not found"; return 1; }
  if [ $# -gt 2 ]; then shift 2; else shift $#; fi
  [ -f "${DISCIPLINE_DIR}/intent.jsonl" ] || init_registry >/dev/null 2>&1 || true
  case "$action" in
    list | ls | "") intent_list ;;
    add | record)
      [ $# -lt 5 ] && { err "Usage: dev intent add <id> <decision> <rationale> <alternatives-json> <revisit-condition>"; return 1; }
      intent_record "$@"
      ;;
    show | render)
      [ $# -lt 1 ] && { err "Usage: dev intent show <id>"; return 1; }
      intent_render "$@"
      ;;
    stats) registry_stats ;;
    *) err "Unknown: dev intent $action. Use: list|add|show|stats" ;;
  esac
}

case "${1:-}" in
  install) cmd_install "${2:-}" ;;
  remove) cmd_remove "${2:-}" ;;
  update) cmd_update ;;
  health) cmd_health ;;
  list | ls) cmd_list ;;
  config) cmd_config ;;
  config-from) cmd_config_from "${2:-}" ;;
  self-update) cmd_self_update ;;
  version-check) cmd_version_check ;;
  release) cmd_release "$@" ;;
  autoupdate) cmd_autoupdate ;;
  infra) cmd_infra "${@}" ;;
  plugins) cmd_plugins "${@}" ;;
  observability) cmd_observability "${@}" ;;
  gui) cmd_gui "${@}" ;;
  metrics) cmd_metrics "${@}" ;;
  isolated) cmd_isolated "${@}" ;;
  models) cmd_models "${@}" ;;
  doctor) cmd_doctor "${@}" ;;
  state) cmd_state "${@}" ;;
  backup) cmd_backup "${@}" ;;
  uninstall) cmd_uninstall "${@}" ;;
  cost) cmd_cost "${@}" ;;
  trace) cmd_trace "${@}" ;;
  budget) cmd_budget "${@}" ;;
  cockpit) cmd_cockpit "${@}" ;;
  bundle) cmd_bundle "${@}" ;;
  sandcastle) cmd_sandcastle "${@}" ;;
  daytona) cmd_daytona "${@}" ;;
  docs) cmd_docs "${@}" ;;
  skills) cmd_skills "${@}" ;;
  stack) cmd_stack "${@}" ;;
  marketplace|market) cmd_marketplace "${@}" ;;
  context) cmd_context "${@}" ;;
  aipdlc) cmd_aipdlc "${@}" ;;
  stability) cmd_stability "${@}" ;;
  credentials) cmd_credentials "${@}" ;;
  maintainability)
    _sf_bootstrap_logging
    source "$SCRIPTS_DIR/src/lib/45-maintainability-score.sh"
    cmd_maintainability "${@}"
    ;;
  spec)
    _sf_bootstrap_logging
    source "$SCRIPTS_DIR/src/lib/33-spec-registry.sh"
    cmd_spec "${@}"
    ;;
  debt)
    _sf_bootstrap_logging
    source "$SCRIPTS_DIR/src/lib/35-debt-intent-registry.sh"
    cmd_debt "${@}"
    ;;
  intent)
    _sf_bootstrap_logging
    source "$SCRIPTS_DIR/src/lib/35-debt-intent-registry.sh"
    cmd_intent "${@}"
    ;;
  -h | --help | help | "") usage ;;
  *) err "Unknown: $1. Use: dev install|remove|update|health|list|config|self-update|version-check|autoupdate|infra|plugins|observability|models|doctor|backup|uninstall|cost|trace|cockpit|bundle|sandcastle|daytona|docs|skills|stack|marketplace|context|stability|credentials|maintainability|spec|debt|intent" ;;
esac
