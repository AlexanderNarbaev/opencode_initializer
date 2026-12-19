#!/usr/bin/env bash
# lib/12-mcp-lsp.sh — MCP servers + LSP servers (STEP 13)
# Requires: MCP_PACKAGES, _npm_install, _retry
set -euo pipefail

# The clearing of the cache of the plugins is a function of its own
# file, because the module of the configuration of the agent needs it
# too - and the modules run in a subshell.
# shellcheck source=src/lib/12a-plugin-cache.sh
if [ -f "$SCRIPT_DIR/src/lib/12a-plugin-cache.sh" ]; then
  # shellcheck disable=SC1091
  source "$SCRIPT_DIR/src/lib/12a-plugin-cache.sh" 2>/dev/null || true
fi

if ([ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "update" ] || [ "$MODE" = "airgap" ] || [ "${CI_MODE:-false}" = "true" ]) && _gate "INTERACTIVE_DO_MCP"; then
  section "MCP servers & plugins"
  set +e # tolerate individual component failures

  _mcp() { _npm_install "$1" "$2"; }

  # On a machine without a network the MCP servers are not installed
  # from npm.
  #
  # npm asks the registry for the dependencies of a package, and the
  # registry is not there: the install waits for a timeout that never
  # comes, and the installation of the servers alone took half an hour
  # to fail on the first of them.
  #
  # The servers that work without a network are the local ones - the
  # ones that are launched through uvx or bun - and they need no
  # installation at all.
  if [ "${ISOLATED_CIRCUIT:-false}" = "true" ]; then
    info "MCP servers: the local ones are used, the ones from npm need a network."
  elif [ "${CI_MODE:-false}" = "true" ]; then
    # The mode of the runner of a pipeline installs the servers that
    # matter, and not all of them.
    #
    # It installed every server of the registry, and every one of them
    # is a package that npm installs: a runner with a slow answer to
    # the registry spent minutes on servers that the pipeline does not
    # use. The mode says what it installs - the essential ones.
    for name in "${CI_ESSENTIAL_MCP_NAMES[@]}"; do
      _mcp "$(_mcp_lookup "$name")" "$name" || true
    done
  else
    for name in "${MCP_NAMES[@]}"; do
      _mcp "$(_mcp_lookup "$name")" "$name" || true
    done
  fi

  # The server of the memory of the vectors.
  #
  # The configuration of the agent names the server, and the machine asks
  # it. A configuration that names a program that is not there is a
  # configuration that promises something the machine cannot keep — and
  # this one was named and was installed only in the mode that installs
  # the whole stack of the agent.
  if command -v uv &>/dev/null; then
    uv tool install mcp-server-qdrant >/dev/null 2>&1 \
      && log "MCP qdrant (uv)" \
      || warn "MCP qdrant: the server of the memory of the vectors is not there"
  elif command -v pipx &>/dev/null; then
    pipx install mcp-server-qdrant >/dev/null 2>&1 \
      && log "MCP qdrant (pipx)" \
      || warn "MCP qdrant: the server of the memory of the vectors is not there"
  else
    warn "MCP qdrant: neither uv nor pipx is here — the server is not installed"
  fi

  # The server of the tools that talks to GitHub.
  #
  # The server is a program of GitHub, not a package of the registry of
  # npm: it is fetched by the archive of its release and checked against
  # the sum of that archive. The version and the sum are named in the
  # registry of the tools of the project.
  #
  # The configuration of the agent points at this server, and the
  # configuration is written whether the server is there or not — so
  # without this step the machine has a configuration that names a
  # program that does not exist.
  if command -v curl &>/dev/null; then
    bash "$SCRIPT_DIR/scripts/install-github-mcp-server.sh" 2>&1 | tail -2 || true
  fi

  # Open-Orchestra — multi-agent orchestrator (bun cold-start preferred)
  command -v bun &>/dev/null && _timeout "${BUN_INSTALL_TIMEOUT:-120}" bun install -g open-orchestra@latest 2>/dev/null && log "Tool: open-orchestra (bun)" || {
    _npm_install "open-orchestra" "open-orchestra" || true
  }

  # Python MCP servers (uvx/pipx — NOT npm canaries!)
  # Git MCP (Python, via uvx or pipx)
  if command -v uvx &>/dev/null; then
    uvx mcp-server-git --version 2>/dev/null && log "MCP git (uvx)" || pipx install mcp-server-git 2>/dev/null && log "MCP git (pipx)" || warn "MCP git: install failed"
  elif command -v pipx &>/dev/null; then
    pipx install mcp-server-git 2>/dev/null && log "MCP git (pipx)" || warn "MCP git: pipx install failed"
  fi

  # Fetch MCP (Python, via uvx or pipx)
  if command -v uvx &>/dev/null; then
    uvx mcp-server-fetch --help 2>/dev/null && log "MCP fetch (uvx)" || pipx install mcp-server-fetch 2>/dev/null && log "MCP fetch (pipx)" || warn "MCP fetch: install failed"
  elif command -v pipx &>/dev/null; then
    pipx install mcp-server-fetch 2>/dev/null && log "MCP fetch (pipx)" || warn "MCP fetch: pipx install failed"
  fi

  # Time MCP (Python, via uvx or pipx)
  if command -v uvx &>/dev/null; then
    uvx mcp-server-time --help 2>/dev/null && log "MCP time (uvx)" || pipx install mcp-server-time 2>/dev/null && log "MCP time (pipx)" || warn "MCP time: install failed"
  elif command -v pipx &>/dev/null; then
    pipx install mcp-server-time 2>/dev/null && log "MCP time (pipx)" || warn "MCP time: pipx install failed"
  fi

  # SQLite MCP (Python, via uvx)
  if command -v uvx &>/dev/null; then
    uvx mcp-server-sqlite --help 2>/dev/null && log "MCP sqlite (uvx)" || pipx install mcp-server-sqlite 2>/dev/null && log "MCP sqlite (pipx)" || warn "MCP sqlite: install failed"
  fi

  # Excalidraw MCP — diagram generation (Python, via uvx)
  if command -v uvx &>/dev/null; then
    uvx excalidraw-architect-mcp --help 2>/dev/null && log "MCP excalidraw (uvx)" || pipx install excalidraw-architect-mcp 2>/dev/null && log "MCP excalidraw (pipx)" || warn "MCP excalidraw: install failed"
  fi

  # Muninn via pipx (skills only, not an MCP server)
  if ! command -v muninn-remembers &>/dev/null; then
    _retry 3 "Muninn pipx install" pipx install muninn-remembers 2>/dev/null && log "Muninn installed" || warn "Muninn: install failed"
  else
    log "Muninn $(muninn-remembers --version 2>/dev/null || echo 'installed')"
  fi
  if command -v muninn-remembers &>/dev/null; then
    muninn-remembers install opencode 2>/dev/null && log "Muninn: opencode skills" || warn "Muninn: skills install failed"
  fi

  # ChromaDB (vector database for muninn memory)
  if ! command -v chroma &>/dev/null; then
    _retry 3 "ChromaDB pipx install" pipx install chromadb 2>/dev/null || true
  fi
  # Fix chroma symlink
  CHROMA_PIPX="$(pipx list 2>/dev/null | grep chromadb | head -1 | awk '{print $NF}')"
  if [ -n "$CHROMA_PIPX" ] && [ ! -L "$HOME/.local/bin/chroma" ]; then
    ln -sf "$HOME/.local/share/pipx/venvs/chromadb/bin/chroma" "$HOME/.local/bin/chroma" 2>/dev/null || true
  fi
  # Pre-download ONNX model for ChromaDB (needed for offline embedding)
  ONNX_DIR="$HOME/.cache/chroma/onnx_models/all-MiniLM-L6-v2"
  ONNX_FILE="$ONNX_DIR/onnx/model.onnx"
  if [ ! -f "$ONNX_FILE" ]; then
    mkdir -p "$ONNX_DIR"
    if [ ! -f "$ONNX_DIR/onnx.tar.gz" ]; then
      log "ChromaDB: downloading ONNX model (79MB)..."
      _curl "https://chroma-onnx-models.s3.amazonaws.com/all-MiniLM-L6-v2/onnx.tar.gz" "$ONNX_DIR/onnx.tar.gz" 2>&1 | tail -1
    fi
    if [ -f "$ONNX_DIR/onnx.tar.gz" ]; then
      tar -xzf "$ONNX_DIR/onnx.tar.gz" -C "$ONNX_DIR" && log "ChromaDB: ONNX model extracted" || warn "ChromaDB: model extract failed"
    fi
  else
    log "ChromaDB: ONNX model already cached"
  fi

  command -v ollama &>/dev/null && ollama pull mxbai-embed-large 2>/dev/null || true

  # Plugins.
  #
  # The list comes from the registry of the project, and the registry
  # says which of them load on the version of OpenCode that is
  # installed. The list used to be written here, and it named the
  # plugins of the first version - nine of them do not load on the
  # second one, and each of them is an error in the log of the agent
  # and nothing else.
  section "Plugins"
  _plugin_registry="$SCRIPT_DIR/src/data/plugins.json"
  if [ -f "$_plugin_registry" ]; then
    _plugin_list="$(python3 - "$_plugin_registry" <<'PYPLUGINS' 2>/dev/null || true
import json, sys
try:
    with open(sys.argv[1]) as handle:
        data = json.load(handle)
except Exception:
    sys.exit(0)
items = data if isinstance(data, list) else data.get("plugins", [])
for item in items:
    if not isinstance(item, dict):
        continue
    if str(item.get("channel")) != "v2":
        continue
    name = item.get("name") or ""
    if name:
        print(name)
PYPLUGINS
)"
    if [ -n "$_plugin_list" ]; then
      while IFS= read -r _plugin_name; do
        [ -n "$_plugin_name" ] || continue

        if _npm_install_global "${_plugin_name}@latest" 2>/dev/null; then
          log "Plugin: $_plugin_name"
        else
          warn "Plugin FAILED: $_plugin_name"
        fi
      done <<< "$_plugin_list"

      # The cache of the plugins of OpenCode is cleared of the versions
      # that are not the ones that are installed.
      #
      # OpenCode installs the plugins of its configuration into a cache
      # of its own, and it loads the plugin from that cache as well as
      # from the global installation. A cache that holds an older
      # version loads the older version too - and the agent ran two
      # copies of the same plugin, one of them from a version that was
      # replaced weeks ago.
      #
      # The cache keeps what the machine has and nothing else.
      _prune_plugin_cache
    else
      warn "The registry of the plugins named none that load on this version of OpenCode."
    fi
  else
    warn "The registry of the plugins is not there — no plugin is installed."
  fi


  # Context7 official MCP (replaces community c7-mcp-server)
  _npm_install_global @upstash/context7-mcp@latest 2>/dev/null && log "MCP: context7-official" || {
    warn "MCP FAILED: context7-official"
    true
  }

  # Notion MCP (optional, requires API key)
  _npm_install_global @notionhq/notion-mcp-server@latest 2>/dev/null && log "MCP: notion" || {
    warn "MCP FAILED: notion"
    true
  }

  # LSP servers (language intelligence — installed, detected later by Python gen)
  section "LSP servers"
  _npm_install_global typescript-language-server typescript pyright yaml-language-server @taplo/cli bash-language-server dockerfile-language-server-nodejs vscode-langservers-extracted vscode-json-languageserver 2>/dev/null || true

  # marksman — Markdown LSP
  MARKSAN_VER="2026-05-23"
  MARKSAN_ARCH="x64"
  [ "$(uname -m)" = "aarch64" ] && MARKSAN_ARCH="arm64"
  MARKSAN_URL="https://github.com/artempyanykh/marksman/releases/download/${MARKSAN_VER}/marksman-linux-${MARKSAN_ARCH}"
  _curl "$MARKSAN_URL" "$HOME/.local/bin/marksman" && chmod +x "$HOME/.local/bin/marksman" && log "marksman ${MARKSAN_VER}" || warn "marksman failed"

  # lua-language-server — Lua LSP
  LUA_LS_VER="3.18.0"
  LUA_LS_ARCH="x64"
  [ "$(uname -m)" = "aarch64" ] && LUA_LS_ARCH="arm64"
  LUA_LS_URL="https://github.com/LuaLS/lua-language-server/releases/download/${LUA_LS_VER}/lua-language-server-${LUA_LS_VER}-linux-${LUA_LS_ARCH}.tar.gz"
  LUA_LS_TMP=$(mktemp -d /tmp/lua-ls.XXXXXX)
  _curl "$LUA_LS_URL" "$LUA_LS_TMP/lua-ls.tar.gz" && tar xzf "$LUA_LS_TMP/lua-ls.tar.gz" -C "$HOME/.local/bin" && log "lua-language-server ${LUA_LS_VER}" || warn "lua-language-server failed"
  rm -rf "$LUA_LS_TMP"

  # zls — Zig Language Server
  ZLS_VER="0.16.0"
  ZLS_ARCH="x86_64"
  [ "$(uname -m)" = "aarch64" ] && ZLS_ARCH="aarch64"
  ZLS_URL="https://github.com/zigtools/zls/releases/download/${ZLS_VER}/zls-${ZLS_ARCH}-linux.tar.gz"
  ZLS_TMP=$(mktemp -d /tmp/zls.XXXXXX)
  _curl "$ZLS_URL" "$ZLS_TMP/zls.tar.gz" && tar xzf "$ZLS_TMP/zls.tar.gz" -C "$ZLS_TMP" && cp "$ZLS_TMP/zls" "$HOME/.local/bin/zls" && chmod +x "$HOME/.local/bin/zls" && log "zls ${ZLS_VER}" || warn "zls failed"
  rm -rf "$ZLS_TMP"

  # The version of the language server is named by the registry of the
  # tools of the project: the program that reads the tree of the
  # project must not fetch a moving version.
  _gopls_version="$(sed -nE '/"gopls"[[:space:]]*:/,/}/ s/.*"version"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' \
    "$SCRIPT_DIR/src/data/tool-versions.json" 2>/dev/null | head -1)" || true
  # The version is in the registry and nowhere else: a version that is
  # written in the code as well is a version that drifts.
  if [ -z "$_gopls_version" ]; then
    echo "the registry of the tools does not carry the version of gopls" >&2
    exit 1
  fi
  command -v go &>/dev/null && _timeout 60 go install "golang.org/x/tools/gopls@${_gopls_version}" 2>/dev/null || true
  command -v rustup &>/dev/null && _timeout 60 rustup component add rust-analyzer 2>/dev/null || true
  command -v dotnet &>/dev/null && _timeout 60 dotnet tool install -g csharp-ls 2>/dev/null || true
  command -v dotnet &>/dev/null && _timeout 10 dotnet tool list -g 2>/dev/null || true
  log "LSP servers staged (installed if toolchains present)"
  set -e # restore strict mode

  # ── Post-install verification ─────────────────────────────────────────────
  info "Verifying MCP servers..."
  _mcp_ok=0
  _mcp_miss=0
  _lsp_ok=0
  _lsp_miss=0
  for mcp_name in "${MCP_NAMES[@]}"; do
    mcp_bin="$(_mcp_lookup "$mcp_name")"
    if [ -x "$HOME/.bun/bin/$mcp_bin" ] || which "$mcp_bin" &>/dev/null || which "$mcp_name" &>/dev/null; then
      _mcp_ok=$((_mcp_ok + 1))
      # Quick version/help check for healthy installs
      if [ -x "$HOME/.bun/bin/$mcp_bin" ]; then
        "$HOME/.bun/bin/$mcp_bin" --version &>/dev/null || "$HOME/.bun/bin/$mcp_bin" --help &>/dev/null || true
      fi
    else
      _mcp_miss=$((_mcp_miss + 1))
      warn "MCP not found: $mcp_name"
    fi
  done
  info "Verifying LSP servers..."
  for lsp in gopls rust-analyzer typescript-language-server pyright-langserver yaml-language-server marksman taplo bash-language-server docker-langserver; do
    if command -v "$lsp" &>/dev/null; then
      _lsp_ok=$((_lsp_ok + 1))
    else
      _lsp_miss=$((_lsp_miss + 1))
      warn "LSP not found: $lsp"
    fi
  done
  log "MCP: ${_mcp_ok} installed, ${_mcp_miss} missing | LSP: ${_lsp_ok} installed, ${_lsp_miss} missing"

  _step_done step_mcp

  # Global mirror configs for pip, Go (only if not already configured)
  if [ ! -f "$HOME/.config/pip/pip.conf" ]; then
    mkdir -p "$HOME/.config/pip"
    cat >"$HOME/.config/pip/pip.conf" 2>/dev/null <<EOF
[global]
index-url = $PYPI_MIRROR
trusted-host = $(echo "$PYPI_MIRROR" | sed 's|https://||;s|/.*||')
EOF
  fi
  if command -v go &>/dev/null && ! go env GOPROXY 2>/dev/null | grep -q "$GOPROXY"; then
    go env -w GOPROXY="${GOPROXY:-https://goproxy.io,direct}" 2>/dev/null || true
  fi
fi


