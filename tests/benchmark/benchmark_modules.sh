#!/usr/bin/env bash
# tests/benchmark/benchmark_modules.sh — performance benchmark for the real modules.
#
# The previous version listed modules 62-116, which were deleted on 2026-10-26
# (see src/data/removed-modules.json). Every "measurement" was a `source` of a
# file that does not exist, so the benchmark reported 0ms for 55 phantom
# modules and never measured anything real.
#
# The modules are not standalone: they expect the setup.sh context (MODE, the
# helpers from src/lib/helpers.sh and the _gate/_step_done family). The
# benchmark therefore loads that context first and then sources every module in
# a subshell - a module runs "set -euo pipefail" at its top, which would
# otherwise change the flags of this script and abort it.
#
# A module that cannot be sourced is a failure, not a warning: a benchmark
# that measures nothing must never pass silently.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

if ! declare -F section >/dev/null 2>&1; then
  section() { printf '\n━━━ %s ━━━\n' "$1"; }
  log() { printf '%s\n' "$*"; }
  err() { printf '%s\n' "$*" >&2; }
fi

# The modules that setup.sh actually sources. Keep this list in sync with
# src/data/removed-modules.json: a deleted module must not be benchmarked.
MODULES=(
  00-core.sh
  01-system.sh
  01-error-recovery.sh
  03-chrome.sh
  04-zsh.sh
  05-java.sh
  06-node.sh
  07-python.sh
  08-go.sh
  09-rust.sh
  10-dotnet.sh
  12-mcp-lsp.sh
  18-opencode-json.sh
  26-providers.sh
  38-ide-plugins.sh
  44-audit.sh
  44-offline-bundle.sh
  45-maintainability-score.sh
  45-pii-guard.sh
  47-lynis.sh
  48-auditd.sh
  99-upstream-sync.sh
)

section "Performance Benchmark: module load time"

# Bootstrap the same context setup.sh provides, so the modules find their
# helpers instead of dying on "command not found".
MODE="benchmark"
SCRIPT_DIR="$PROJECT_ROOT"
# Library mode: the modules define their functions but never touch the host.
# Without it, sourcing 47-lynis.sh would download a GPG key and run apt.
SETUP_LIB_ONLY=true
DRY_RUN=true
# Skip the mirror probe: 00-core.sh otherwise makes eight network requests
# (three per mirror candidate) before it finishes loading, which measures the
# network, not the module.
SKIP_MIRROR_RESOLVE=true
# shellcheck disable=SC1091
source "$PROJECT_ROOT/src/lib/helpers.sh" >/dev/null 2>&1 || true
source "$PROJECT_ROOT/src/lib/00-core.sh" >/dev/null 2>&1 || true

FOUND=0
FAILED=0
TOTAL_MS=0
SLOWEST=""
SLOWEST_MS=0

for module in "${MODULES[@]}"; do
  path="$PROJECT_ROOT/src/lib/$module"
  if [ ! -f "$path" ]; then
    printf '  %-30s MISSING\n' "$module"
    FAILED=$((FAILED + 1))
    continue
  fi

  start_ns=$(date +%s%N)
  # Source in a subshell: a module runs "set -euo pipefail" at its top, which
  # would otherwise change the flags of this script and abort it.
  # shellcheck disable=SC1090
  if ( source "$path" >/dev/null 2>&1 ); then
    end_ns=$(date +%s%N)
    duration_ms=$(( (end_ns - start_ns) / 1000000 ))
    printf '  %-30s %sms\n' "$module" "$duration_ms"
    FOUND=$((FOUND + 1))
    TOTAL_MS=$((TOTAL_MS + duration_ms))
    if [ "$duration_ms" -gt "$SLOWEST_MS" ]; then
      SLOWEST_MS=$duration_ms
      SLOWEST="$module"
    fi
  else
    end_ns=$(date +%s%N)
    duration_ms=$(( (end_ns - start_ns) / 1000000 ))
    printf '  %-30s %sms  SOURCE FAILED\n' "$module" "$duration_ms"
    FAILED=$((FAILED + 1))
  fi
done

echo
echo "Modules benchmarked : $FOUND"
echo "Modules failed      : $FAILED"
[ "$FOUND" -gt 0 ] && echo "Total load time     : ${TOTAL_MS}ms"
[ -n "$SLOWEST" ] && echo "Slowest module      : $SLOWEST (${SLOWEST_MS}ms)"

if [ "$FOUND" -eq 0 ]; then
  echo "FAIL: no module could be sourced - the benchmark measured nothing." >&2
  exit 1
fi
if [ "$FAILED" -gt 0 ]; then
  echo "FAIL: $FAILED listed module(s) could not be sourced - fix the MODULES list." >&2
  exit 1
fi

echo
echo "━━━ Benchmark Complete ━━━"
