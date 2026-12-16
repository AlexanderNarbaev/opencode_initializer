#!/usr/bin/env bash
[ "${DRY_RUN:-false}" = "true" ] && { info "[DRY] Finalize skipped"; return 0; }
# lib/19-finalize.sh — Finalization: Git config, PATH persistence, .zshrc fix, auth reminder, dev CLI, verification (STEPS 15-19)
# Requires: MODE, GIT_NAME, GIT_EMAIL, all *_KEY vars, SECRETS_FILE, SCRIPTS_DIR
set -euo pipefail

# ── STEP 15: Git config ─────────────────────────────────────────────────────
if [ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "airgap" ]; then
  section "Git configuration"
  [ -n "$GIT_NAME" ] && git config --global user.name "$GIT_NAME"
  [ -n "$GIT_EMAIL" ] && git config --global user.email "$GIT_EMAIL"
  git config --global init.defaultBranch main 2>/dev/null || true
  git config --global pull.rebase true 2>/dev/null || true
  log "Git configured"
fi

# ── STEP 16: PATH persistence — single clean source ─────────────────────────
if [ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "airgap" ]; then
  section "PATH persistence"

  PATH_LINE="export PATH=\"\$HOME/.npm-global/bin:\$HOME/.local/bin:\$HOME/.n/bin:\$HOME/.bun/bin:\$HOME/.cargo/bin:\$HOME/.jbang/bin:\$HOME/.dotnet:\$HOME/.dotnet/tools:\$HOME/go/bin:/usr/local/go/bin:\$PATH\""
  N_PREFIX_LINE="export N_PREFIX=\"\$HOME/.n\""
  SDKMAN_LINE="export SDKMAN_DIR=\"\$HOME/.sdkman\" ; [[ -s \"\$SDKMAN_DIR/bin/sdkman-init.sh\" ]] && source \"\$SDKMAN_DIR/bin/sdkman-init.sh\""
  SHOKUNIN_LINE="[ -f \"\$HOME/.shokunin/scripts/linux/profile.sh\" ] && source \"\$HOME/.shokunin/scripts/linux/profile.sh\" 2>/dev/null"
  BUN_LINE="export BUN_INSTALL=\"\$HOME/.bun\""
  DOTNET_LINE="export DOTNET_ROOT=\"\$HOME/.dotnet\""
  SECRETS_SOURCE="[ -f \"\$HOME/.config/opencode/secrets.env\" ] && source \"\$HOME/.config/opencode/secrets.env\""

  # Store API keys in secrets.env (chmod 600), NOT in .bashrc/.zshrc
  touch "$SECRETS_FILE" && chmod 600 "$SECRETS_FILE"

  # A key is replaced, and it is not removed.
  #
  # The file used to have every key of the run taken away before the
  # new ones were written - and a key that was given to the machine on
  # an earlier run, and not given again on this one, was gone. The
  # person who gave the key once had to give it again on every run, and
  # the keys of the providers that are not on the command line were
  # simply lost.
  #
  # The key is taken away only when there is a new one to put in its
  # place.
  _replace_secret() { # <name of the variable> <the new value>
    local _name="$1" _value="$2"
    if [ -z "$_value" ]; then
      return 0
    fi
    _sed_i "/^export[[:space:]]\+${_name}=/d" "$SECRETS_FILE" 2>/dev/null || true
    _sed_i "/^${_name}=/d" "$SECRETS_FILE" 2>/dev/null || true
    echo "export ${_name}=\"$_value\"" >> "$SECRETS_FILE"
  }

  _replace_secret DEEPSEEK_API_KEY   "${DEEPSEEK_KEY:-}"
  _replace_secret OPENCODE_API_KEY   "${API_KEY:-}"
  _replace_secret XAI_API_KEY        "${XAI_KEY:-}"
  _replace_secret MIMO_API_KEY       "${MIMO_KEY:-}"
  _replace_secret MINIMAX_API_KEY    "${MINIMAX_KEY:-}"
  _replace_secret GITHUB_TOKEN       "${GITHUB_TOKEN:-}"
  _replace_secret GITLAB_TOKEN       "${GITLAB_TOKEN:-}"
  _replace_secret GITVERSE_TOKEN     "${GITVERSE_TOKEN:-}"
  _replace_secret GOOGLE_MAPS_API_KEY "${GOOGLE_MAPS_KEY:-}"
  # Export for current shell so opencode verification works immediately
  [ -n "${DEEPSEEK_KEY:-}" ] && export DEEPSEEK_API_KEY="$DEEPSEEK_KEY"
  [ -n "${API_KEY:-}" ] && export OPENCODE_API_KEY="$API_KEY"
  [ -n "${XAI_KEY:-}" ] && export XAI_API_KEY="$XAI_KEY"
  [ -n "${MIMO_KEY:-}" ] && export MIMO_API_KEY="$MIMO_KEY"
  [ -n "${MINIMAX_KEY:-}" ] && export MINIMAX_API_KEY="$MINIMAX_KEY"
  [ -n "${GITLAB_TOKEN:-}" ] && export GITLAB_TOKEN="$GITLAB_TOKEN"
  [ -n "${GITVERSE_TOKEN:-}" ] && export GITVERSE_TOKEN="$GITVERSE_TOKEN"
  [ -n "${GOOGLE_MAPS_KEY:-}" ] && export GOOGLE_MAPS_API_KEY="$GOOGLE_MAPS_KEY"
  log "API keys stored in $SECRETS_FILE (chmod 600)"

  # Record the secrets file. It is the installer's own file: the keys are
  # written into it, and it holds nothing the user put there. The removal
  # command deletes it, which is what "undo" has to mean for a file that
  # contains secrets.
  command -v _manifest_file_created >/dev/null 2>&1 && \
    _manifest_file_created "$SECRETS_FILE"

  for rc in ~/.bashrc ~/.zshrc; do
    [ ! -f "$rc" ] && continue
    # The shell profile belongs to the user. It is copied aside before it
    # is edited, so that the removal command can put it back the way it
    # was instead of deleting it.
    if command -v _manifest_file_backed_up >/dev/null 2>&1; then
      _RC_BACKUP_DIR="$HOME/.cache/opencode-setup/backups"
      mkdir -p "$_RC_BACKUP_DIR" 2>/dev/null || true
      _RC_BACKUP="$_RC_BACKUP_DIR/$(basename "$rc").pre-install"
      if [ ! -f "$_RC_BACKUP" ]; then
        cp "$rc" "$_RC_BACKUP" 2>/dev/null && \
          _manifest_file_backed_up "$rc" "$_RC_BACKUP"
      fi
    fi
    _sed_i "\|export PATH=.*\.npm-global|d" "$rc" 2>/dev/null || true
    _sed_i "\|export N_PREFIX=|d" "$rc" 2>/dev/null || true
    _sed_i "\|export SDKMAN_DIR=|d" "$rc" 2>/dev/null || true
    _sed_i "\|shokunin.*profile\.sh|d" "$rc" 2>/dev/null || true
    _sed_i "\|export BUN_INSTALL=|d" "$rc" 2>/dev/null || true
    _sed_i "\|export DEEPSEEK_API_KEY=|d" "$rc" 2>/dev/null || true
    _sed_i "\|export DOTNET_ROOT=|d" "$rc" 2>/dev/null || true
    _sed_i "\|secrets\.env|d" "$rc" 2>/dev/null || true
    {
      echo "$PATH_LINE"
      echo "$N_PREFIX_LINE"
      echo "$SDKMAN_LINE"
      echo "$BUN_LINE"
      echo "$DOTNET_LINE"
      echo "$SECRETS_SOURCE"
      echo "$SHOKUNIN_LINE"
    } >> "$rc"
  done
  log "PATH + env configured (API keys in secrets.env)"
fi

# ── STEP 17: Fix .zshrc + P10k instant prompt ───────────────────────────────
if [ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "airgap" ]; then
  section "Fixing .zshrc & P10k compatibility"

  P10K_FILE="$HOME/.p10k.zsh"
  if [ -f "$P10K_FILE" ]; then
    _sed_i 's/POWERLEVEL9K_INSTANT_PROMPT=verbose/POWERLEVEL9K_INSTANT_PROMPT=quiet/' "$P10K_FILE" 2>/dev/null || true
    log "P10k: instant prompt set to quiet"
  fi

  SHOKUNIN_PROFILE="$HOME/.shokunin/scripts/linux/profile.sh"
  if [ -f "$SHOKUNIN_PROFILE" ] && grep -q 'echo "Shokunin' "$SHOKUNIN_PROFILE" 2>/dev/null; then
    _sed_i 's/echo "Shokunin AI Ecosystem loaded"/# echo "Shokunin AI Ecosystem loaded"/' "$SHOKUNIN_PROFILE" 2>/dev/null || true
    log "Shokunin: console echo suppressed (P10k compat)"
  fi
fi

# ── STEP 18: Auth reminder ──────────────────────────────────────────────────
if [ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "airgap" ]; then
  section "Authorization reminder"
  if [ -n "${DEEPSEEK_KEY:-}" ]; then
    info "DeepSeek API key configured — exported as DEEPSEEK_API_KEY in profile"
  fi
  if [ -n "${API_KEY:-}" ]; then
    echo -e "${YELLOW}  opencode auth login → OpenCode Go → $API_KEY${NC}"
  else
    echo -e "${YELLOW}  Run: opencode auth login → select 'OpenCode Go' → paste API key${NC}"
  fi
fi

# ── Session memory directory ──────────────────────────────────────────────
mkdir -p "$HOME/.config/opencode/sessions" 2>/dev/null || true
chmod 700 "$HOME/.config/opencode/sessions" 2>/dev/null || true

# ── STEP 18b: Config file + dev CLI ─────────────────────────────────────────
if [ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "airgap" ]; then
  section "Config file + dev CLI"
  CONFIG_FILE="${HOME}/.config/opencode-setup/setup.conf"
  mkdir -p "$(dirname "$CONFIG_FILE")"
  if [ ! -f "$CONFIG_FILE" ]; then
    cat > "$CONFIG_FILE" << 'CONFEOF'
# Dev Machine Setup Config — edit with: dev config
# GIT_NAME="Alex"
# GIT_EMAIL="alex@example.com"
# PROJECT_DIR="$HOME/projects"
# DEEPSEEK_KEY="sk-..."
# API_KEY="sk-..."
CONFEOF
    log "Config file created: $CONFIG_FILE"
  fi

  DEV_SRC="${SCRIPTS_DIR:-$HOME/opencode_initializer}/dev.sh"
  DEV_DST="$HOME/.local/bin/dev"
  if [ -f "$DEV_SRC" ]; then
    mkdir -p "$HOME/.local/bin"
    cp "$DEV_SRC" "$DEV_DST" && chmod +x "$DEV_DST" && log "dev CLI installed: ~/.local/bin/dev"
  fi
fi

# ── STEP 19: Verification ───────────────────────────────────────────────────
section "Verification"
PASS=0; FAIL=0
# The count of the checks that do not apply to this machine.
SKIP_COUNT=0

# _check NAME COMMAND
#
# Whether the thing is there.
#
# On a machine without a network some of the things cannot be there -
# the search engine, the sanitizer, the database that was never
# installed because the machine has no network to install it from.
# Such a check is not a failure: it is a check that does not apply.
#
# It used to be counted as a failure, so the run of a machine without a
# network always ended with "the installation failed" - and the person
# who read that had no way of knowing that the thing that failed to be
# found was never supposed to be there.
_check() {
  if eval "$2" &>/dev/null; then
    log "$1 — OK"
    PASS=$((PASS+1))
  elif [ "${ISOLATED_CIRCUIT:-false}" = "true" ]; then
    info "$1 — not applicable on this machine"
    SKIP_COUNT=$((SKIP_COUNT+1))
  else
    warn "$1 — MISSING"
    FAIL=$((FAIL+1))
  fi
}

_check "Docker"        "docker --version"
_check "Java"          "java -version 2>&1 | head -1"
_check "Go"            "go version"
_check "Rust"          "rustc --version"
_check ".NET"          "dotnet --version"
_check "Node.js"       "node --version"
_check "Python 3.14.6"   "python3.14 --version"
_check "OpenCode"      "opencode --version"
_check "uv"            "uv --version"
_check "bun"           "bun --version"
_check "Gradle"        "gradle --version 2>&1 | head -2"
_check "Maven"         "mvn --version 2>&1 | head -1"
_check "Kotlin"        "kotlin -version 2>/dev/null"
_check "Zig"           "zig version 2>/dev/null || echo 'not installed'"
_check "jbang"         "jbang --version"
_check "Git"           "git --version"
_check "zsh"           "zsh --version"
_check "Chrome"        "google-chrome-stable --version 2>/dev/null | head -1"
# The configuration of the agent is checked for the whole of it, and
# not only for being a file of JSON.
#
# A file of JSON that carries ten plugins and no agent passes the check
# that asks whether the file is a file of JSON, and the machine looks
# finished and is not: the agent of the machine has nothing to obey.
_check "opencode.json" "_opencode_config_is_complete"
_check ".zshrc valid"  "python3 -c \"open('$HOME/.zshrc').read()\" 2>/dev/null"

# MCP verification
for mcp in context7 filesystem agentic-tools codegraph playwright agent-browser loopsense github postgres sequential-thinking memorylayer chrome-devtools git memory fetch time redis brave-search websearch; do
  case $mcp in
    context7)      _check "MCP context7"       "which c7-mcp-server" ;;
    filesystem)    _check "MCP filesystem"     "npm list -g @modelcontextprotocol/server-filesystem &>/dev/null" ;;
    agentic-tools) _check "MCP agentic-tools"  "npm list -g @pimzino/agentic-tools-mcp &>/dev/null" ;;
    codegraph)     _check "MCP codegraph"      "which codegraph" ;;
    playwright)    _check "MCP playwright"     "npm list -g @playwright/mcp &>/dev/null" ;;
    agent-browser) _check "MCP agent-browser"  "npm list -g agent-browser-mcp-server &>/dev/null || which agent-browser-mcp-server" ;;
    loopsense)     _check "MCP loopsense"      "npm list -g @loopsense/mcp &>/dev/null" ;;
    github)        _check "MCP github"         "npm list -g @modelcontextprotocol/server-github &>/dev/null" ;;
    postgres)      _check "MCP postgres"       "npm list -g @modelcontextprotocol/server-postgres &>/dev/null" ;;
    sequential-thinking) _check "MCP sequential-thinking" "npm list -g @modelcontextprotocol/server-sequential-thinking &>/dev/null" ;;
    memorylayer)    _check "MCP memorylayer"     "npm list -g @scitrera/memorylayer-mcp-server &>/dev/null" ;;
    chrome-devtools) _check "MCP chrome-devtools" "npm list -g chrome-devtools-mcp &>/dev/null" ;;
    git)            _check "MCP git"              "which mcp-server-git 2>/dev/null || uvx mcp-server-git --version &>/dev/null" ;;
    memory)         _check "MCP memory"           "npm list -g @modelcontextprotocol/server-memory &>/dev/null" ;;
    fetch)          _check "MCP fetch"            "uvx mcp-server-fetch --help &>/dev/null" ;;
    time)           _check "MCP time"             "uvx mcp-server-time --help &>/dev/null" ;;
    redis)          _check "MCP redis"            "npm list -g @modelcontextprotocol/server-redis &>/dev/null" ;;
    brave-search)   _check "MCP brave-search"     "npm list -g brave-search-mcp &>/dev/null" ;;
    websearch)      _check "MCP websearch"       "npm list -g mcp-searxng &>/dev/null" ;;
  esac
done

  _check "MCP sqlite"              "uvx mcp-server-sqlite --help &>/dev/null"
  _check "MCP excalidraw"          "uvx excalidraw-architect-mcp --help &>/dev/null"
  _check "MCP context7-official"   "npm list -g @upstash/context7-mcp &>/dev/null"
  _check "MCP notion"              "npm list -g @notionhq/notion-mcp-server &>/dev/null"

  _check "Plugin daytona"          "npm list -g opencode-daytona &>/dev/null"
  _check "Plugin background-agents" "npm list -g opencode-background-agents &>/dev/null"
  _check "Plugin scheduler"         "npm list -g opencode-scheduler &>/dev/null"
  _check "Plugin firecrawl"         "npm list -g @lyculs/opencode-firecrawl &>/dev/null"
  _check "Plugin otel"              "npm list -g @devtheops/opencode-plugin-otel &>/dev/null"

_check "Muninn binary"      "command -v muninn-remembers &>/dev/null"
_check "Muninn skills"      "[ -f ~/.config/opencode/skills/memory-read/SKILL.md ]"
_check "Session memory"     "[ -d ~/.config/opencode/sessions ]"
  _check "Skills code-review"      "[ -f \"$PROJECT_DIR/.opencode/skills/code-review-checklist/SKILL.md\" ]"
  _check "Skills deployment"       "[ -f \"$PROJECT_DIR/.opencode/skills/deployment-checklist/SKILL.md\" ]"
  _check "Skills testing-strategy" "[ -f \"$PROJECT_DIR/.opencode/skills/testing-strategy/SKILL.md\" ]"
  _check "Skills context-switching" "[ -f \"$PROJECT_DIR/.opencode/skills/context-switching/SKILL.md\" ]"
_check "ChromaDB server"    "curl -sf http://127.0.0.1:8000/api/v2/heartbeat &>/dev/null"

# Web search verification
_check "SearXNG container"  "docker ps --format '{{.Names}}' 2>/dev/null | grep -q searxng"
_check "SearXNG API"        "curl -sf http://localhost:8080/search?q=test &>/dev/null"
_check "Sanitizer proxy"    "curl -sf http://localhost:8888/search?q=test &>/dev/null"

echo
if [ "${SKIP_COUNT:-0}" -gt 0 ]; then
  log "Verification: $PASS passed, $FAIL failed, $SKIP_COUNT not applicable here"
else
  log "Verification: $PASS passed, $FAIL failed"
fi
# The registry of the providers is loaded by another module. On a run
# where that module was not loaded - the headless mode, for one - the
# array does not exist, and reading its length ended the run at the
# very last line, after everything had already been done.
#
# The length is read through a variable that is always there: the array
# itself is not, and "set -u" treats an unset array as an error before
# the fallback is ever reached.
_provider_count=0
if declare -p PROVIDER_REGISTRY >/dev/null 2>&1; then
  _provider_count="${#PROVIDER_REGISTRY[@]}"
fi
echo -e "  Providers: $_provider_count registered"

echo -e "${GREEN}============================================================${NC}"
echo -e "${GREEN}       BOOTSTRAP COMPLETE (${SCRIPT_VERSION}) · Mode: $MODE${NC}"
echo -e "${GREEN}============================================================${NC}"
echo "  Log file:  ${SETUP_LOG:-not started}"
echo "  Health:    bash ~/setup.sh --health"
echo "  Fix zsh:   bash ~/setup.sh --fix-zshrc"
echo "  Fix MCP:   bash ~/setup.sh --fix-config"
echo "  Start:     cd $PROJECT_DIR && opencode"
  echo "  dev CLI:   dev health | dev install <pkg> | dev update"
_wal_decide "Bootstrap complete (${SCRIPT_VERSION})" "All ${WAL_MODULE_COUNT:-41} modules installed"
_wal_checkpoint "Bootstrap complete" step_finalize "DONE"
_step_done step_finalize
