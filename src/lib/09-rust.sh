#!/usr/bin/env bash
# lib/09-rust.sh — Rust via rustup (STEP 6b)
set -euo pipefail
trap '_trap_cleanup "09-rust"' ERR

if ([ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "update" ] || [ "$MODE" = "airgap" ]) && _gate "INTERACTIVE_DO_RUST"; then
  section "Rust"
  # The check is whether the compiler runs, and not whether it is found.
  #
  # The program "rustc" of the machine is a link to the manager of the
  # toolchains, and the link is there even when no toolchain is
  # installed: the compiler says "rustup could not choose a version",
  # and the machine has no Rust at all. The installer saw the link,
  # said that Rust was installed, and went on.
  export PATH="$HOME/.cargo/bin:$PATH"
  if ! rustc --version &>/dev/null; then
    RUSTUP_SCRIPT=$(mktemp /tmp/rustup-init.XXXXXX.sh)
    if _curl "https://sh.rustup.rs" "$RUSTUP_SCRIPT" 2>/dev/null; then
      sh "$RUSTUP_SCRIPT" -y --default-toolchain stable 2>/dev/null && log "Rust installed" || warn "Rust install failed"
      rm -f "$RUSTUP_SCRIPT"
      export PATH="$HOME/.cargo/bin:$PATH"
    else
      warn "Rust download failed — trying package manager fallback"
      if [ "$PKG_MANAGER" = "brew" ]; then
        brew install rust 2>/dev/null && log "Rust from brew" || warn "Rust unavailable — install manually"
      else
        _sudo_run apt-get install -y -qq cargo rustc 2>/dev/null && log "Rust from apt" || warn "Rust unavailable — install manually"
      fi
    fi
  else
    log "Rust $(rustc --version 2>/dev/null | cut -d' ' -f2) already installed"
  fi

  # The manager of the toolchains needs a toolchain of its own.
  #
  # The link to the compiler is there and the toolchain is not, and the
  # machine says that it has a compiler that does not run.
  if command -v rustup &>/dev/null && ! rustup toolchain list 2>/dev/null | grep -qE '^(stable|default)'; then
    warn "The manager of the toolchains of Rust has no toolchain — the compiler cannot run."
    warn "Fix it with: rustup default stable"
  fi
  _step_done step_rust
fi
