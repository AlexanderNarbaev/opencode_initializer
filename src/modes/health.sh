#!/usr/bin/env bash
# src/modes/health.sh — health check mode (128+ checks, 12 sections)
# Sources: src/lib/helpers.sh, src/lib/00-core.sh must be sourced before
set -euo pipefail

# The path of the machine carries the programs of the machine.
#
# The path of the session is not always the path of the machine: the
# diagnostics were run from a shell of a service, and the service does
# not carry the programs of the person. The diagnostics then said that
# the machine has no Rust, no Kotlin and no other tool — and the tools
# were there, in the directories of the machine.
for _machine_dir in \
    "$HOME/.cargo/bin" "$HOME/.local/bin" "$HOME/.npm-global/bin" \
    "$HOME/.bun/bin" "$HOME/.n/bin" "$HOME/go/bin" \
    "$HOME/.opencode/bin" "$HOME/.local/share/uv/python" \
    "/usr/local/go/bin" "/usr/local/cargo/bin"; do
  if [ -d "$_machine_dir" ]; then
    case ":$PATH:" in
      *":$_machine_dir:"*) ;;
      *) PATH="$_machine_dir:$PATH" ;;
    esac
  fi
done
unset _machine_dir
export PATH

echo -e "${GREEN}=== OpenCode Environment Health Check ===${NC}"
PASS=0; FAIL=0
_check() { if eval "$2" &>/dev/null; then echo -e "  ${GREEN}✓${NC} $1"; PASS=$((PASS+1)); else echo -e "  ${RED}✗${NC} $1"; FAIL=$((FAIL+1)); fi; }

# The size of the catalogue of the tools.
#
# The complaint: "adding tools makes the agent slower and worse". The
# schema of every tool is pushed into the context of every request, and
# a large catalogue eats the budget that the conversation needs.
#
# The size is a number and not a yes or a no: the person of the machine
# has to know how large the catalogue is to decide whether to make it
# smaller. The number is measured by the program of the context, and it
# is measured on the configuration of the machine.
_schema_report="$(python3 "$SCRIPT_DIR/scripts/context-budget.py" tools --json 2>/dev/null || true)"
if [ -n "$_schema_report" ]; then
  _schema_bytes="$(printf '%s' "$_schema_report" | python3 -c '
import json, sys
try:
    print(json.load(sys.stdin).get("schema_bytes", 0))
except Exception:
    print(0)
' 2>/dev/null || echo 0)"
  _schema_tools="$(printf '%s' "$_schema_report" | python3 -c '
import json, sys
try:
    print(json.load(sys.stdin).get("tools", 0))
except Exception:
    print(0)
' 2>/dev/null || echo 0)"
  echo -e "  ${CYAN}i${NC} The catalogue of the tools: ${_schema_tools} servers, ${_schema_bytes} bytes of declarations"

  # The catalogue is measured against the bound of the guard.
  #
  # The schema of every tool is pushed into the context of every
  # request, and a catalogue that grows eats the budget that the
  # conversation needs. The bound is in the configuration of the guard,
  # and the diagnostics say when the catalogue has outgrown it.
  _catalogue_warn="$(sed -nE 's/.*"catalogue"[^}]*"warn_bytes"[[:space:]]*:[[:space:]]*([0-9]+).*/\1/p' \
    "$HOME/.config/opencode/context-guard.json" 2>/dev/null | head -1 || true)"
  _catalogue_act="$(sed -nE 's/.*"catalogue"[^}]*"act_bytes"[[:space:]]*:[[:space:]]*([0-9]+).*/\1/p' \
    "$HOME/.config/opencode/context-guard.json" 2>/dev/null | head -1 || true)"
  if [ -n "${_catalogue_act:-}" ] && [ "${_schema_bytes:-0}" -gt "$_catalogue_act" ]; then
    echo -e "  ${RED}✗${NC} The catalogue of the tools is larger than the guard allows (${_schema_bytes} > ${_catalogue_act} bytes) — every request carries it"
  elif [ -n "${_catalogue_warn:-}" ] && [ "${_schema_bytes:-0}" -gt "$_catalogue_warn" ]; then
    echo -e "  ${YELLOW}!${NC} The catalogue of the tools is growing towards the bound of the guard (${_schema_bytes} > ${_catalogue_warn} bytes)"
  fi
else
  echo -e "  ${YELLOW}!${NC} The size of the catalogue of the tools could not be measured"
fi

section "Core CLI"
_check "Docker"         "docker --version"
_check "Java"           "java -version 2>&1 | head -1"
_check "Go"             "go version"
# The compiler of Rust is a link to the manager of the toolchains, and
# the link is there even when no toolchain is installed: the compiler
# says "rustup could not choose a version" and the machine has no
# Rust at all. The check asks whether the compiler runs.
_check "Rust"           "rustc --version"
if command -v rustc &>/dev/null && ! rustc --version &>/dev/null; then
  echo -e "  ${RED}✗${NC} Rust — the compiler is there and does not run: rustup has no toolchain"
  FAIL=$((FAIL + 1))
fi
_check ".NET"           "dotnet --version"
_check "Kotlin"         "kotlin -version 2>&1"
_check "Zig"            "zig version 2>&1"
_check "Node.js"        "node --version"
_check "Python 3.14"    "python3.14 --version"
_check "uv"             "uv --version"
_check "bun"            "bun --version"
_check "OpenCode"       "opencode --version"
_check "Gradle"         "/usr/share/gradle/bin/gradle --version 2>&1 | head -2"
_check "Maven"          "mvn --version 2>&1 | head -1"
_check "jbang"          "jbang --version"
_check "Git"            "git --version"
_check "zsh"            "zsh --version"
_check "Chrome"         "google-chrome-stable --version 2>/dev/null | head -1"
_check "ripgrep"        "rg --version"
_check "fzf"            "fzf --version"
_check "eza"            "eza --version"
_check "bat"            "bat --version"
_check "fd"             "fdfind --version"
_check "lazygit"        "lazygit --version"
_check "zoxide"         "zoxide --version"
_check "topgrade"       "topgrade --version"
_check "abtop"          "abtop --version"
_check "chromedriver"   "chromedriver --version"
_check "bottom"         "btm --version 2>&1 | head -1"
_check "sd"             "sd --version"
_check "typos"          "typos --version"

section "MCP Servers"
# The servers of the machine are the servers of the configuration.
#
# The list was written here by hand, and it asked for the programs of
# every server of the catalogue of the world — and a server that runs
# through "uvx" or "npx" has no program of its own until it is asked
# for. The diagnostics said that the server was not on the machine, and
# the server was on the machine, in the configuration, ready to run.
#
# The servers are read from the configuration of the agent, and each one
# is asked the question that matters: is the program of the server there.
_mcp_ok() { which "$1" &>/dev/null || [ -x "$HOME/.bun/bin/$1" ] || _npm_has "$2"; }

_check_mcp_from_config() {
  local config="$HOME/.config/opencode/opencode.json"
  [ -f "$config" ] || return 0
  local failed=0
  local name program
  while IFS= read -r line; do
    name="${line%%|*}"
    program="${line##*|}"
    [ -n "$name" ] || continue
    if ! command -v "$program" &>/dev/null \
       && [ ! -x "$HOME/.bun/bin/$program" ]; then
      echo -e "  ${RED}\u2717${NC} the MCP server $name has no program: $program"
      failed=$((failed + 1))
    fi
  done < <(python3 -c "
import json
import re
with open('$config', encoding='utf-8') as handle:
    raw = handle.read()
raw = re.sub(r'^\s*//.*$', '', raw, flags=re.M)
try:
    data = json.loads(raw)
except Exception:
    raise SystemExit(0)
for name, server in (data.get('mcp') or {}).items():
    if not isinstance(server, dict):
        continue
    if server.get('enabled') is False:
        continue
    command = server.get('command')
    if isinstance(command, list) and command:
        program = str(command[0])
    elif isinstance(command, str) and command:
        program = command.split()[0]
    else:
        continue
    print(f'{name}|{program}')
" 2>/dev/null)
  return $failed
}

if _check_mcp_from_config; then
  PASS=$((PASS + 1))
else
  FAIL=$((FAIL + 1))
fi
_check "git-mcp"         "_mcp_ok mcp-server-git mcp-server-git"
_check "memory-mcp"      "_mcp_ok mcp-server-memory @modelcontextprotocol/server-memory"
_check "fetch-mcp"       "_mcp_ok mcp-server-fetch mcp-server-fetch"
_check "time-mcp"        "_mcp_ok mcp-server-time mcp-server-time"
_check "sqlite-mcp"       "uvx mcp-server-sqlite --help &>/dev/null"
_check "excalidraw-mcp"    "uvx excalidraw-architect-mcp --help &>/dev/null"
_check "context7-official" "_mcp_ok context7-mcp @upstash/context7-mcp"
_check "notion-mcp"        "_mcp_ok notion-mcp-server @notionhq/notion-mcp-server"
# The list of the packages of the machine is asked for once.
#
# It was asked for every time a plugin was looked for, and the list of
# npm takes most of a second to answer: the health of the machine took
# ten seconds to say that the machine is well.
_GLOBAL_NPM_PACKAGES=""
_global_npm_packages() {
  if [ -z "$_GLOBAL_NPM_PACKAGES" ]; then
    # The listing is a tree: every package is behind a branch
    # character, and the name follows it.
    _GLOBAL_NPM_PACKAGES="$(npm list -g --depth=0 2>/dev/null \
      | sed -E 's/^[^[:alnum:]@]*//' \
      | grep -E '^(@[^/]+/)?[^@[:space:]]+@' \
      | awk '{print $1}' \
      | tr '\n' ' ')"
  fi
  printf '%s' "$_GLOBAL_NPM_PACKAGES"
}

# _npm_has PACKAGE
#
# Is the package of the global installation of npm?
_npm_has() {
  case " $(_global_npm_packages) " in
    *" $1 "*) return 0 ;;
    *" $1@"*) return 0 ;;
  esac
  return 1
}

# The plugins that the machine has are the plugins of the registry of
# the project - the ones that load on the version of the agent that is
# installed.
#
# The list of the plugins used to be written here by hand, and half of
# it was of the first version of the agent: the plugins of the first
# version do not load on the second one, so the diagnostics asked for
# plugins that can never be there, and every one of them was a failure
# that said nothing about the machine.
#
# The list of the plugins is read from the registry of the plugins, and
# the registry says which of them load on the version of the agent.
_check_plugins_from_registry() {
  local registry="$SCRIPT_DIR/src/data/plugins.json"
  [ -f "$registry" ] || return 0
  local failed=0
  local name
  while IFS= read -r name; do
    [ -n "$name" ] || continue
    if ! _npm_has "$name" && [ ! -x "$HOME/.bun/bin/$name" ]; then
      echo -e "  ${RED}\u2717${NC} plugin $name is not on the machine"
      failed=$((failed + 1))
    fi
  done < <(python3 -c "
import json
with open('$registry', encoding='utf-8') as handle:
    data = json.load(handle)
for entry in data.get('plugins') or []:
    if entry.get('channel') == 'v2' and entry.get('name'):
        print(entry['name'])
" 2>/dev/null)
  return $failed
}

if _check_plugins_from_registry; then
  PASS=$((PASS + 1))
else
  FAIL=$((FAIL + 1))
fi

# The caches that are cold.
#
# A cold cache is not slow because the work is heavy. It is slow
# because the work is done at the moment the person needs the result.
# The installation warms the caches it can, and this section says what
# is still cold - so the first use of the tool is a known wait and not
# a surprise.
section "Cold caches"
_cold_mcp=0
for _pkg in mcp-server-git mcp-server-time mcp-server-fetch; do
  if ! command -v "$_pkg" >/dev/null 2>&1 && ! ls "$HOME/.bun/bin/$_pkg" >/dev/null 2>&1; then
    _cold_mcp=$((_cold_mcp + 1))
  fi
done
if [ "$_cold_mcp" -gt 0 ]; then
  _check "mcp-cache-warm" "false"
  echo -e "  ${YELLOW}!${NC} $_cold_mcp MCP server package(s) are cold — the first start will download them."
else
  _check "mcp-cache-warm" "true"
fi

# The plugins of the agent, and whether each of them is loaded once.
#
# OpenCode loads a plugin from its cache as well as from the global
# installation, and the cache held the archives of the newest version
# and of the version that is named - two copies of the same plugin. The
# agent ran both, and the list of the plugins showed each of them
# twice.
_duplicate_plugins=0
_loaded_plugins=0
if command -v opencode >/dev/null 2>&1; then
  _plugin_names="$(timeout 20 opencode plugin list 2>/dev/null | tail -n +2 | awk '{print $1}')"
  _duplicate_plugins="$(printf '%s\n' "$_plugin_names" | sed '/^$/d' | sort | uniq -d | wc -l | tr -d ' ')"
  _loaded_plugins="$(printf '%s\n' "$_plugin_names" | sed '/^$/d' | wc -l | tr -d ' ')"
fi
if [ "$_duplicate_plugins" -gt 0 ]; then
  _check "plugin-load-once" "false"
  echo -e "  ${YELLOW}!${NC} $_duplicate_plugins plugin(s) are loaded twice — the cache holds a second copy"
  echo -e "      ${GRAY}Fix: bash setup.sh --fix-config${NC}"
elif [ "$_loaded_plugins" -eq 0 ] && command -v opencode >/dev/null 2>&1; then
  # The list is empty.
  #
  # The list of the plugins is empty before the agent has run once: the
  # agent reads the plugins out of its cache, and the cache is filled
  # when the agent runs. An empty list means that the agent has not run
  # yet - and it does not mean that the machine is well.
  _check "plugin-load-once" "false"
  echo -e "  ${YELLOW}!${NC} No plugin is loaded — the agent has not run yet, or the cache is empty"
  echo -e "      ${GRAY}The agent loads the plugins when it runs: opencode run 'hello'${NC}"
else
  _check "plugin-load-once" "true"
fi

if [ ! -d "$HOME/.cache/opencode/packages" ] || [ -z "$(ls -A "$HOME/.cache/opencode/packages" 2>/dev/null)" ]; then
  _check "plugin-cache-warm" "false"
  echo -e "  ${YELLOW}!${NC} The packages of the plugins are cold — the first start will download them."
else
  _check "plugin-cache-warm" "true"
fi

if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
  _cold_images=0
  while IFS= read -r _image; do
    [ -n "$_image" ] || continue
    docker image inspect "$_image" >/dev/null 2>&1 || _cold_images=$((_cold_images + 1))
  done < <(grep -oE '^\s*image:\s*\S+' "$SCRIPT_DIR/../deploy/agentic-stack/docker-compose.yml" 2>/dev/null \
    | sed 's/^\s*image:\s*//' | sort -u)
  if [ "$_cold_images" -gt 0 ]; then
    _check "docker-cache-warm" "false"
    echo -e "  ${YELLOW}!${NC} $_cold_images Docker image(s) are cold — the first start will pull them."
  else
    _check "docker-cache-warm" "true"
  fi
fi

section "LSP Servers"
_check "gopls"          "which gopls 2>/dev/null || [ -x \"$HOME/go/bin/gopls\" ]"
_check "rust-analyzer"  "which rust-analyzer"
_check "tsserver"       "which typescript-language-server"
_check "pyright"        "which pyright-langserver"
_check "bash-lsp"       "which bash-language-server"
_check "dockerfile-lsp" "which docker-langserver"
_check "css-lsp"        "which vscode-css-language-server"
_check "html-lsp"       "which vscode-html-language-server"
_check "json-lsp"       "which vscode-json-language-server"

section "Services"
_check "Muninn skills"      "[ -f ~/.config/opencode/skills/memory-read/SKILL.md ]"
# Per-project skills (code-review-checklist etc.) are scaffolded by 17-project.sh
# into each new project; global curated skills live in ~/.config/opencode/skills.
_check "Skill: disruptor write-spec"  "[ -f ~/.config/opencode/skills/smixs/disruptor-skills/skills/write-spec/SKILL.md ]"
_check "Skill: superpowers"           "[ -d ~/.config/opencode/skills/superpowers ]"
_check "Skill: symbol-search"         "[ -f ~/.config/opencode/skills/symbol-search/SKILL.md ]"
_check "Skill: humanizer-ru"          "[ -f ~/.config/opencode/skills/humanizer-ru/SKILL.md ]"

section "Config"
_check "opencode.json"      "[ -f ~/.config/opencode/opencode.json ]"
_check "auto-skills-config" "[ -f \"${XDG_CONFIG_HOME:-$HOME/.config}/opencode/auto-skills/config.json\" ]"
  _check "MCPs registered"    "python3 -c \"import json; c=json.loads(''.join(l for l in open('$HOME/.config/opencode/opencode.json') if not l.lstrip().startswith('//'))); mm=c.get('mcp',{}); ms=(mm.get('servers',mm) if isinstance(mm,dict) else mm); m=len(ms); exit(0 if m>2 else 1)\" 2>/dev/null"
  _check "Providers configured" "python3 -c \"import json; c=json.loads(''.join(l for l in open('$HOME/.config/opencode/opencode.json') if not l.lstrip().startswith('//'))); p=len(c.get('provider',{}) or c.get('providers',{})); exit(0 if p>=2 else 1)\" 2>/dev/null"
# The project directory is derived, not hardcoded: a check that names one
# machine's path is a check that fails on every other machine.
_check "AGENTS.md"          "[ -f \"$SCRIPT_DIR/AGENTS.md\" ]"
_check "GLOBAL_WAL"           "[ -f \"$SCRIPT_DIR/wal/state.yaml\" ]"
_check "No stale scout"     "[ ! -f \"${PROJECT_DIR:-$HOME/Projects}/.opencode/agents/scout.md\" ] && [ ! -f \"$HOME/.config/opencode/agents/scout.md\" ]"

section "Multimodal & ONNX"
_check "whisper.cpp"      "whisper-cli --help 2>/dev/null"
_check "stable-diffusion" "sd --help 2>/dev/null"
_check "llava (vision)"   "ollama list 2>/dev/null | grep -q llava"
_check "qwen3:0.6b"       "ollama list 2>/dev/null | grep -q qwen3:0.6b"
_check "qwen3:14b"        "ollama list 2>/dev/null | grep -q qwen3:14b"
_check "mxbai-embed"      "ollama list 2>/dev/null | grep -q mxbai-embed"
_check "ONNX Runtime"     "python3 -c \"import onnxruntime\" 2>/dev/null"

section "Interaction Modes"
_check "oc-tui wrapper"  "[ -x ~/.local/bin/oc-tui ]"
_check "oc-json wrapper" "[ -x ~/.local/bin/oc-json ]"
_check "oc-sdk wrapper"  "[ -x ~/.local/bin/oc-sdk ] || [ -x ~/.local/bin/oc-sdk.py ]"
_check "oc-rpc wrapper"  "[ -x ~/.local/bin/oc-rpc ]"
_check "dialog (TUI)"    "command -v dialog &>/dev/null || command -v whiptail &>/dev/null"
_check "socat (RPC)"     "command -v socat &>/dev/null || command -v nc &>/dev/null"

if [ "$(uname -s)" = "Darwin" ]; then
section "Services (launchd / ports)"
_check "chromadb"           "launchctl print gui/\$(id -u)/com.opencode.chromadb &>/dev/null || lsof -nP -iTCP:8000 -sTCP:LISTEN &>/dev/null"
_check "ollama"             "pgrep -f '[o]llama' &>/dev/null || lsof -nP -iTCP:11434 -sTCP:LISTEN &>/dev/null"
_check "open-webui"         "docker ps --format '{{.Names}}' 2>/dev/null | grep -q open-webui || lsof -nP -iTCP:3000 -sTCP:LISTEN &>/dev/null"
_check "docker (Desktop)"   "docker info &>/dev/null"
_check "deepseek-harness"   "launchctl print gui/\$(id -u)/com.opencode.deepseek-harness &>/dev/null"
else
section "Systemd Services"
_check "chromadb.service"   "systemctl --user is-active chromadb.service &>/dev/null"
_check "ollama (snap)"      "snap services ollama 2>/dev/null | grep -q active || systemctl --user is-active ollama.service &>/dev/null"
_check "open-webui (docker)" "docker ps --format '{{.Names}}' 2>/dev/null | grep -q open-webui || systemctl --user is-active open-webui.service &>/dev/null"
_check "opencode-update.timer" "systemctl --user is-active opencode-update.timer &>/dev/null"
_check "docker.service"     "systemctl is-active docker &>/dev/null"
_check "search-sanitizer.service" "systemctl --user is-active search-sanitizer.service &>/dev/null"
fi

section "Infrastructure & Platform"
_check "cockpit binary"      "[ -x ~/.local/bin/cockpit ]"
# Isolated Circuit is opt-in (setup.sh --airgap / dev isolated on) — report, don't fail
if grep -q 'ISOLATED_CIRCUIT=true' ~/.config/opencode-setup/setup.conf 2>/dev/null; then
  _check "Isolated Circuit"  "true"
else
  echo -e "  ${BLUE:-}- Isolated Circuit (off — optional, enable: dev isolated on)"
fi
_check "Services config"     "[ -f ~/.config/opencode-setup/setup.conf ]"
if [ "$(uname -s)" = "Darwin" ]; then
  _check "GUI service"         "launchctl print gui/\$(id -u)/com.opencode.opencode-gui &>/dev/null || lsof -nP -iTCP:4200 -sTCP:LISTEN &>/dev/null"
else
  _check "GUI service"         "systemctl --user is-active opencode-gui.service &>/dev/null"
fi
_check "plugins.json registry" "[ -f ~/.config/opencode/plugins.json ]"
_check "Infra compose"        "[ -f ~/.config/opencode/infra.yml ]"
_check "Grafana container"    "docker ps --format '{{.Names}}' 2>/dev/null | grep -q grafana"
_check "Model router"        "[ -f ~/.config/opencode/model-router/recommend.sh ]"
_check "Embed proxy"         "[ -x ~/.local/bin/embed-proxy ]"
_check "Provider check script" "[ -x ~/opencode_initializer/scripts/provider-check.sh ]"
_check "context-budget-tool" "python3 -m py_compile \"$SCRIPT_DIR/scripts/context-budget.py\""

section "Web Search (SearXNG)"
_check "SearXNG container"  "docker ps --format '{{.Names}}' 2>/dev/null | grep -q searxng"
_check "SearXNG API"        "curl -sf http://localhost:8080/search?q=test &>/dev/null"
_check "Sanitizer proxy"    "curl -sf http://localhost:8888/search?q=test &>/dev/null"
_check "websearch MCP"      "_mcp_ok mcp-searxng mcp-searxng"

section "Memory Chain"
_check "ChromaDB heartbeat"  "curl -sf http://127.0.0.1:8000/api/v2/heartbeat &>/dev/null"
_check "ONNX model cached"   "[ -f ~/.cache/chroma/onnx_models/all-MiniLM-L6-v2/onnx/model.onnx ]"
_check "MemoryLayer MCP bin" "[ -x ~/.bun/bin/memorylayer-mcp ]"
_check "Muninn memory-read"  "[ -f ~/.config/opencode/skills/memory-read/SKILL.md ]"
_check "Muninn memory-write" "[ -f ~/.config/opencode/skills/memory-write/SKILL.md ]"
_check "Session dir"           "[ -d ~/.config/opencode/sessions ]"
_check "Session writable"      "[ -w ~/.config/opencode/sessions ]"
_check "CodeGraph index"       "[ -f .codegraph/codegraph.db ]"

section "MCP Binaries (~/.bun/bin/)"
MCP_COUNT=$(find ~/.bun/bin/ -maxdepth 1 \( -type f -o -type l \) 2>/dev/null | grep -v -E '/(bun|bunx)$' | wc -l || true)
echo -e "  ${GREEN}✓${NC} $MCP_COUNT MCP binaries installed"

echo; log "Health: $PASS passed, $FAIL failed"

# ── The repairs ───────────────────────────────────────────────────────────
# A diagnostic that only reports leaves the reader with the problem and
# none of the solution. When the run was asked to fix, the things that can
# be fixed safely are fixed and the report says so.
#
# The repairs never install or remove software: the installer knows the
# order the pieces have to go in, and a repair that downloaded a toolchain
# would be an install with extra steps.
if [ "${HEALTH_FIX:-false}" = "true" ]; then
  source "$SCRIPT_DIR/src/lib/63-doctor-fix.sh"
  _doctor_fix_all
  _doctor_fix_summary || true
fi

exit 0
