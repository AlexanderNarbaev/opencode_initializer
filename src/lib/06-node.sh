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
