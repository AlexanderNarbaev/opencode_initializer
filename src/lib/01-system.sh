#!/usr/bin/env bash
# lib/01-system.sh — System packages (STEP 1)
set -euo pipefail

if ([ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "update" ] || [ "$MODE" = "airgap" ] || [ "${CI_MODE:-false}" = "true" ]) && _gate "INTERACTIVE_DO_SYSTEM"; then
  section "System packages ($PKG_MANAGER)"

  # The packages of the system are not installed on a machine without a
  # network.
  #
  # The package manager was asked for the list of the packages and it
  # waited for the network to answer - a minute and a half of waiting
  # on a machine that was never going to get the packages. The bundle
  # carries the tools of the machine, and the packages of the system
  # are not among them.
  if [ "${ISOLATED_CIRCUIT:-false}" = "true" ] || [ "${NO_NETWORK:-false}" = "true" ]; then
    log "System packages — skipped (the machine has no network)"
    _step_done step_system
    return 0
  fi

  _pkg_update
  pkglist=$(_pkg_list)
  if [ "$PKG_MANAGER" = "apt" ]; then
    _sudo_run apt install -y -qq --no-install-recommends $pkglist python3-pip python3-venv 2>/dev/null || true
  else
    _pkg_install $pkglist python3-pip python3-venv 2>/dev/null || true
  fi
  if [ ! -f /etc/ssl/certs/ca-certificates.crt ] && [ -d /etc/ssl/certs ]; then
    _sudo_run update-ca-certificates --fresh 2>/dev/null || true
  fi
  if command -v npm &>/dev/null; then
    if ! npm ping --registry https://registry.npmjs.org 2>/dev/null; then
      npm config set strict-ssl false 2>/dev/null || true
      warn "npm: TLS verification disabled (registry connectivity issue)"
    fi
  fi
  log "System packages OK ($PKG_MANAGER)"

  # Modern CLI tools (Rust-based, fast)
  # NOTE: cargo may not be installed yet (Rust step runs later).
  # These tools will be installed on the next reinit run after Rust is available.
  if command -v cargo &>/dev/null; then
    for tool in bottom sd typos-cli; do
      cargo install "$tool" 2>/dev/null && log "CLI tool: $tool installed" || true
    done
  fi

  _step_done step_system
fi
