#!/usr/bin/env bash
# lib/11-opencode.sh — OpenCode CLI + Bun + auth.json (STEP 8)
# Requires: MODE, OPENCODE_VER, DEEPSEEK_KEY, API_KEY, XAI_KEY, etc.
set -euo pipefail

# The CI mode installs the CLI as well.
#
# The mode promised the CLI, the Bun and the MCP servers that matter,
# and it installed none of them: the module that installs them ran for
# the modes of a machine and not for the mode of a runner, and the run
# reported every step as done. A runner of a pipeline that has no
# agent has a pipeline that cannot use one.
if ([ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "update" ] || [ "$MODE" = "airgap" ] || [ "${CI_MODE:-false}" = "true" ]) && _gate "INTERACTIVE_DO_OPENCODE"; then
  section "OpenCode CLI"

  # The version of the agent is read now, and not when the modules were
  # loaded: the Python that reads the registry of the tools is
  # installed in the middle of the run, and on a machine that has
  # never seen the installer the version was empty.
  OPENCODE_VER="$(_tool_version_or_empty OPENCODE_VER opencode)"
  BUN_VER="$(_tool_version_or_empty BUN_VER bun)"
  OPENCODE_CLI_VER="$(_tool_version_or_empty OPENCODE_CLI_VER opencode)"

  # The version that is installed is the version that the configuration
  # of this project is written for.
  #
  # The check used to be "is there a program called opencode": an
  # OpenCode of an earlier version was on the machine, and it was left
  # alone - and the configuration of the agent, which is written in the
  # shape of the new version, was not read by it. The agent ran with
  # every permission, and the file looked complete.
  _installed_opencode_version=""
  if command -v opencode &>/dev/null; then
    _installed_opencode_version="$(opencode --version 2>/dev/null | tr -d '[:space:]' || true)"
    _installed_opencode_version="${_installed_opencode_version#opencodev}"
    _installed_opencode_version="${_installed_opencode_version#v}"
  fi

  if [ -n "$_installed_opencode_version" ] && [ "$_installed_opencode_version" = "$OPENCODE_VER" ]; then
    log "OpenCode $_installed_opencode_version already installed"
  else
    if [ -n "$_installed_opencode_version" ]; then
      info "OpenCode $_installed_opencode_version is on the machine — the version of this project is $OPENCODE_VER."
    else
      info "Installing OpenCode CLI ($OPENCODE_VER)..."
    fi

    # The release of the project carries the CLI as an archive of the
    # platform, and the archive is verified against the checksum that
    # the release publishes.
    #
    # The registry of npm carries the versions of the first line of the
    # project, and the second line is published as a release: the
    # installation asked the registry for the second version and the
    # registry answered that it does not have it.
    if _opencode_install_from_release "$OPENCODE_VER"; then
      log "OpenCode $OPENCODE_VER installed (release)"
    elif _timeout 120 _npm_install_global "opencode-ai@${OPENCODE_VER}" --prefer-offline 2>/dev/null; then
      log "OpenCode $(opencode --version 2>/dev/null || echo 'installed')"
    elif _curl "https://opencode.ai/install" /tmp/opencode-install.sh 2>/dev/null; then
      _timeout 60 bash /tmp/opencode-install.sh 2>/dev/null && log "OpenCode installed (curl)" || warn "OpenCode could not be installed by the script of the project."
      rm -f /tmp/opencode-install.sh
    else
      warn "OpenCode install failed — install manually: bash scripts/install-opencode-release.sh $OPENCODE_VER"
    fi
  fi
  _step_done step_opencode

  # Write API keys to auth.json for immediate use (before secrets.env is sourced)
  AUTH_FILE="$HOME/.local/share/opencode/auth.json"
  mkdir -p "$(dirname "$AUTH_FILE")"
  python3 -c "
import json, os
auth = {}
if os.path.exists('$AUTH_FILE'):
    try:
        with open('$AUTH_FILE') as f:
            auth = json.load(f)
    except: pass
dk = '${DEEPSEEK_KEY:-}'
ak = '${API_KEY:-}'
xk = '${XAI_KEY:-}'
mk = '${MIMO_KEY:-}'
msk = ''
mmk = '${MINIMAX_KEY:-}'
ghk = '${GITHUB_TOKEN:-}'
glk = '${GITLAB_TOKEN:-}'
gmk = '${GOOGLE_MAPS_KEY:-}'
if dk:
    auth['deepseek'] = {'type': 'api', 'key': dk}
if ak:
    auth['opencode'] = {'type': 'api', 'key': ak}
if xk:
    auth['xai'] = {'type': 'api', 'key': xk}
if mk:
    auth['mimo'] = {'type': 'api', 'key': mk}
if mmk:
    auth['minimax'] = {'type': 'api', 'key': mmk}
if ghk:
    auth['github'] = {'type': 'api', 'key': ghk}
if glk:
    auth['gitlab'] = {'type': 'api', 'key': glk}
if gmk:
    auth['google-maps'] = {'type': 'api', 'key': gmk}
if dk or ak or xk or mk or msk or mmk or ghk or glk or gmk:
    with open('$AUTH_FILE', 'w') as f:
        json.dump(auth, f, indent=2)
" 2>/dev/null || true
  [ -f "$AUTH_FILE" ] && chmod 600 "$AUTH_FILE" 2>/dev/null || true

  if ! command -v bun &>/dev/null; then
    if ! command -v unzip &>/dev/null; then
      if [ "$PKG_MANAGER" = "brew" ]; then
        brew install unzip &>/dev/null || true
      elif [ "$(id -u)" = "0" ]; then
        # A machine that is already root does not need sudo to install
        # a package - and a sudo that is not installed failed the run
        # over a utility that the installer wanted, not needed.
        "$PKG_MANAGER" install -y unzip &>/dev/null || true
      else
        _sudo_run apt-get install -y unzip &>/dev/null || true
      fi
    fi
    if command -v unzip &>/dev/null; then
      BUN_SCRIPT=$(mktemp /tmp/bun-install.XXXXXX.sh)
      if _curl "https://bun.sh/install" "$BUN_SCRIPT" 2>/dev/null; then
        bash "$BUN_SCRIPT" && export PATH="$HOME/.bun/bin:$PATH" && log "Bun installed" || warn "Bun install failed"
        rm -f "$BUN_SCRIPT"
      else
        warn "Bun download failed — install manually: curl -fsSL https://bun.sh/install | bash"
      fi
    else
      warn "Bun install failed (unzip unavailable)"
    fi
  else
    log "Bun already installed"
  fi

  # Install interaction mode wrappers (TUI/JSON/RPC/SDK)
  if [ -d "$SCRIPT_DIR/scripts" ]; then
    for script in oc-tui oc-json oc-sdk oc-rpc; do
      src_tgt=""
      if [ -f "$SCRIPT_DIR/scripts/${script}.sh" ]; then
        src_tgt="$SCRIPT_DIR/scripts/${script}.sh"
      elif [ -f "$SCRIPT_DIR/scripts/${script}.py" ]; then
        src_tgt="$SCRIPT_DIR/scripts/${script}.py"
      fi
      if [ -n "$src_tgt" ]; then
        if cp "$src_tgt" "$HOME/.local/bin/${script}" 2>/dev/null && chmod +x "$HOME/.local/bin/${script}" 2>/dev/null; then
          :
        else
          warn "Failed to install wrapper: ${script}"
        fi
      fi
    done
    log "Interaction mode wrappers installed (~/.local/bin/oc-*)"
  fi

  # AI SDK provider modules for custom OpenCode providers (minimax, mimo)
  section "AI SDK Provider Modules"
  _npm_install zod || true
  _npm_install @ai-sdk/openai-compatible || true
  # Set NODE_PATH so OpenCode can resolve custom provider npm packages
  NPM_GLOBAL="$(npm root -g 2>/dev/null || echo '')"
  if [ -n "$NPM_GLOBAL" ]; then
    # NODE_PATH may not be set at all, and a machine without it ended
    # the run with "unbound variable" - on the last line of the module,
    # after everything the module had to do was done.
    export NODE_PATH="$NPM_GLOBAL:${NODE_PATH:-}"
    log "NODE_PATH set to $NPM_GLOBAL"
  fi
  _step_done step_ai_sdk

  # The background server of OpenCode.
  #
  # The unit is installed here and not by hand: a unit that was put on
  # the machine once is a unit that the next machine does not have, and
  # the background server is what the panel and the metrics talk to.
  section "OpenCode background service"
  _opencode_bin="$(command -v opencode 2>/dev/null || true)"
  if [ -z "$_opencode_bin" ] && [ -x "$HOME/.opencode/bin/opencode" ]; then
    _opencode_bin="$HOME/.opencode/bin/opencode"
  fi
  if [ -n "$_opencode_bin" ] && command -v systemctl >/dev/null 2>&1; then
    # The service leaves the program running, so it is stopped by a
    # command of its own.
    SERVICE_STOP_CMD="$_opencode_bin service stop" \
      _service_install "opencode-serve" "$_opencode_bin service start" \
      "OpenCode background server (v2 API + web)" || warn "The background service of OpenCode was not installed"
  elif [ -z "$_opencode_bin" ]; then
    warn "OpenCode is not on the path — the background service is not installed."
  fi
fi
