#!/usr/bin/env bash
# lib/31a-aipdlc-core.sh — the core of the system is built and installed
# Requires: Go 1.25+, MODE
set -euo pipefail

_step_skip step_aipdlc_core && return 0

section "The core of the system"

CORE_DIR="$SCRIPT_DIR/core"
# The binary lives in the tree, and the tree is where the project is.
# The panel reads the plan from it, and the panel reads it from the tree
# of the project — a binary in the home of the person is a binary that
# the panel of another tree does not see.
CORE_BIN="$CORE_DIR/bin/aipdlc"

if [ ! -f "$CORE_BIN" ] || [ "$MODE" = "reinit" ]; then
  if command -v go &>/dev/null && [ -d "$CORE_DIR" ]; then
    cd "$CORE_DIR"
    if [ ! -f "go.sum" ]; then
      go mod tidy 2>/dev/null || true
    fi
    mkdir -p "$CORE_DIR/bin"
    CGO_ENABLED=0 go build -ldflags="-s -w" -o "$CORE_BIN" ./cmd/aipdlc 2>/dev/null && \
      log "the core is built: $CORE_BIN" || \
      warn "the core did not build — check the Go version (need 1.25+)"
  else
    warn "the core: Go is not here or the source is missing"
  fi
else
  log "the core is already built"
fi

# The core is the program that the panel asks for the order of the work.
# The panel asks it, and the panel says that it does not know the order
# when the core is not there: a panel that makes the order up is a panel
# that the person of the machine cannot trust.
if [ -f "$CORE_BIN" ]; then
  ln -sf "$CORE_BIN" "$HOME/.local/bin/aipdlc-core" 2>/dev/null || true
fi

_step_done step_aipdlc_core
