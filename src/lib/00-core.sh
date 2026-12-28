#!/usr/bin/env bash
# src/lib/00-core.sh — core infrastructure shared across all lib modules
# Sources: src/lib/helpers.sh must be sourced before this file
# shellcheck disable=SC2034  # variables used by sourced modules
set -euo pipefail

# ── Version ──────────────────────────────────────────────────────────────────
SCRIPT_VERSION="${SCRIPT_VERSION:-v17.1.0}"

# ── Bash version compatibility check ──────────────────────────────────────────
_BASH_CHECK_DONE="${_BASH_CHECK_DONE:-}"
_check_bash_version() {
  [ -n "$_BASH_CHECK_DONE" ] && return 0
  _BASH_CHECK_DONE=1
  local major="${BASH_VERSINFO[0]:-0}"
  if [ "$major" -lt 4 ]; then
    warn "bash ${BASH_VERSION:-unknown}: limited support (stock macOS 3.2)"
    info "Recommended: brew install bash"
  fi
}
_check_bash_version

# ── OS validation ────────────────────────────────────────────────────────────
if [ -f /etc/os-release ]; then
  . /etc/os-release 2>/dev/null || true
  case "${ID:-}" in
    ubuntu|debian|linuxmint|pop|elementary|zorin) ;;
    *) warn "Untested OS: ${ID:-unknown} ${VERSION_ID:-} — continuing (Ubuntu/Debian expected)" ;;
  esac
  info "OS: ${PRETTY_NAME:-$ID} ($(uname -m))"
fi

# ── Architecture detection ──────────────────────────────────────────────────
ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) ARCH="amd64"; GO_ARCH="${GO_ARCH:-linux-amd64}"; ARCH_TYPE="x64";;
  aarch64|arm64) ARCH="arm64"; GO_ARCH="${GO_ARCH:-linux-arm64}"; ARCH_TYPE="aarch64";;
  *) warn "Unknown architecture: $ARCH — using amd64 as fallback"; ARCH="amd64"; GO_ARCH="${GO_ARCH:-linux-amd64}"; ARCH_TYPE="x64";;
esac
info "Architecture: $ARCH ($ARCH_TYPE)"

# ── Package manager detection ────────────────────────────────────────────────
PKG_MANAGER=""
if command -v apt-get &>/dev/null; then PKG_MANAGER="apt"
elif command -v dnf &>/dev/null; then PKG_MANAGER="dnf"
elif command -v pacman &>/dev/null; then PKG_MANAGER="pacman"
elif command -v apk &>/dev/null; then PKG_MANAGER="apk"
elif command -v zypper &>/dev/null; then PKG_MANAGER="zypper"
elif command -v brew &>/dev/null; then PKG_MANAGER="brew"
fi
info "Package manager: ${PKG_MANAGER:-unknown}"

# Whether the escalation is needed at all.
#
# A machine that is already root does not need sudo to install a
# package - and a sudo that is not installed failed the run over a
# package that was wanted, not needed.
_PKG_ELEVATE=""
if [ "$(id -u)" != "0" ]; then
  _PKG_ELEVATE="sudo"
fi

_pkg_install() {
  case "$PKG_MANAGER" in
    apt)    $_PKG_ELEVATE apt-get install -y -qq "$@" 2>/dev/null ;;
    dnf)    $_PKG_ELEVATE dnf install -y "$@" 2>/dev/null ;;
    pacman) $_PKG_ELEVATE pacman -S --noconfirm "$@" 2>/dev/null ;;
    apk)    $_PKG_ELEVATE apk add "$@" 2>/dev/null ;;
    zypper) $_PKG_ELEVATE zypper install -y "$@" 2>/dev/null ;;
    brew)   brew install "$@" 2>/dev/null ;;
    *)      warn "No package manager found — install tools manually" ;;
  esac
}

# The package manager is given a bound.
#
# The manager of the packages of the system is asked for the list of
# the packages and it waits for the answer of the network: a machine
# behind a proxy that does not answer waited for the answer until the
# wait was the length of the install.
# _tool_owner TOOL
#
# Who owns the tool on this machine.
#
# The complaint this answers: "mise, asdf, nvm, pyenv and the packages
# of the system all install the same program, and which one wins
# depends on the order of the PATH. The result changes between
# machines and between sessions, and the user cannot reproduce a
# working setup on a colleague's machine."
#
# The owner is named, and not guessed at: the path of the program says
# who put it there.
_tool_owner() {
  local tool="$1"
  local path
  path="$(command -v "$tool" 2>/dev/null || true)"
  [ -n "$path" ] || { printf 'none'; return 0; }

  case "$path" in
    "$HOME/.n/"*)                 printf 'n'; return 0 ;;
    "$HOME/.nvm/"*)               printf 'nvm'; return 0 ;;
    "$HOME/.local/share/mise/"*)  printf 'mise'; return 0 ;;
    "$HOME/.asdf/"*)              printf 'asdf'; return 0 ;;
    "$HOME/.pyenv/"*)             printf 'pyenv'; return 0 ;;
    "$HOME/.rbenv/"*)             printf 'rbenv'; return 0 ;;
    "$HOME/.local/share/mise/"*)  printf 'mise'; return 0 ;;
    /usr/local/bin/*)             printf 'system'; return 0 ;;
    /usr/bin/*|/bin/*)            printf 'system'; return 0 ;;
    "$HOME/.local/node"*)         printf 'project'; return 0 ;;
    "$HOME/.local/bin"*)          printf 'local'; return 0 ;;
    "$HOME/.local/share/"*)       printf 'local'; return 0 ;;
    /usr/local/*|/opt/*)          printf 'system'; return 0 ;;
  esac

  # A path that no manager of the tools is known to own is the path of
  # the system, and not an unknown: the tool is there, and the machine
  # uses it.
  printf 'system'
  return 0
}

# _tool_owner_conflict TOOL OWNER
#
# Is the manager of the project at odds with the manager that is already
# on the machine?
#
# The project installs the tools of its own registry into the home of
# the machine, and the machine may already have another manager for
# the same tool. The two do not fight - the one that comes first in the
# PATH wins - but the result of the install then depends on the order
# of the PATH, and the user cannot reproduce it on another machine.
_tool_owner_conflict() {
  local tool="$1" owner="$2"
  case "$owner" in
    none|unknown|project) return 1 ;;
  esac
  # The manager that the project uses is "n" for the Node and the home
  # of the machine for the rest. The manager that the project uses is
  # not a conflict: it is the manager that the project expects.
  case "$tool:$owner" in
    node:n) return 1 ;;
    node:nvm|mise|asdf) return 0 ;;
    python:pyenv|mise|asdf) return 0 ;;
    go:asdf|mise) return 0 ;;
    ruby:rbenv|asdf|mise) return 0 ;;
    rust:asdf|mise) return 0 ;;
    java:asdf|mise|sdk) return 0 ;;
    bun:asdf|mise) return 0 ;;
  esac
  return 1
}

_pkg_update() {
  local bound="${PKG_TIMEOUT:-180}"
  case "$PKG_MANAGER" in
    apt) _timeout "$bound" $_PKG_ELEVATE apt-get update -qq 2>/dev/null ;;
    dnf) _timeout "$bound" $_PKG_ELEVATE dnf check-update 2>/dev/null || true ;;
    pacman) _timeout "$bound" $_PKG_ELEVATE pacman -Sy 2>/dev/null ;;
    apk) _timeout "$bound" $_PKG_ELEVATE apk update 2>/dev/null ;;
    zypper) _timeout "$bound" $_PKG_ELEVATE zypper refresh 2>/dev/null ;;
    brew) _timeout "$bound" brew update 2>/dev/null ;;
  esac
}

_pkg_list() {
  case "$PKG_MANAGER" in
    apt)    echo "build-essential cmake curl wget git software-properties-common apt-transport-https ca-certificates gnupg lsb-release unzip zip jq htop tree zsh fzf fd-find eza lazygit zoxide bat fonts-inter fonts-paratype netcat-openbsd bind9-dnsutils libcairo2-dev libpango1.0-dev libgdk-pixbuf-xlib-2.0-dev libffi-dev shared-mime-info ripgrep chromium-chromedriver postgresql-client redis-tools" ;;
    dnf)    echo "@development-tools cmake curl wget git dnf-plugins-core ca-certificates gnupg2 unzip zip jq htop tree zsh fzf fd-find eza lazygit zoxide bat ripgrep" ;;
    pacman) echo "base-devel cmake curl wget git ca-certificates gnupg unzip zip jq htop tree zsh fzf fd eza lazygit zoxide bat ripgrep" ;;
    apk)    echo "build-base cmake curl wget git ca-certificates gnupg unzip zip jq htop tree zsh fzf fd eza lazygit zoxide bat ripgrep" ;;
    zypper) echo "-t pattern devel_basis cmake curl wget git ca-certificates gnupg unzip zip jq htop tree zsh fzf fd eza lazygit zoxide bat ripgrep" ;;
    brew)   echo "cmake curl wget git gnupg unzip jq htop tree zsh fzf fd eza lazygit zoxide bat ripgrep" ;;
  esac
}

# ── Mirror system — try primary, then RU-friendly fallbacks ─────────────────
_set_dns() {
  [ "${DRY_RUN:-false}" = "true" ] && { info "[DRY] skip DNS"; return 0; }
  # Non-interactive guard: skip sudo tee if no passwordless sudo
  if [ ! -t 1 ] && ! sudo -n true 2>/dev/null; then
    info "[NON-INTERACTIVE] skipping DNS write (no sudo password available)"
    return 0
  fi
  if [ -f /etc/resolv.conf ] && ! grep -q '77.88.8.8' /etc/resolv.conf 2>/dev/null; then
    echo "nameserver 77.88.8.8" | _sudo_run tee -a /etc/resolv.conf >/dev/null 2>&1 || true
    echo "nameserver 77.88.8.1" | _sudo_run tee -a /etc/resolv.conf >/dev/null 2>&1 || true
  fi
}

_install_ca_certs() {
  local ca_dir="/usr/local/share/ca-certificates/extra"
  _sudo mkdir -p "$ca_dir" 2>/dev/null || true
  local RUTUBE_CA="https://gu-st.ru/content/158/2020-12-30/2020-12-30-certificate.cer"
  local CF_CA="https://developers.cloudflare.com/ssl/static/origin_ca_rsa_root.pem"
  local installed=0
  if [ ! -f "$ca_dir/ru_digital.crt" ]; then
    curl -fsSL --connect-timeout 10 --max-time 30 "$RUTUBE_CA" 2>/dev/null | _sudo tee "$ca_dir/ru_digital.crt" >/dev/null 2>&1 && installed=1 || true
  fi
  if [ ! -f "$ca_dir/cloudflare_origin.crt" ]; then
    curl -fsSL --connect-timeout 10 --max-time 30 "$CF_CA" 2>/dev/null | _sudo tee "$ca_dir/cloudflare_origin.crt" >/dev/null 2>&1 && installed=1 || true
  fi
  if command -v update-ca-certificates &>/dev/null && [ "$installed" = "1" ]; then
    _sudo update-ca-certificates --fresh 2>/dev/null || true
  fi
}

_mirror_url() {
  local url
  for url in "$@"; do
    curl -fsSL --connect-timeout 5 --max-time 10 --resolve "$(echo "$url" | sed 's|https://||;s|/.*||'):443:77.88.8.8" "$url" -o /dev/null 2>/dev/null && { echo "$url"; return 0; }
    curl -fsSL --connect-timeout 5 --max-time 10 --resolve "$(echo "$url" | sed 's|https://||;s|/.*||'):443:1.1.1.1" "$url" -o /dev/null 2>/dev/null && { echo "$url"; return 0; }
    curl -fsSL --connect-timeout 5 --max-time 10 "$url" -o /dev/null 2>/dev/null && { echo "$url"; return 0; }
  done
  echo "$1"; return 1
}

# ── Skip mirror resolution in test/non-interactive contexts ──────────────────
if [ "${SKIP_MIRROR_RESOLVE:-false}" = "true" ]; then
  GITHUB_MIRROR="https://github.com"
  NPM_REGISTRY="https://registry.npmjs.org"
  PYPI_MIRROR="https://pypi.org/simple"
  DOCKER_MIRROR="https://hub.docker.com"
  GO_MIRROR="https://go.dev"
  RUSTUP_MIRROR="https://static.rust-lang.org/rustup"
  ZIG_MIRROR="https://ziglang.org/download"
  JAVA_MIRROR="https://api.adoptium.net"
  export NPM_CONFIG_REGISTRY="$NPM_REGISTRY"
  export PIP_INDEX_URL="$PYPI_MIRROR"
  export GOPROXY="${GO_PROXY:-https://goproxy.cn,direct}"
  export RUSTUP_DIST_SERVER="$RUSTUP_MIRROR"
else

# Comprehensive mirror list: primary → RU mirror → Chinese mirror → global fallback
GITHUB_MIRROR=$(_mirror_url \
  "https://github.com" \
  "https://ghproxy.com/https://github.com" \
  "https://github.com" 2>/dev/null || echo "https://github.com")

NPM_REGISTRY=$(_mirror_url \
  "https://registry.npmjs.org" \
  "https://registry.npmmirror.com" \
  "https://registry.yarnpkg.com" 2>/dev/null || echo "https://registry.npmjs.org")

PYPI_MIRROR=$(_mirror_url \
  "https://pypi.org/simple" \
  "https://mirror.yandex.ru/mirrors/pypi/simple" \
  "https://pypi.tuna.tsinghua.edu.cn/simple" 2>/dev/null || echo "https://pypi.org/simple")

DOCKER_MIRROR=$(_mirror_url \
  "https://hub.docker.com" \
  "https://mirror.yandex.ru/mirrors/docker" \
  "https://docker.mirrors.ustc.edu.cn" 2>/dev/null || echo "https://hub.docker.com")

GO_MIRROR=$(_mirror_url \
  "https://go.dev" \
  "https://goproxy.cn" \
  "https://goproxy.io" 2>/dev/null || echo "https://go.dev")

RUSTUP_MIRROR=$(_mirror_url \
  "https://static.rust-lang.org/rustup" \
  "https://mirrors.ustc.edu.cn/rust-static/rustup" \
  "https://rsproxy.cn/rustup" 2>/dev/null || echo "https://static.rust-lang.org/rustup")

ZIG_MIRROR=$(_mirror_url \
  "https://ziglang.org/download" \
  "https://mirrors.ustc.edu.cn/ziglang.org/download" 2>/dev/null || echo "https://ziglang.org/download")

JAVA_MIRROR=$(_mirror_url \
  "https://api.adoptium.net" \
  "https://mirror.yandex.ru/adoptium" 2>/dev/null || echo "https://api.adoptium.net")

export NPM_CONFIG_REGISTRY="$NPM_REGISTRY"
export PIP_INDEX_URL="$PYPI_MIRROR"
export GOPROXY="${GO_PROXY:-https://goproxy.cn,direct}"
export RUSTUP_DIST_SERVER="$RUSTUP_MIRROR"
fi  # end SKIP_MIRROR_RESOLVE

# ── Progress tracking — resume after failure ────────────────────────────────
PROGRESS="$DL_CACHE/progress"

# _step_verifier <step_key>
#
# Says whether the thing the step installed is still there.
#
# The marker in the progress file says that a step finished once. It says
# nothing about whether the result is still on the machine. A tool that was
# removed, a directory that was cleaned, a package that was uninstalled -
# the marker survives all of it, so a second run skips the step and leaves
# the machine in the state the user asked it to be in.
#
# That is the "re-running is not the same as running again" complaint: the
# second run does not behave like the first, because it trusts a marker
# instead of the machine.
#
# The verifier answers that. It returns
#
#   0  the state is there - the step can be skipped
#   1  the state is gone - the step has to run again
#   2  there is nothing to check - the step can be skipped
#
# The check is about the presence of an artifact, never about whether a
# service is currently running. A machine whose Docker daemon is stopped is
# a machine with Docker installed, and re-running the installer because the
# daemon is down would be its own kind of wrong.
# _opencode_config_is_complete
#
# The configuration of the agent carries the agents, the rules and the
# limit on the providers. A configuration without them is a
# configuration that lets the agent do everything while the file looks
# complete — and the file that looks complete is the file that nobody
# looks into.
_opencode_config_is_complete() {
  local cfg="$HOME/.config/opencode/opencode.json"
  [ -f "$cfg" ] || return 1
  command -v python3 >/dev/null 2>&1 || return 0
  python3 - "$cfg" <<'PYCOMPLETE' >/dev/null 2>&1
import json, re, sys
try:
    raw = open(sys.argv[1], encoding="utf-8").read()
except Exception:
    raise SystemExit(1)
raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
try:
    data = json.loads(raw)
except Exception:
    raise SystemExit(1)
if not isinstance(data, dict):
    raise SystemExit(1)
agents = data.get("agents")
if not isinstance(agents, dict) or not agents:
    raise SystemExit(1)
if not data.get("policies"):
    raise SystemExit(1)
# The permissions of an agent live in the agent itself: the limit of
# what it may do is the agent, and not a block beside the agents.
for agent in agents.values():
    if not isinstance(agent, dict):
        continue
    if not agent.get("permissions"):
        raise SystemExit(1)
raise SystemExit(0)
PYCOMPLETE
}

_step_verifier() {
  case "$1" in
    step_system)    command -v apt-get >/dev/null 2>&1 || command -v dnf >/dev/null 2>&1 || command -v pacman >/dev/null 2>&1 ;;
    step_docker)    command -v docker >/dev/null 2>&1 ;;
    step_chrome)    command -v google-chrome-stable >/dev/null 2>&1 || command -v google-chrome >/dev/null 2>&1 || command -v chromium >/dev/null 2>&1 ;;
    step_zsh)       command -v zsh >/dev/null 2>&1 ;;
    step_java)      command -v java >/dev/null 2>&1 ;;
    step_node)      command -v node >/dev/null 2>&1 ;;
    step_python)    command -v python3 >/dev/null 2>&1 ;;
    step_go)        command -v go >/dev/null 2>&1 ;;
    step_rust)      command -v cargo >/dev/null 2>&1 ;;
    step_dotnet)    command -v dotnet >/dev/null 2>&1 ;;
    step_opencode)  command -v opencode >/dev/null 2>&1 ;;
    step_trivy)     command -v trivy >/dev/null 2>&1 ;;
    step_chromadb)  command -v chroma >/dev/null 2>&1 || [ -d "$HOME/.cache/chroma" ] ;;
    step_llm)       command -v ollama >/dev/null 2>&1 || [ -x "$HOME/.local/bin/ollama" ] ;;
    step_mise)      command -v mise >/dev/null 2>&1 ;;
    step_just)      command -v just >/dev/null 2>&1 ;;
    step_devbox)    command -v devbox >/dev/null 2>&1 ;;
    step_cockpit)   [ -x "$HOME/.local/bin/opencode-cockpit" ] || command -v opencode-cockpit >/dev/null 2>&1 ;;
    step_gui)       [ -f "$HOME/.config/opencode/gui/config.json" ] || command -v opencode-gui >/dev/null 2>&1 ;;
    # The configuration of the agent is a file that exists, and a file
    # that carries the whole configuration.
    #
    # The check that only asked for the file was satisfied by a file
    # that carried nothing: a machine that had a configuration with ten
    # plugins and no agent, no rule and no policy passed the check, the
    # step was skipped, and the configuration of the agent stayed
    # incomplete for the whole life of the machine.
    step_json)      _opencode_config_is_complete ;;
    step_finalize)  [ -f "$HOME/.config/opencode/secrets.env" ] || [ -f "$HOME/.zshrc" ] || [ -f "$HOME/.bashrc" ] ;;
    step_project)   [ -n "${PROJECT_DIR:-}" ] && [ -d "${PROJECT_DIR:-/nonexistent}" ] ;;
    step_providers) [ -f "$HOME/.config/opencode/opencode.json" ] || [ -f "$HOME/.config/opencode/providers.json" ] ;;
    step_caching)   [ -d "$HOME/.cache/opencode-setup" ] ;;
    step_security)  [ -f "$HOME/.config/opencode/model-policy.json" ] ;;
    step_local_memory) [ -d "$HOME/.config/opencode/memory" ] || [ -d "$HOME/.local/share/opencode" ] ;;
    *)              return 2 ;;
  esac
}

# _step_skip <key> [name]
#
# The step is skipped when it finished before AND the thing it installed is
# still there. When the state is gone, the step runs again - that is the
# difference between a resume and a skip.
_step_skip() {
  grep -qxF "$1" "$PROGRESS" 2>/dev/null || return 1

  local verifier_rc=0
  _step_verifier "$1" || verifier_rc=$?

  case "$verifier_rc" in
    0)
      log "Skip: ${2:-$1} (completed earlier)"
      return 0
      ;;
    2)
      log "Skip: ${2:-$1} (completed earlier)"
      return 0
      ;;
    *)
      log "Re-run: ${2:-$1} — the installed state is no longer there"
      return 1
      ;;
  esac
}

# _step_done
#
# The file of the progress holds the names of the steps that are done,
# and it holds them once each.
#
# The file grew at every run: four days of runs left seven thousand
# lines in it, and a third of them were the same name written again and
# again. The check of the step looks for the name in the file, and a
# name that is written twice is a name that is written twice.
_step_done() {
  [ "${DRY_RUN:-false}" = "true" ] && return 0
  mkdir -p "$(dirname "$PROGRESS")" 2>/dev/null || true
  if grep -qxF "$1" "$PROGRESS" 2>/dev/null; then
    return 0
  fi
  echo "$1" >> "$PROGRESS"
  _compact_progress
}

# _compact_progress
#
# The file of the progress is cleaned of the names that are written
# more than once. The file is the memory of the installer of what it
# has done, and a memory that holds the same thing three thousand
# times is a memory that nobody can read.
_compact_progress() {
  [ -f "$PROGRESS" ] || return 0
  local lines
  lines="$(wc -l < "$PROGRESS" 2>/dev/null || echo 0)"
  # The file is cleaned when it is more than a thousand lines: the file
  # of a machine that is installed and re-installed often.
  [ "$lines" -gt 1000 ] || return 0
  local tmp
  tmp="$(mktemp "${PROGRESS}.XXXXXX" 2>/dev/null)" || return 0
  sort -u "$PROGRESS" > "$tmp" 2>/dev/null && mv "$tmp" "$PROGRESS" 2>/dev/null || rm -f "$tmp" 2>/dev/null
  return 0
}


# ── WAL (Write-Ahead Log) checkpoint system ──────────────────────────────────
WAL_FILE="${HOME}/.cache/opencode-setup/wal.md"
WAL_MODULE_COUNT=0  # NOTE: not atomic — parallel subshells lose increments (cosmetic only, F2.3)
_WAL_TOTAL="${WAL_TOTAL:-41}"

_wal_checkpoint() {
  local step_name="${1:-}"
  local module_key="${2:-}"
  local status="${3:-DONE}"  # DONE or PARTIAL
  [ "${DRY_RUN:-false}" = "true" ] && return 0
  WAL_MODULE_COUNT=$((WAL_MODULE_COUNT + 1))
  if [ -f "$WAL_FILE" ]; then
    local now
    now=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
    _sed_i "s|_Updated:.*|_Updated: ${now}|" "$WAL_FILE" 2>/dev/null || true
    _sed_i "s|DONE: [0-9][0-9]*/${_WAL_TOTAL}|DONE: ${WAL_MODULE_COUNT}/${_WAL_TOTAL}|" "$WAL_FILE" 2>/dev/null || true
    if [ -n "$step_name" ]; then
      # Portable range+group form: BSD sed requires '{' at end of line
      _sed_i "/^## Next Step/,/^$/{
s|^- .*|- ${step_name} [${status}]|
}" "$WAL_FILE" 2>/dev/null || true
    fi
    # Only record DONE steps in PROGRESS (so PARTIAL steps re-run on next attempt)
    # Use _wal_locked_append for atomic writes in parallel scenarios
    if [ "$status" = "DONE" ]; then
      _wal_locked_append "$PROGRESS" "$module_key" 2>/dev/null || true
    fi
  fi
}

_wal_decide() {
  local decision="$1" rationale="${2:-}"
  [ "${DRY_RUN:-false}" = "true" ] && return 0
  if [ -f "$WAL_FILE" ]; then
    local entry
    if [ -n "$rationale" ]; then
      entry="- ${decision} — ${rationale}"
    else
      entry="- ${decision}"
    fi
    # Portable append form: 'a\' + newline works in both GNU and BSD sed
    _sed_i "/^## Recent Decisions/a\\
${entry}" "$WAL_FILE" 2>/dev/null || true
  fi
  log "Decision: $decision"
}

# ── Progress spinner for long operations ────────────────────────────────────
_spin() {
  local pid=$1 msg="${2:-Working}" i=0
  local spin='⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏'
  while kill -0 "$pid" 2>/dev/null; do
    printf "\r  ${CYAN}%s${NC} %s" "${spin:$((i++ % 10)):1}" "$msg"
    sleep 0.1
  done
  printf "\r\033[K"
}

# ── MCP registry (bash 3.2 indexed arrays) ──────────────────────────────────
MCP_NAMES=()
MCP_PKGS=()

# The servers that the runner of a pipeline needs.
#
# The mode of the runner installed every server of the registry, and
# every one of them is a package that npm installs: a runner with a
# slow answer to the registry spent minutes on servers that the
# pipeline never asked for.
CI_ESSENTIAL_MCP_NAMES=(
  "filesystem"
  "context7-official"
)
_mcp_add() { local i=${#MCP_NAMES[@]}; MCP_NAMES[$i]="$1"; MCP_PKGS[$i]="$2"; }
_mcp_lookup() {
  local i
  for ((i=0; i<${#MCP_NAMES[@]}; i++)); do
    [ "${MCP_NAMES[$i]}" = "$1" ] && { echo "${MCP_PKGS[$i]}"; return 0; }
  done
  return 1
}
_mcp_add "context7"              "c7-mcp-server"
_mcp_add "context7-official"     "@upstash/context7-mcp"
_mcp_add "filesystem"            "@modelcontextprotocol/server-filesystem"
_mcp_add "agentic-tools"         "@pimzino/agentic-tools-mcp"
_mcp_add "codegraph"             "@colbymchenry/codegraph"
_mcp_add "playwright"            "@playwright/mcp"
_mcp_add "agent-browser"         "agent-browser-mcp-server"
_mcp_add "loopsense"             "@loopsense/mcp"
_mcp_add "github"                "@modelcontextprotocol/server-github"
_mcp_add "postgres"              "@modelcontextprotocol/server-postgres"
_mcp_add "gitlab"                "mcp-server-gitlab"
_mcp_add "google-maps"           "mcp-server-google-maps"
_mcp_add "sequential-thinking"   "@modelcontextprotocol/server-sequential-thinking"
_mcp_add "memorylayer"           "@scitrera/memorylayer-mcp-server"
_mcp_add "chrome-devtools"       "chrome-devtools-mcp"
_mcp_add "memory"                "@modelcontextprotocol/server-memory"
_mcp_add "redis"                 "@modelcontextprotocol/server-redis"
_mcp_add "brave-search"          "brave-search-mcp"
_mcp_add "sqlite"                "mcp-server-sqlite"
_mcp_add "excalidraw"            "excalidraw-architect-mcp"
_mcp_add "notion"                "@notionhq/notion-mcp-server"
_mcp_add "websearch"             "mcp-searxng"
_mcp_add "open-orchestra"        "open-orchestra"
# NOTE: git, fetch, time MCPs are Python packages — installed via uvx/pip (not npm)
#       mcp-server-git, mcp-server-fetch, mcp-server-time on npm are security canaries!

# ── Interactive gate helper ─────────────────────────────────────────────────
_gate() {
  local flag_var="$1"
  if [ "${MODE:-}" = "full" ] && [ -n "${INTERACTIVE_DO_SYSTEM:-}" ]; then
    local flag_val="${!flag_var}"
    # The answer of the person is "y", and the answer of the mode of a
    # runner is "true".
    #
    # The gate knew only the first one, so the mode of a runner was
    # read as a refusal: the modules that the mode of a runner asks
    # for were skipped, and the run reported every step as done.
    case "$flag_val" in
      y|Y|yes|YES|true|TRUE|on|ON|1) return 0 ;;
      *) return 1 ;;
    esac
  fi
  return 0
}

# ── Dry-run mode ────────────────────────────────────────────────────────────
if [ "${DRY_RUN:-false}" = "true" ]; then
  _dry() { info "[DRY] $*"; return 0; }
else
  _dry() { "$@"; }
fi

# ── PATH exports ────────────────────────────────────────────────────────────
NPM_GLOBAL="$HOME/.npm-global"
# The modules run in a subshell, and they have to know where the
# packages of this machine go.
export NPM_GLOBAL
N_PREFIX="$HOME/.n"
CORE_PATH="$NPM_GLOBAL/bin:$HOME/.local/bin:$HOME/.n/bin:$HOME/.bun/bin:$HOME/.cargo/bin:$HOME/.jbang/bin:$HOME/.dotnet:$HOME/go/bin:/usr/local/go/bin"
# The path of the project is exported: the services that are installed
# need it, and the manager of the session does not have it.
export CORE_PATH

# The directories of the system are on the path.
#
# The path of a person is not the path of the machine: the program
# that raises the rights ("sudo") and the manager of the packages
# ("apt-get") live in the directories of the system, and a person who
# was switched to another user — a script that runs the installer, a
# session of a service — has a path that does not carry them.
#
# The installer could not raise its rights without them, and it said
# that Python could not be installed: the truth was that the program
# that installs Python was not on the path.
for _sysdir in /usr/local/sbin /usr/sbin /sbin; do
  case ":$PATH:" in
    *":$_sysdir:"*) ;;
    *) [ -d "$_sysdir" ] && PATH="$_sysdir:$PATH" ;;
  esac
done
unset _sysdir

export PATH="$CORE_PATH:$PATH"
export N_PREFIX="$N_PREFIX"
# Loading a module must never persist a test HOME or alter a project .npmrc.
export NPM_CONFIG_PREFIX="${NPM_CONFIG_PREFIX:-$NPM_GLOBAL}"

# npm is given a bound for the network.
#
# The registry of npm is asked and the answer is waited for, and on a
# machine behind a proxy that does not answer the wait is the length
# of the install: the installation of the runner of a pipeline stood
# for six minutes on a package that was never going to arrive.
#
# The bound is the answer of the machine: a machine with a slow
# answer can say so.
export NPM_CONFIG_FETCH_TIMEOUT="${NPM_CONFIG_FETCH_TIMEOUT:-${NPM_FETCH_TIMEOUT:-30000}}"
export NPM_CONFIG_FETCH_RETRIES="${NPM_CONFIG_FETCH_RETRIES:-${NPM_FETCH_RETRIES:-1}}"
export NPM_CONFIG_FETCH_RETRY_MAXTIMEOUT="${NPM_CONFIG_FETCH_RETRY_MAXTIMEOUT:-${NPM_FETCH_RETRY_MAXTIMEOUT:-10000}}"
# ── Version pinning (R13: Reproducibility) ──────────────────────────────────
# All tool versions are pinned here for reproducible installs.
# Override via env vars or setup.conf if needed.
#
# The versions of the tools that are pinned to an exact number are read
# from the registry of the tools. The registry is one file, so the
# ordinary installation, the bundle and the checks agree: they used to
# name different versions of Bun and of OpenCode in three places, and
# the machine ended up with the version that the least important of
# the three had.
TOOL_VERSIONS_FILE="${TOOL_VERSIONS_FILE:-$SCRIPT_DIR/src/data/tool-versions.json}"

_tool_version() { # <name of the tool>
  local _name="$1" _version=""
  [ -f "$TOOL_VERSIONS_FILE" ] || return 0
  _version="$(python3 -c "
import json, sys
try:
    with open(sys.argv[1]) as handle:
        data = json.load(handle)
except Exception:
    sys.exit(0)
print((data.get('tools') or {}).get(sys.argv[2], {}).get('version', ''))
" "$TOOL_VERSIONS_FILE" "$_name" 2>/dev/null || true)"
  printf '%s' "$_version"
}

# The version is read from the registry of the tools, and the registry
# is read by a Python program.
#
# The version was read when this module was loaded - and the Python is
# installed later in the run, so on a machine that has never seen the
# installer the version was empty: the agent was installed without a
# version, or not at all, and the run said that every step was done.
#
# The version is therefore read when it is asked for, and read again
# if it was empty the first time.
_tool_version_or_empty() { # <name of the variable> <name of the tool>
  # The name of the variable is checked before it is used: the name
  # comes from the code of the project, but a name that is not a name
  # is a command, and a command is not read from a variable.
  case "$1" in
    [A-Za-z_][A-Za-z0-9_]*) ;;
    *) return 0 ;;
  esac
  local _value=""
  eval "_value=\${$1-}"
  if [ -z "$_value" ]; then
    _value="$(_tool_version "$2")"
  fi
  printf '%s' "$_value"
}

NODE_VER="${NODE_VER:-24}"
PYTHON_VER="${PYTHON_VER:-3.14}"
GO_VER="${GO_VER:-1.26}"
RUST_VER="${RUST_VER:-1.97.1}"
JAVA_VER="${JAVA_VER:-25}"
DOTNET_VER="${DOTNET_VER:-10}"
ZIG_VER="${ZIG_VER:-0.15.2}"
# The runtime of the plugin host of OpenCode is Bun, and the version of
# Bun that the workflows of the project use is the version that is
# installed.
# The versions are read when they are asked for.
#
# They were read when this module was loaded, and the Python that
# reads the registry of the tools is installed in the middle of the
# run: on a machine that has never seen the installer the versions
# were empty, and the agent was installed without a version - or not
# at all - while the run reported every step as done.
OPENCODE_VER="${OPENCODE_VER:-}"
BUN_VER="${BUN_VER:-}"
OPENCODE_CLI_VER="${OPENCODE_CLI_VER:-}"
# The version of the CLI of OpenCode is the version of OpenCode.

export NODE_VER PYTHON_VER GO_VER RUST_VER JAVA_VER DOTNET_VER ZIG_VER BUN_VER OPENCODE_CLI_VER
export OPENCODE_VER

# ── Isolated Circuit Mode ────────────────────────────────────────────────────
# When enabled, all LLM providers use local OpenAI-compatible servers.
# Set via: --isolated flag, ISOLATED_CIRCUIT=true in setup.conf, or env var.
ISOLATED_CIRCUIT="${ISOLATED_CIRCUIT:-}"
[ -z "$ISOLATED_CIRCUIT" ] && [ -f "$HOME/.config/opencode-setup/setup.conf" ] && \
  . "$HOME/.config/opencode-setup/setup.conf" 2>/dev/null && \
  ISOLATED_CIRCUIT="${ISOLATED_CIRCUIT:-}"
[ -z "$ISOLATED_CIRCUIT" ] && ISOLATED_CIRCUIT="${OPENCODE_ISOLATED_CIRCUIT:-${OPencode_ISOLATED_CIRCUIT:-}}"
[ -z "$ISOLATED_CIRCUIT" ] && ISOLATED_CIRCUIT="false"
case "$(printf '%s' "${ISOLATED_CIRCUIT:-}" | tr '[:upper:]' '[:lower:]')" in true|1|yes|on|enabled) ISOLATED_CIRCUIT="true";; *) ISOLATED_CIRCUIT="false";; esac
export ISOLATED_CIRCUIT

# ── The one thing the installer needs before it can do anything ───────────
# _ensure_python3
#
# Python is not one of the things the installer installs; it is one of the
# things the installer needs in order to install. The configuration is
# generated by a Python program, the TOML is parsed by Python, and the
# checks at the end of the run are Python as well.
#
# So on a machine that has never seen the installer, the first thing that
# has to be true is that Python is there. Without this the run died with
# "python3: command not found" - in the middle of the configuration
# generation, with the machine half set up and no explanation of why.
#
# The package manager is used, so this needs the privileges the installer
# already asks for. When it cannot be installed, the reason is said
# plainly instead of leaving a "command not found" further down.
# _use_bundled_runtime
#
# Puts the runtime of the offline bundle on the PATH.
#
# On a machine without a network the bundle is the only place Node and
# OpenCode can come from. The bundle is unpacked next to the offline
# bundle directory, and the runtime is looked for in both places - the
# bundle may be unpacked inside the bundle directory or next to it.
_use_bundled_runtime() {
  local base="$HOME/.cache/opencode-setup/offline-bundle"
  local found=""

  local node_dir
  node_dir="$(_first_existing "$base/bundle/node/runtime/bin" "$base/node/runtime/bin")"
  if [ -n "$node_dir" ] && [ -x "$node_dir/node" ]; then
    export PATH="$node_dir:$PATH"
    # The node of the bundle is linked where a person expects to find
    # it, so that a script that runs "node" finds it without knowing
    # where the bundle is.
    mkdir -p "$HOME/.local/bin" 2>/dev/null || true
    ln -sf "$node_dir/node" "$HOME/.local/bin/node" 2>/dev/null || true
    found="Node"
  fi

  # uv launches the MCP servers that work without a network. It is a
  # single binary, and the bundle carries it.
  local uv_bin
  uv_bin="$(_first_existing "$base/bundle/uv/runtime/uv" "$base/uv/runtime/uv")"
  if [ -n "$uv_bin" ] && [ -x "$uv_bin" ]; then
    mkdir -p "$HOME/.local/bin" 2>/dev/null || true
    ln -sf "$uv_bin" "$HOME/.local/bin/uv" 2>/dev/null || true
    ln -sf "$uv_bin" "$HOME/.local/bin/uvx" 2>/dev/null || true
    export PATH="$HOME/.local/bin:$PATH"
    found="${found:+$found and }uv"
  fi

  local opencode_bin
  opencode_bin="$(_first_existing "$base/bundle/opencode/runtime/opencode" "$base/opencode/runtime/opencode")"
  if [ -n "$opencode_bin" ] && [ -x "$opencode_bin" ]; then
    mkdir -p "$HOME/.local/bin" 2>/dev/null || true
    ln -sf "$opencode_bin" "$HOME/.local/bin/opencode" 2>/dev/null || true
    export PATH="$HOME/.local/bin:$PATH"
    found="${found:+$found and }OpenCode"
  fi

  [ -n "$found" ] && log "The $found of the offline bundle is used."
  return 0
}

_ensure_python3() {
  command -v python3 >/dev/null 2>&1 && return 0

  # The bundle may carry a Python of its own.
  #
  # On a machine without a network the package manager cannot install
  # one, and the installer cannot run without Python: the configuration
  # is generated by a Python program. The bundle is the only place a
  # Python can come from on such a machine, so it is looked in first.
  if [ -n "${BUNDLE_PYTHON:-}" ] && [ -x "$BUNDLE_PYTHON" ]; then
    export PATH="$(dirname "$BUNDLE_PYTHON"):$PATH"
    command -v python3 >/dev/null 2>&1 && return 0
  fi
  # The bundle holds its Python under the directory it was unpacked
  # into. The path is searched rather than built, because the bundle may
  # be unpacked next to the bundle directory or inside it.
  local bundled_python
  bundled_python="$(ls "$HOME/.cache/opencode-setup/offline-bundle/bundle/python/runtime/python/bin/python3" \
                         "$HOME/.cache/opencode-setup/offline-bundle/python/runtime/python/bin/python3" \
                         2>/dev/null | head -1)"
  if [ -n "$bundled_python" ] && [ -x "$bundled_python" ]; then
    export PATH="$(dirname "$bundled_python"):$PATH"
    command -v python3 >/dev/null 2>&1 && {
      log "The Python of the offline bundle is used."
      return 0
    }
  fi

  if [ "${SKIP_PYTHON_BOOTSTRAP:-false}" = "true" ]; then
    return 1
  fi

  # The package manager of this machine, using the abstraction the core
  # module already has.
  #
  # The privilege escalation goes through _sudo, which knows how to answer
  # a password prompt. A machine where the installer is already running as
  # root - a container, a CI runner - does not need sudo, and a sudo that
  # is not installed would fail for the wrong reason.
  local elevate=""
  if [ "$(id -u)" != "0" ]; then
    elevate="_sudo"
  fi

  case "${PKG_MANAGER:-}" in
    apt)    _timeout "${PKG_TIMEOUT:-180}" $elevate apt-get update -qq >/dev/null 2>&1 && _timeout "${PKG_TIMEOUT:-180}" $elevate apt-get install -y -qq python3 >/dev/null 2>&1 ;;
    dnf)    $elevate dnf install -y -q python3 >/dev/null 2>&1 ;;
    pacman) $elevate pacman -Sy --noconfirm python >/dev/null 2>&1 ;;
    apk)    $elevate apk add --no-cache python3 >/dev/null 2>&1 ;;
    zypper) $elevate zypper --non-interactive install python3 >/dev/null 2>&1 ;;
    brew)   brew install python3 >/dev/null 2>&1 ;;
    *)      return 1 ;;
  esac

  if command -v python3 >/dev/null 2>&1; then
    warn "Python was installed, because the installer needs it to install."
    return 0
  fi

  err "This installer needs Python 3, and it could not be installed."
  err "Install it and run the installer again:"
  err "  Debian/Ubuntu: sudo apt-get install python3"
  err "  Fedora/RHEL:   sudo dnf install python3"
  err "  Arch:          sudo pacman -S python"
  err "  macOS:         brew install python3"
  return 1
}

# ── TOML config parsing (python3 tomllib, no PyYAML) ─────────────────────────
# _toml_get FILE SECTION KEY — return scalar value, exit 1 if not found
# SECTION uses dot notation: "meta.profile" → [meta] → profile
_toml_get() {
  local file="$1" section="$2" key="$3"
  [ ! -f "$file" ] && return 1
  python3 -c "
import tomllib, sys
try:
    with open('$file', 'rb') as f:
        data = tomllib.load(f)
    parts = '$section'.split('.')
    for p in parts:
        data = data[p]
    val = data['$key']
    if isinstance(val, bool):
        print('true' if val else 'false')
    else:
        print(val)
except (KeyError, TypeError, FileNotFoundError):
    sys.exit(1)
" 2>/dev/null
}

# _toml_load FILE — export TOML values as flat UPPER_CASE env vars
# Only sets vars NOT already set (preserves CLI/env precedence).
# Format: [user] name="alex" → USER_NAME="alex"
_toml_load() {
  local file="$1"
  [ ! -f "$file" ] && return 1
  local IFS=$'\n'
  # shellcheck disable=SC2207
  local pairs=($(python3 -c "
import tomllib, sys
def flatten(d, prefix=''):
    for k, v in d.items():
        key = f'{prefix}_{k}' if prefix else k
        if isinstance(v, dict):
            yield from flatten(v, key)
        elif isinstance(v, bool):
            yield (key.upper().replace('-','_'), 'true' if v else 'false')
        elif isinstance(v, (int, float)):
            yield (key.upper().replace('-','_'), str(v))
        elif isinstance(v, str):
            yield (key.upper().replace('-','_'), v)
try:
    with open('$file', 'rb') as f:
        data = tomllib.load(f)
    for k, v in flatten(data):
        print(f'{k}={v}')
except Exception as e:
    print(f'TOML_ERROR: {e}', file=sys.stderr)
    sys.exit(1)
" 2>/dev/null))
  local pair
  for pair in "${pairs[@]}"; do
    local var_name="${pair%%=*}"
    local var_val="${pair#*=}"
    # Only set if not already defined (CLI/env take precedence)
    if [ -z "${!var_name+x}" ] || [ -z "${!var_name}" ]; then
      export "$var_name=$var_val"
    fi
  done
}

# _toml_print_resolved FILE — dump all key=value pairs for --print-config
_toml_print_resolved() {
  local file="$1"
  [ ! -f "$file" ] && return 1
  python3 -c "
import tomllib
def flatten(d, prefix=''):
    for k, v in d.items():
        key = f'{prefix}.{k}' if prefix else k
        if isinstance(v, dict):
            yield from flatten(v, key)
        elif isinstance(v, bool):
            yield (key, 'true' if v else 'false')
        elif isinstance(v, (int, float)):
            yield (key, str(v))
        elif isinstance(v, str):
            yield (key, v)
try:
    with open('$file', 'rb') as f:
        data = tomllib.load(f)
    for k, v in flatten(data):
        print(f'  {k} = {v}')
except Exception as e:
    print(f'  ERROR: {e}')
" 2>/dev/null
}

# ── i18n: Russian CLI output if LANG=ru* (R18: Accessibility) ───────────────
CLI_LANG="${CLI_LANG:-${LANG:-}}"
case "$CLI_LANG" in ru*) CLI_LANG="ru";; *) CLI_LANG="en";; esac
export CLI_LANG


# ── Port resolution — detect free ports, apply shifts, avoid collisions ─────
_port_is_free() {
  local port="$1"
  if command -v ss &>/dev/null; then
    ! ss -tlnp 2>/dev/null | grep -q ":${port} "
  elif command -v netstat &>/dev/null; then
    ! netstat -tlnp 2>/dev/null | grep -q ":${port} "
  else
    (echo >/dev/tcp/127.0.0.1/"$port") 2>/dev/null && return 1 || return 0
  fi
}

_find_free_port() {
  local base="$1" max="${2:-50}"
  local port="$base"
  while (( port < base + max )); do
    if _port_is_free "$port"; then echo "$port"; return 0; fi
    ((port++))
  done
  echo "$base"
  warn "Port range $base-$((base + max - 1)) exhausted — falling back to $base"
  return 1
}

_resolve_service_port() {
  local svc="$1" default="$2"
  local port=""
  local env_name
  env_name="$(printf '%s' "$svc" | tr '[:lower:]' '[:upper:]')_PORT"
  port="${!env_name:-}"
  if [ -z "$port" ] || [ "$port" = "0" ]; then
    # shellcheck disable=SC1090
    [ -f "$SETUP_CONF" ] && . "$SETUP_CONF" 2>/dev/null && port="${!env_name:-}"
  fi
  if [ -z "$port" ] || [ "$port" = "0" ]; then
    port="$(_find_free_port "$default")"
    _set_config "$(printf '%s' "$svc" | tr '[:lower:]' '[:upper:]')_PORT" "$port"
  fi
  echo "$port"
}

# ── Port introspection — return the owning container/process for a listening port
# Usage:  owner=$(_port_listening_owner 6379)
# Output: "container_name" or "pid/NNN" or "<unknown>" if bound but unidentified
# Returns empty string if the port is FREE.
_port_listening_owner() {
  local port="$1"
  # Fast path: if the port is free, return empty immediately.
  if _port_is_free "$port" 2>/dev/null; then
    return 0
  fi
  local owner="" pid="" cname=""
  # 1) Try ss -tlnpH (Linux). PID column only present when invoked as root.
  if command -v ss >/dev/null 2>&1; then
    pid="$(ss -tlnpH "sport = :$port" 2>/dev/null | grep -oE 'pid=[0-9]+' | head -1 | cut -d= -f2 || true)"
  fi
  # 2) Fallback to lsof (macOS + Linux)
  if [ -z "$pid" ] && command -v lsof >/dev/null 2>&1; then
    pid="$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null | head -1 || true)"
  fi
  # 3) Cross-reference against docker container names (running first, then all)
  # Docker's Ports column uses formats like:
  #   "0.0.0.0:6379->6379/tcp"          — single port mapping
  #   "0.0.0.0:6333-6334->6333-6334/tcp" — port-range mapping
  #   "[::]:16379->6379/tcp"            — IPv6 binding
  if command -v docker >/dev/null 2>&1; then
    cname="$(docker ps --format '{{.Names}} {{.Ports}}' 2>/dev/null \
              | grep -E ":${port}(->|-|,| |\$)" | head -1 | awk '{print $1}')"
    # Fallback: also check Created/Exited containers (port may be held by docker-proxy
    # even when the container is not running, e.g. stuck in Created state).
    if [ -z "$cname" ]; then
      cname="$(docker ps -a --format '{{.Names}} {{.Ports}}' 2>/dev/null \
                | grep -E ":${port}(->|-|,| |\$)" | head -1 | awk '{print $1}')"
      [ -n "$cname" ] && cname="${cname} (Created/Exited)"
    fi
  fi
  if [ -n "$cname" ]; then
    owner="$cname"
  elif [ -n "$pid" ]; then
    owner="pid/$pid"
  else
    owner="<unknown>"
  fi
  printf '%s' "$owner"
}

# ── State-detection helpers — used by `dev state` and pre-flight checks
# Each returns 0 (present/healthy) or 1 (absent/broken); echoes a one-line summary
_state_check_binary() {  # _state_check_binary NAME
  local name="$1"
  if command -v "$name" >/dev/null 2>&1; then
    printf "PRESENT %-12s -> %s\n" "$name" "$(command -v "$name")"
    return 0
  fi
  printf "MISSING %-12s (not on PATH)\n" "$name"
  return 1
}

_state_check_port() {  # _state_check_port PORT LABEL
  local port="$1" label="$2"
  if _port_is_free "$port"; then
    printf "FREE    %-12s :%s\n" "$label" "$port"
    return 0
  fi
  local owner
  owner="$(_port_listening_owner "$port")"
  printf "BOUND   %-12s :%s  by %s\n" "$label" "$port" "${owner:-<unknown>}"
  return 1
}

_state_check_file() {  # _state_check_file PATH LABEL
  local path="$1" label="$2"
  if [ -f "$path" ]; then
    printf "PRESENT %-12s %s\n" "$label" "$path"
    return 0
  fi
  printf "MISSING %-12s %s\n" "$label" "$path"
  return 1
}

_state_check_service() {  # _state_check_service CONTAINER_NAME LABEL
  local cname="$1" label="$2"
  if docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "$cname"; then
    printf "RUNNING %-12s %s\n" "$label" "$cname"
    return 0
  fi
  local state
  state="$(docker ps -a --format '{{.Names}}\t{{.State}}' 2>/dev/null | grep -E "^${cname}\b" | cut -f2)"
  if [ -n "$state" ]; then
    printf "STOPPED %-12s %s (%s)\n" "$label" "$cname" "$state"
  else
    printf "MISSING %-12s %s (no container)\n" "$label" "$cname"
  fi
  return 1
}

_service_mode() {
  local svc="$1"
  local mode_var
  mode_var="$(printf '%s' "$svc" | tr '[:lower:]' '[:upper:]')_MODE"
  local mode="${!mode_var:-}"
  if [ -z "$mode" ] && [ -f "$SETUP_CONF" ]; then
    # shellcheck disable=SC1090
    . "$SETUP_CONF" 2>/dev/null
    mode="${!mode_var:-}"
  fi
  mode="${mode:-local}"
  local mode_lower
  mode_lower="$(printf '%s' "$mode" | tr '[:upper:]' '[:lower:]')"
  case "$mode_lower" in
    local|external|disabled) echo "$mode_lower" ;;
    *) echo "local" ;;
  esac
}

_set_config() {
  local key="$1" value="$2"
  mkdir -p "$(dirname "$SETUP_CONF")"
  if [ -f "$SETUP_CONF" ] && grep -q "^${key}=" "$SETUP_CONF" 2>/dev/null; then
    _sed_i "s|^${key}=.*|${key}=${value}|" "$SETUP_CONF"
  else
    echo "${key}=${value}" >> "$SETUP_CONF"
  fi
}

SETUP_CONF="${SETUP_CONF:-$HOME/.config/opencode-setup/setup.conf}"
export SETUP_CONF

DEPLOYMENT_PROFILE="${DEPLOYMENT_PROFILE:-}"
# shellcheck disable=SC1090
[ -z "$DEPLOYMENT_PROFILE" ] && [ -f "$SETUP_CONF" ] &&   . "$SETUP_CONF" 2>/dev/null && DEPLOYMENT_PROFILE="${DEPLOYMENT_PROFILE:-}"
DEPLOYMENT_PROFILE="${DEPLOYMENT_PROFILE:-personal}"
# The profile is accepted under more than one spelling, because a name that
# is written one way in the wizard and another way in the core is a name
# that silently becomes the default. "air-gap" is what a person types;
# "airgapped" is what the project has always used.
case "$(printf '%s' "${DEPLOYMENT_PROFILE:-}" | tr '[:upper:]' '[:lower:]')" in
  personal|corporate|airgapped|air-gap|airgap|hybrid) ;;
  *) DEPLOYMENT_PROFILE="personal" ;;
esac
export DEPLOYMENT_PROFILE

# ── Service port lookup (bash 3.2 case-dispatch) ────────────────────────────
_get_service_port() {
  case "${1:-}" in
    postgres)         echo "5432" ;;
    qdrant)           echo "6333" ;;
    redis)            echo "6379" ;;
    prometheus)       echo "9090" ;;
    grafana)          echo "3001" ;;
    node_exporter)    echo "9100" ;;
    metrics_exporter) echo "9464" ;;
    gui)              echo "4200" ;;
    ollama)           echo "11434" ;;
    vllm)             echo "8000" ;;
    sglang)           echo "30000" ;;
    chromadb)         echo "8000" ;;
    memorylayer)      echo "61001" ;;
    kafka)            echo "9092" ;;
    neo4j)            echo "7474" ;;
    minio)            echo "9000" ;;
    searxng)          echo "8888" ;;
    open_webui)       echo "3300" ;;
    *)                echo "" ;;
  esac
}

OPENCODE_LOCAL_ENDPOINT="${OPENCODE_LOCAL_ENDPOINT:-${OPencode_LOCAL_ENDPOINT:-http://localhost:11434/v1}}"
export OPENCODE_LOCAL_ENDPOINT

# ── Help function ────────────────────────────────────────────────────────────
# Usage: _core_help
# Displays help for core module functions.
_core_help() {
  cat <<EOF
Core Infrastructure Module (v${SCRIPT_VERSION})

Functions:
  _check_bash_version    Check bash version compatibility
  _service_mode          Get service mode (local/external/disabled)
  _resolve_service_port  Resolve service port with fallback
  _find_free_port        Find available port
  _port_is_free          Check if port is available
  _port_listening_owner  Get process listening on port
  _set_config            Set configuration value
  _get_config            Get configuration value
  _get_service_port      Get default port for service

Variables:
  SCRIPT_VERSION         Script version
  ARCH                   System architecture
  PKG_MANAGER            Package manager
  SETUP_CONF             Setup configuration file
  DL_CACHE               Download cache directory

Usage:
  source src/lib/00-core.sh
  _core_help             Show this help
EOF
}
