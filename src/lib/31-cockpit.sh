#!/usr/bin/env bash
# lib/31-cockpit.sh — Cockpit TUI build and install
# Requires: Go 1.22+, MODE
set -euo pipefail

_step_skip step_cockpit && return 0

section "Cockpit TUI"

COCKPIT_DIR="$SCRIPT_DIR/src/cockpit"
BIN_PATH="$HOME/.local/bin/cockpit"

if [ ! -f "$BIN_PATH" ] || [ "$MODE" = "reinit" ]; then
  if command -v go &>/dev/null && [ -d "$COCKPIT_DIR" ]; then
    cd "$COCKPIT_DIR"
    if [ ! -f "go.sum" ]; then
      go mod tidy 2>/dev/null || true
    fi
    CGO_ENABLED=0 go build -ldflags="-s -w" -o "$BIN_PATH" . 2>/dev/null && \
      log "cockpit installed to $BIN_PATH" || \
      warn "cockpit build failed — check Go version (need 1.22+)"

    # The place of the tree of the project is written into the
    # configuration of the machine.
    #
    # The panel is started from anywhere — from the home of the person,
    # from the directory of a temporary file — and it has to find the
    # tree of the project to read the plan and the lessons of the
    # machine. The configuration of the machine is the place that the
    # person and the panel both read.
    if command -v _set_config >/dev/null 2>&1 && [ -n "${SCRIPT_DIR:-}" ]; then
      _set_config PROJECT_DIR "$SCRIPT_DIR" || true
    fi
  else
    warn "cockpit: Go not found or source missing"
  fi
else
  log "cockpit already installed"
fi

# The timer of the memory.
#
# The memory is one memory, and the two places that hold it are the
# machine of the person and the cluster. The lessons that a person
# confirmed on the machine are the lessons of the cluster as well — and
# the timer travels them every hour, so that the person does not have to
# remember to.
#
# The timer is not installed where there is no cluster to travel to: a
# timer that fails every hour is a timer that fills the journal of the
# machine with failures.
if command -v kubectl &>/dev/null && kubectl get namespace aipdlc &>/dev/null 2>&1; then
  unit_dir="$HOME/.config/systemd/user"
  mkdir -p "$unit_dir" 2>/dev/null || true
  for unit in opencode-aipdlc-sync.service opencode-aipdlc-sync.timer; do
    if [ -f "$SCRIPT_DIR/src/systemd/$unit" ]; then
      cp "$SCRIPT_DIR/src/systemd/$unit" "$unit_dir/$unit" 2>/dev/null || true
    fi
  done
  if command -v systemctl &>/dev/null; then
    systemctl --user daemon-reload &>/dev/null 2>&1 || true
    systemctl --user enable --now opencode-aipdlc-sync.timer &>/dev/null 2>&1 || true
    log "the timer of the memory is installed"
  fi
else
  log "the timer of the memory is not installed — there is no cluster here"
fi

_step_done step_cockpit
