#!/usr/bin/env bash
# ============================================================================
# Integration test: help output
# Verifies --help shows all modes, options, and examples
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
TESTS_PASS=0; TESTS_FAIL=0

assert() {
  local desc="$1" condition="$2"
  if (eval "$condition") &>/dev/null; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $desc" >&2
  fi
}

# Grep the captured help text without a pipe. `echo "$x" | grep -q` races:
# grep -q exits at the first match, the writer then takes SIGPIPE, and under
# `set -o pipefail` the whole pipeline reports failure. That made the
# GitVerse runner fail this file intermittently (28/28 pass locally).
help_has() {
  grep -qi -- "$1" <<<"$HELP_OUTPUT"
}

echo "=== Integration: help output ==="

HELP_OUTPUT=$(bash "$PROJECT_DIR/setup.sh" --help 2>&1) || true
HELP_EXIT=$?

# ── Help exits 0 ──────────────────────────────────────────────────────
assert "help exit code is 0" "[ '$HELP_EXIT' -eq 0 ]"

# ── Help is non-trivial ───────────────────────────────────────────────
assert "help output is substantial" \
  'test $(wc -l <<<"$HELP_OUTPUT") -ge 15'

# ── Help contains all modes ───────────────────────────────────────────
for mode in full reinit new health update upgrade fix-config fix-zshrc interactive ci; do
  assert "help: --$mode" 'help_has "\-\-'"$mode"'"'
done

# ── Help contains key options ─────────────────────────────────────────
assert "help: --api-key"           'help_has "api.key"'
assert "help: --deepseek-key"      'help_has "\-\-deepseek-key"'
assert "help: --github-token"      'help_has "\-\-github-token"'
assert "help: --git-name"          'help_has "\-\-git-name"'
assert "help: --git-email"         'help_has "\-\-git-email"'
assert "help: --sudo-pass"         'help_has "\-\-sudo-pass"'
assert "help: --project-dir"       'help_has "\-\-project-dir"'
assert "help: --dry-run"           'help_has "\-\-dry-run"'

# ── Help contains provider keys ───────────────────────────────────────
for key in xai-key mimo-key minimax-key gitlab-token google-maps-key fzf-key; do
  assert "help: --$key" 'help_has "\-\-'"$key"'"'
done

# ── Help contains Examples section ────────────────────────────────────
assert "help: examples section" 'help_has "example"'
assert "help: Usage line"       'help_has "Usage"'

echo
echo "=== test_help.sh: $TESTS_PASS passed, $TESTS_FAIL failed ==="
[ "$TESTS_FAIL" -eq 0 ] || exit 1
