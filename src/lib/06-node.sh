#!/usr/bin/env bash
# lib/06-node.sh — Node.js 24 via n (STEP 5)
set -euo pipefail

if ([ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "update" ] || [ "$MODE" = "airgap" ] || [ "${CI_MODE:-false}" = "true" ]) && _gate "INTERACTIVE_DO_NODE"; then
  section "Node.js 24"

  # The manager that already has the Node is named.
  #
  # The project installs the Node into the home of the machine, and the
  # machine may already have another manager for the same tool. The
  # two do not fight - the one that comes first in the PATH wins - but
  # the result of the install then depends on the order of the PATH,
  # and the user cannot reproduce it on another machine.
  _node_owner="$(_tool_owner node 2>/dev/null || echo none)"
  if _tool_owner_conflict node "$_node_owner"; then
    warn "The Node of this machine is managed by $_node_owner — the project installs its own into $HOME/.n"
    warn "The one that wins is the one that comes first in the PATH. Remove the other to have the same result on every machine."
  fi

  N_PREFIX="${N_PREFIX:-$HOME/.n}"
  mkdir -p "$N_PREFIX" ~/.npm-global

  # The archive of the Node is fetched directly when the machine has no
  # npm.
  #
  # The program "n" — the one that puts the Node on the machine — is a
  # package of npm, and npm is a program of Node: the machine that has
  # no Node has no npm, and the machine that has no npm could not put
  # the Node on itself. The step of the Node said that it was done, and
  # the machine had no Node.
  #
  # The archive of the Node is fetched from the place of the Node, and
  # it is checked against the sum that the place of the Node publishes.
  if ! command -v npm >/dev/null 2>&1; then
    # The version is read without Python.
    #
    # The Node is put on the machine before the Python — the Python is
    # one of the things the installer installs, and the Node is one of
    # the things the installer needs — so the machine that has neither
    # has no Python to read the registry with. The registry is a file of
    # JSON, and the version of the Node is one line of it.
    _node_version="$(sed -nE '/"node"[[:space:]]*:/,/}/ s/.*"version"[[:space:]]*:[[:space:]]*"([0-9.]+)".*/\1/p' \
      "$SCRIPT_DIR/src/data/tool-versions.json" 2>/dev/null | head -1)" || true

    if [ -n "$_node_version" ]; then
      # The name of the archive is the system and the machine: the
      # archive of the Node is named "node-vVERSION-SYSTEM-MACHINE".
      #
      # The machine was named with the system in it as well, and the
      # archive was called "linux-linux-x64" — a name that the place of
      # the Node does not know, and the archive was never fetched.
      _node_arch="x64"
      case "$(uname -m)" in
        arm64|aarch64) _node_arch="arm64" ;;
      esac
      _node_os="linux"
      case "$(uname -s)" in
        Darwin) _node_os="darwin" ;;
      esac
      _node_tarball="node-v${_node_version}-${_node_os}-${_node_arch}.tar.gz"
      _node_base="https://nodejs.org/dist/v${_node_version}"

      mkdir -p "$HOME/.cache/opencode-setup" 2>/dev/null || true

      if _curl "${_node_base}/${_node_tarball}" "$HOME/.cache/opencode-setup/${_node_tarball}" 2>/dev/null; then
        # The sum is fetched from the place of the Node and it is checked
        # against the archive that was fetched.
        if _curl "${_node_base}/SHASUMS256.txt" "$HOME/.cache/opencode-setup/node-SHASUMS256.txt" 2>/dev/null; then
          # The sum of the archive is looked up by the name of the
          # archive, and the name is the last word of the line of the
          # sums — the path of the place that published it is written
          # before it.
          _node_sum="$(awk -v want="$_node_tarball" '$NF == want { print $1; exit }' \
            "$HOME/.cache/opencode-setup/node-SHASUMS256.txt" 2>/dev/null)"
          # The sum is checked against a file of sums.
          #
          # The program of the sums reads a file of sums and not the
          # standard input — the check of the strict mode is the check
          # of the lines of the file, and a line that comes from the
          # standard input is not a line of the file.
          _node_sums_file="$(mktemp "${TMPDIR:-/tmp}/opencode-node-sums.XXXXXX")"
          printf '%s  %s\n' "$_node_sum" "${_node_tarball}" > "$_node_sums_file" 2>/dev/null || true
          _node_sum_ok=false
          if [ -n "$_node_sum" ] && [ -s "$_node_sums_file" ]; then
            if (cd "$HOME/.cache/opencode-setup" && sha256sum --check --strict "$_node_sums_file" >/dev/null 2>&1); then
              _node_sum_ok=true
            fi
          fi
          rm -f "$_node_sums_file" 2>/dev/null || true

          if [ "$_node_sum_ok" = "true" ]; then
            mkdir -p "$HOME/.local/bin"
            tar -xzf "$HOME/.cache/opencode-setup/${_node_tarball}" -C "$HOME/.local" 2>/dev/null
            if [ -x "$HOME/.local/node-v${_node_version}-${_node_os}-${_node_arch}/bin/node" ]; then
              rm -rf "$HOME/.local/node" 2>/dev/null || true
              mv "$HOME/.local/node-v${_node_version}-${_node_os}-${_node_arch}" "$HOME/.local/node" 2>/dev/null || true
              ln -sf "$HOME/.local/node/bin/node" "$HOME/.local/bin/node" 2>/dev/null || true
              ln -sf "$HOME/.local/node/bin/npm" "$HOME/.local/bin/npm" 2>/dev/null || true
              ln -sf "$HOME/.local/node/bin/npx" "$HOME/.local/bin/npx" 2>/dev/null || true
              export PATH="$HOME/.local/bin:$PATH"
              hash -r 2>/dev/null || true
              if node --version 2>/dev/null | grep -q "v${_node_version}"; then
                log "Node.js ${_node_version} installed from the archive of the Node"
                _step_done step_node
                return 0
              fi
            fi
          else
            warn "The archive of the Node does not match the sum that the Node publishes."
          fi
        else
          warn "The sum of the archive of the Node could not be fetched."
        fi
      else
        warn "The archive of the Node could not be fetched."
      fi
    fi
    warn "The Node could not be put on this machine — the machine has no npm and the archive of the Node did not arrive."
    _step_done step_node
    return 0
  fi

  npm config set prefix ~/.npm-global 2>/dev/null || true
  if ! curl -fsSL --connect-timeout 5 https://registry.npmjs.org -o /dev/null 2>/dev/null; then
    npm config set registry "$NPM_REGISTRY" 2>/dev/null && info "npm: using mirror $NPM_REGISTRY"
  else
    npm config set strict-ssl true 2>/dev/null || true
  fi
  if [ ! -f "$N_PREFIX/bin/node" ] || ! node --version 2>/dev/null | grep -q "v24"; then
    _npm_install_global n@latest --prefix "$N_PREFIX" 2>/dev/null || true
    N_PREFIX="$N_PREFIX" n 24 2>/dev/null && log "Node.js 24 installed" || {
      warn "n 24 failed — trying package manager"
      if [ "$PKG_MANAGER" = "brew" ]; then
        brew install node 2>/dev/null && log "Node.js from brew" || warn "Node.js unavailable"
      else
        _sudo_run apt-get install -y -qq nodejs npm 2>/dev/null && log "Node.js from apt" || warn "Node.js unavailable"
      fi
    }
  else
    log "Node.js 24 already installed"
  fi
  _step_done step_node
fi
