#!/usr/bin/env bash
# tests/unit/test_context_selector.sh — Context selector tests
# Tests that context selection and MCP/LSP loading works correctly.
set -euo pipefail
export NPM_CONFIG_LOCATION=user

PASS=0; FAIL=0; TOTAL=0
_script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

test_home="$(mktemp -d "${TMPDIR:-/tmp}/oc-context_selector.XXXXXXXX")"
export HOME="$test_home" XDG_CONFIG_HOME="$test_home/.config" SKIP_MIRROR_RESOLVE=true
unset SETUP_CONF SECRETS_FILE CONTEXT_SELECTOR_DIR CONTEXT_SELECTOR_CONFIG ROUTING_SSOT
source "$_script_dir/src/lib/helpers.sh"
trap 'rm -rf "$test_home"' EXIT
source "$_script_dir/src/lib/00-core.sh"

assert_eq() {
  TOTAL=$((TOTAL + 1))
  local desc="$1" expected="$2" actual="$3"
  if [ "$expected" = "$actual" ]; then
    PASS=$((PASS + 1))
    printf "  ${GREEN}✓${NC} %s\n" "$desc"
  else
    FAIL=$((FAIL + 1))
    printf "  ${RED}✗${NC} %s\n  expected: %s\n  actual:   %s\n" "$desc" "$expected" "$actual"
  fi
}

assert_exit() {
  TOTAL=$((TOTAL + 1))
  local desc="$1" expected="$2" cmd="$3"
  local actual
  actual=0
  eval "$cmd" >/dev/null 2>&1 || actual=$?
  if [ "$expected" = "$actual" ]; then
    PASS=$((PASS + 1))
    printf "  ${GREEN}✓${NC} %s\n" "$desc"
  else
    FAIL=$((FAIL + 1))
    printf "  ${RED}✗${NC} %s\n  expected exit: %s\n  actual exit:   %s\n" "$desc" "$expected" "$actual"
  fi
}

assert_contains() {
  TOTAL=$((TOTAL + 1))
  local desc="$1" needle="$2" haystack="$3"
  if grep -q "$needle" <<< "$haystack"; then
    PASS=$((PASS + 1))
    printf "  ${GREEN}✓${NC} %s\n" "$desc"
  else
    FAIL=$((FAIL + 1))
    printf "  ${RED}✗${NC} %s\n  missing: %s\n" "$desc" "$needle"
  fi
}

echo "─── Context Selector Tests ───"
echo

# ── Test 1: mcp-profiles.json structure ─────────────────────────────────────
echo "1. mcp-profiles.json structure"
mcp_profiles_file="$_script_dir/src/data/mcp-profiles.json"
assert_exit "mcp-profiles.json exists" "0" "[ -f $mcp_profiles_file ]"
mcp_profiles_content="$(cat "$mcp_profiles_file")"
assert_contains "has task_profiles" "task_profiles" "$mcp_profiles_content"
assert_contains "has disabled_by_default" "disabled_by_default" "$mcp_profiles_content"
assert_contains "has file_lsp" "file_lsp" "$mcp_profiles_content"

# ── Test 2: Task profiles in mcp-profiles.json ─────────────────────────────
echo
echo "2. Task profiles"
assert_contains "has coding profile" "coding" "$mcp_profiles_content"
assert_contains "has reasoning profile" "reasoning" "$mcp_profiles_content"
assert_contains "has fast profile" "fast" "$mcp_profiles_content"
assert_contains "has agentic profile" "agentic" "$mcp_profiles_content"
assert_contains "has research profile" "research" "$mcp_profiles_content"
assert_contains "has testing profile" "testing" "$mcp_profiles_content"

# ── Test 3: Disabled by default ─────────────────────────────────────────────
echo
echo "3. Disabled by default"
assert_contains "disables chrome-devtools" "chrome-devtools" "$mcp_profiles_content"
assert_contains "disables playwright" "playwright" "$mcp_profiles_content"
assert_contains "disables excalidraw" "excalidraw" "$mcp_profiles_content"
assert_contains "disables agent-browser" "agent-browser" "$mcp_profiles_content"

# ── Test 4: File LSP mapping ────────────────────────────────────────────────
echo
echo "4. File LSP mapping"
assert_contains "maps .go files" ".go" "$mcp_profiles_content"
assert_contains "maps .ts files" ".ts" "$mcp_profiles_content"
assert_contains "maps .py files" ".py" "$mcp_profiles_content"
assert_contains "maps .rs files" ".rs" "$mcp_profiles_content"
assert_contains "maps .sh files" ".sh" "$mcp_profiles_content"

# Generate the runtime files on a clean home without reaching npm.
(
  export MODE=ci
  mkdir -p "$XDG_CONFIG_HOME/opencode"
  printf '%s\n' '{"plugin":[]}' > "$XDG_CONFIG_HOME/opencode/opencode.json"
  npm() { return 1; }
  _npm_install_global() { return 1; }
  _spin_start() { :; }
  _spin_stop() { :; }
  source "$_script_dir/src/lib/52-context-selector.sh"
  source "$_script_dir/src/lib/54-task-distributor.sh"
  source "$_script_dir/src/lib/55-context-bundle.sh"
  source "$_script_dir/src/lib/57-context-guard.sh"
) >/dev/null

config="$XDG_CONFIG_HOME/opencode"
for tool in context-selector/select.sh task-distributor/distribute.sh; do
  test -x "$config/$tool"
  bash -n "$config/$tool"
  echo "PASS: executable $tool"
done
for file in context-selector/config.json task-distributor/config.json context-guard.json bundle.json; do
  jq -e 'type == "object" and length > 0' "$config/$file" >/dev/null
  echo "PASS: generated $file"
done
jq -e '.task_categories.coding and .task_categories.reasoning' "$config/context-selector/config.json" >/dev/null

# ── Summary ─────────────────────────────────────────────────────────────────
echo
echo "─── Results: $PASS/$TOTAL passed, $FAIL failed ───"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
