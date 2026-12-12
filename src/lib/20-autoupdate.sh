#!/usr/bin/env bash
# lib/20-autoupdate.sh — Auto-update system: topgrade + systemd timer + version check (STEP 20)
# Requires: MODE, CORE_PATH
set -euo pipefail

# ── Air-gap gate: skip auto-update services in ISOLATED_CIRCUIT mode
if [ "${ISOLATED_CIRCUIT:-false}" = "true" ]; then
  section "Auto-update system (ISOLATED: skipped — air-gap mode)"
  info "ISOLATED_CIRCUIT=true: topgrade, systemd timer, and unattended-upgrades are not installed in air-gap mode"
  _step_done step_autoupdate
  return 0
fi

if ([ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "update" ] || [ "$MODE" = "airgap" ]) && _gate "INTERACTIVE_DO_SYSTEM"; then
  section "Auto-update system (topgrade + timer)"

  # ── topgrade — universal package updater ──────────────────────────────────
  if ! command -v topgrade &>/dev/null; then
    if command -v cargo &>/dev/null; then
      _timeout 300 cargo install topgrade 2>/dev/null && log "topgrade installed (cargo)" || warn "topgrade cargo install failed"
    fi
    if [ "$PKG_MANAGER" = "brew" ]; then
      command -v topgrade &>/dev/null || { brew install topgrade 2>/dev/null && log "topgrade installed (brew)"; } || warn "topgrade not installed"
    else
      command -v topgrade &>/dev/null || { _sudo apt-get install -y -qq topgrade 2>/dev/null && log "topgrade installed (apt)"; } || warn "topgrade not installed"
    fi
  else
    log "topgrade $(topgrade --version 2>/dev/null || echo 'installed')"
  fi

  # ── abtop — AI session monitor (htop for AI agents) ─────────────────────
  if ! command -v abtop &>/dev/null; then
    command -v cargo &>/dev/null && _timeout 180 cargo install abtop 2>/dev/null && log "abtop installed" || warn "abtop install skipped"
  else
    log "abtop $(abtop --version 2>/dev/null || echo 'installed')"
  fi

  # ── Systemd timer for weekly updates ─────────────────────────────────────
  if command -v systemctl &>/dev/null; then
    SYSTEMD_USER_DIR="$HOME/.config/systemd/user"
    mkdir -p "$SYSTEMD_USER_DIR"

    cat > "$SYSTEMD_USER_DIR/opencode-update.service" << 'SVC'
[Unit]
Description=OpenCode Dev Machine Weekly Auto-Update
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
# The path of the machine is the path of the project and the path of
# the system. The command below sets it again for the shell it runs
# in, but the tools that the update needs are in the directories of the
# project - and the ones that were missing were the ones that the
# update itself installs.
Environment=PATH=%h/.npm-global/bin:%h/.local/bin:%h/.n/bin:%h/.bun/bin:%h/.cargo/bin:%h/.jbang/bin:%h/.dotnet:%h/go/bin:/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin
ExecStartPre=/bin/mkdir -p %h/.cache/opencode-setup
ExecStart=/bin/sh -c 'export PATH="$HOME/.cargo/bin:$HOME/.local/bin:/usr/local/bin:$PATH"; if command -v topgrade >/dev/null 2>&1; then topgrade --yes --no-retry --skip-notify 2>&1; else echo "topgrade not found" >&2; fi'
TimeoutStartSec=7200
ExecStartPost=/bin/bash -c 'echo "$(date -Iseconds) topgrade completed" >> %h/.cache/opencode-setup/update.log'
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=default.target
SVC

    cat > "$SYSTEMD_USER_DIR/opencode-update.timer" << 'TMR'
[Unit]
Description=Weekly auto-update for dev machine (Sun 04:00)
RefuseManualStart=no
RefuseManualStop=no

[Timer]
OnCalendar=Sun 04:00
Persistent=true
RandomizedDelaySec=600

[Install]
WantedBy=timers.target
TMR

    systemctl --user daemon-reload 2>/dev/null || true
    systemctl --user enable opencode-update.timer 2>/dev/null || true
    systemctl --user start opencode-update.timer 2>/dev/null || true
    log "auto-update timer enabled (weekly Sun 04:00)"
  fi

  # ── unattended-upgrades for daily security patches ──────────────────────
  if command -v apt-get &>/dev/null; then
    _sudo apt-get install -y -qq unattended-upgrades 2>/dev/null || true
    if [ -f /etc/apt/apt.conf.d/50unattended-upgrades ]; then
      _sudo dpkg-reconfigure -f noninteractive unattended-upgrades 2>/dev/null || true
      log "unattended-upgrades active (daily security)"
    fi
  fi

  # ── token-costs — daily LLM pricing data (feeds cost dashboard) ────────
  if command -v npm &>/dev/null; then
    _npm_install_global token-costs@latest --prefer-offline 2>/dev/null && log "token-costs updated (daily LLM pricing)" || warn "token-costs install failed"
  else
    warn "token-costs skipped (npm not available)"
  fi

  _step_done step_autoupdate
fi
