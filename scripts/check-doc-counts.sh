#!/usr/bin/env bash
# check-doc-counts.sh — fail when docs drift from code ground truth (harness-engineering gate)
#
# Ground truth comes from the code, never from the docs:
#   test files  -> tests/{unit,integration,e2e}
#   providers   -> src/data/providers.json
#   LSP / MCP / plugins -> opencode.json + src/data/opencode.global.template.json
#   modules     -> src/lib/*.sh
#   orchestrator-> setup.sh
#
# Every number the user-facing docs advertise is checked here, so a stale
# claim fails CI instead of misleading a reader.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

FAIL=0
mismatch() {
  echo "COUNT MISMATCH: $1 (hint: update counts after adding tests/providers/LSPs)" >&2
  FAIL=$((FAIL + 1))
}

# ── Ground truth straight from the code ───────────────────────────────────
UNIT=$(find tests/unit -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
INTG=$(find tests/integration -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
E2E=$(find tests/e2e -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
TOTAL=$((UNIT + INTG + E2E))
PROVIDERS=$(jq '.providers | length' src/data/providers.json)
LSP=$(jq '.lsp | length' opencode.json)
MCP=$(jq '.mcp | length' opencode.json)
# jq's "//" treats false as empty, so ".enabled // true" would count a disabled
# MCP as active. Only an explicit `enabled: false` disables an entry.
MCP_ACTIVE=$(jq '[.mcp[] | select(.enabled != false)] | length' opencode.json)
PLUGINS=$(jq '.plugin | length' opencode.json)
MODULES=$(find src/lib -maxdepth 1 -name '*.sh' | wc -l | tr -d ' ')
ORCH=$(wc -l < setup.sh | tr -d ' ')
OC_PROVIDERS=$(jq '.provider | length' opencode.json)
STEPS=$(grep -c '_run_step ' setup.sh || true)
WORKFLOWS=$(find .github/workflows -maxdepth 1 -name '*.yml' -o -maxdepth 1 -name '*.yaml' | wc -l | tr -d ' ')

# The global template and the repo config must describe the same stack.
TPL_MCP=$(jq '.mcp | length' src/data/opencode.global.template.json)
TPL_LSP=$(jq '.lsp | length' src/data/opencode.global.template.json)
TPL_PLUGINS=$(jq '.plugin | length' src/data/opencode.global.template.json)
[ "$MCP" = "$TPL_MCP" ]   || mismatch "MCP count differs: opencode.json=$MCP template=$TPL_MCP"
[ "$LSP" = "$TPL_LSP" ]   || mismatch "LSP count differs: opencode.json=$LSP template=$TPL_LSP"
[ "$PLUGINS" = "$TPL_PLUGINS" ] || mismatch "plugin count differs: opencode.json=$PLUGINS template=$TPL_PLUGINS"

# ── Canonical doc places must match the ground truth ──────────────────────
grep -q "Unit (${UNIT})" README.md        || mismatch "README.md: expected 'Unit (${UNIT})'"
grep -q "Unit (${UNIT})" README.ru.md     || mismatch "README.ru.md: expected 'Unit (${UNIT})'"
grep -q "unit/ (${UNIT} files)" AGENTS.md || mismatch "AGENTS.md: expected 'unit/ (${UNIT} files)'"
grep -q "(${UNIT} unit + ${INTG} integration + ${E2E} e2e)" docs/index.en.md || mismatch "docs/index.en.md: expected '(${UNIT} unit + ${INTG} integration + ${E2E} e2e)'"
grep -q "(${UNIT} unit + ${INTG} integration + ${E2E} e2e)" docs/index.ru.md || mismatch "docs/index.ru.md: expected '(${UNIT} unit + ${INTG} integration + ${E2E} e2e)'"

# Feature tables: count | details
grep -qE "\| Tests \| ${TOTAL} \| ${UNIT} unit \+ ${INTG} integration \+ ${E2E} e2e \|" README.md \
  || mismatch "README.md: expected '| Tests | ${TOTAL} | ${UNIT} unit + ${INTG} integration + ${E2E} e2e |'"
grep -qE "\| Тесты \| ${TOTAL} \| ${UNIT} unit \+ ${INTG} integration \+ ${E2E} e2e \|" README.ru.md \
  || mismatch "README.ru.md: expected '| Тесты | ${TOTAL} | ... |'"

# LSP: both languages list the same servers.
grep -qE "\| LSP Servers \| ${LSP} \|" README.md    || mismatch "README.md: expected '| LSP Servers | ${LSP} |'"
grep -qE "\| LSP-серверы \| ${LSP} \|" README.ru.md || mismatch "README.ru.md: expected '| LSP-серверы | ${LSP} |'"
grep -qE "\| LSP servers \| ${LSP} \|" docs/index.en.md || mismatch "docs/index.en.md: expected '| LSP servers | ${LSP} |'"
grep -qE "\| LSP-серверов \| ${LSP} \|" docs/index.ru.md || mismatch "docs/index.ru.md: expected '| LSP-серверов | ${LSP} |'"

# MCP: the docs must not advertise a different count than the config.
grep -qE "\| MCP servers \| ${MCP} \|" docs/index.en.md || mismatch "docs/index.en.md: expected '| MCP servers | ${MCP} |'"
grep -qE "\| MCP-серверов \| ${MCP} \|" docs/index.ru.md || mismatch "docs/index.ru.md: expected '| MCP-серверов | ${MCP} |'"
grep -qE "\*\*${MCP} MCP servers\*\*" docs/index.en.md || mismatch "docs/index.en.md: expected '**${MCP} MCP servers**'"
grep -qE "\*\*${MCP} MCP-серверов\*\*" docs/index.ru.md || mismatch "docs/index.ru.md: expected '**${MCP} MCP-серверов**'"
grep -qE "\| \*\*MCP Servers\*\* \| ${MCP} servers" docs/index.en.md || mismatch "docs/index.en.md: MCP Servers row"
grep -qE "\| \*\*MCP-серверы\*\* \| ${MCP} сервер" docs/index.ru.md || mismatch "docs/index.ru.md: MCP-серверы row"

# Plugins: the docs must not advertise the pre-V2 count.
grep -qE "\| OpenCode plugins \| ${PLUGINS} \|" docs/index.en.md || mismatch "docs/index.en.md: expected '| OpenCode plugins | ${PLUGINS} |'"
grep -qE "\| Плагинов OpenCode \| ${PLUGINS} \|" docs/index.ru.md || mismatch "docs/index.ru.md: expected '| Плагинов OpenCode | ${PLUGINS} |'"
grep -qE "\*\*${PLUGINS} OpenCode plugins\*\*" docs/index.en.md || mismatch "docs/index.en.md: expected '**${PLUGINS} OpenCode plugins**'"
grep -qE "\*\*${PLUGINS} плагинов OpenCode\*\*" docs/index.ru.md || mismatch "docs/index.ru.md: expected '**${PLUGINS} плагинов OpenCode**'"
grep -qE "\| \*\*Plugins\*\* \| ${PLUGINS} OpenCode" docs/index.en.md || mismatch "docs/index.en.md: Plugins row"
grep -qE "\| \*\*Плагины\*\* \| ${PLUGINS} плагин" docs/index.ru.md || mismatch "docs/index.ru.md: Плагины row"

# Modules.
grep -qE "\| Modules \| ${MODULES} \|" docs/index.en.md || mismatch "docs/index.en.md: expected '| Modules | ${MODULES} |'"
grep -qE "\| Модулей \| ${MODULES} \|" docs/index.ru.md || mismatch "docs/index.ru.md: expected '| Модулей | ${MODULES} |'"
grep -qE "\| ${MODULES} modules \|" docs/index.en.md || mismatch "docs/index.en.md: expected '| ${MODULES} modules |'"
grep -qE "\| ${MODULES} модул" docs/index.ru.md || mismatch "docs/index.ru.md: expected '| ${MODULES} модулей |'"

# Orchestrator size.
grep -qE "Orchestrator \(${ORCH} lines\)" README.md || mismatch "README.md: expected 'Orchestrator (${ORCH} lines)'"
grep -qE "Оркестратор \(${ORCH} строк\)" README.ru.md || mismatch "README.ru.md: expected 'Оркестратор (${ORCH} строк)'"
grep -qE "\| Orchestrator \| ${ORCH} lines of Bash \|" docs/index.en.md || mismatch "docs/index.en.md: Orchestrator row"
grep -qE "\| Оркестратор \| ${ORCH} строк Bash \|" docs/index.ru.md || mismatch "docs/index.ru.md: Оркестратор row"

# Providers.
grep -qE "${PROVIDERS} (AI |LLM )?providers" README.md AGENTS.md || mismatch "providers claim"
grep -qE "${OC_PROVIDERS} (AI |LLM )?providers" README.md || mismatch "README.md: expected '${OC_PROVIDERS} providers'"
grep -qE "\| AI providers \| ${PROVIDERS} " docs/index.en.md || mismatch "docs/index.en.md: AI providers row"
grep -qE "\| AI-провайдеров \| ${PROVIDERS} " docs/index.ru.md || mismatch "docs/index.ru.md: AI-провайдеров row"

# README.ru.md must carry the canonical version like README.md does.
RU_VERSION=$(sed -n 's/^# OpenCode Initializer v\([0-9.]*\).*/\1/p' README.ru.md | head -1)
EN_VERSION=$(sed -n 's/^# OpenCode Initializer v\([0-9.]*\).*/\1/p' README.md | head -1)
[ -n "$RU_VERSION" ] || mismatch "README.ru.md: no '# OpenCode Initializer vX.Y.Z' heading"
[ "$RU_VERSION" = "$EN_VERSION" ] || mismatch "README.ru.md version '$RU_VERSION' != README.md version '$EN_VERSION'"

# The platform manifest is the machine-readable summary - it must agree too.
MAN_VERSION=$(jq -r '.version' src/data/platform-manifest.json)
MAN_MODULES=$(jq -r '.modules.count' src/data/platform-manifest.json)
MAN_MCP=$(jq -r '.mcp_servers' src/data/platform-manifest.json)
MAN_LSP=$(jq -r '.lsp_servers' src/data/platform-manifest.json)
MAN_PLUGINS=$(jq -r '.plugins' src/data/platform-manifest.json)
MAN_TESTS=$(jq -r '.tests.test_files' src/data/platform-manifest.json)
MAN_ORCH=$(jq -r '.orchestrator_lines' src/data/platform-manifest.json)
[ "$MAN_VERSION" = "$EN_VERSION" ] || mismatch "platform-manifest version '$MAN_VERSION' != '$EN_VERSION'"
[ "$MAN_MODULES" = "$MODULES" ] || mismatch "platform-manifest modules '$MAN_MODULES' != '$MODULES'"
[ "$MAN_MCP" = "$MCP" ] || mismatch "platform-manifest mcp_servers '$MAN_MCP' != '$MCP'"
[ "$MAN_LSP" = "$LSP" ] || mismatch "platform-manifest lsp_servers '$MAN_LSP' != '$LSP'"
[ "$MAN_PLUGINS" = "$PLUGINS" ] || mismatch "platform-manifest plugins '$MAN_PLUGINS' != '$PLUGINS'"
[ "$MAN_TESTS" = "$TOTAL" ] || mismatch "platform-manifest test_files '$MAN_TESTS' != '$TOTAL'"
[ "$MAN_ORCH" = "$ORCH" ] || mismatch "platform-manifest orchestrator_lines '$MAN_ORCH' != '$ORCH'"

# ── Config consistency: enabled_providers must exist in the provider catalog ─
for prov in $(jq -r '.enabled_providers[]?' opencode.json); do
  if ! jq -e --arg p "$prov" '.providers | has($p)' src/data/providers.json >/dev/null 2>&1 \
     && ! jq -e --arg p "$prov" '.token_plans | has($p)' src/data/providers.json >/dev/null 2>&1 \
     && ! jq -e --arg p "$prov" '.provider | has($p)' opencode.json >/dev/null 2>&1; then
    mismatch "enabled_provider '$prov' has no entry in providers.json (.providers/.token_plans) or opencode.json.provider"
  fi
done

# routing.json: a task route must name a model of its own provider.
jq -r '.task_routing | to_entries[] | "\(.key)|\(.value.provider // "")|\(.value.model // "")"' src/data/routing.json 2>/dev/null \
  | while IFS='|' read -r task prov model; do
      [ -z "$model" ] && continue
      case "$model" in
        */*) prefix="${model%%/*}"; [ "$prefix" = "$prov" ] || echo "  routing mismatch: $task -> provider '$prov' but model '$model'" >&2 ;;
        *)   prefix="$prov"; [ "$prov" = "minimax-coding-plan" ] || echo "  routing mismatch: $task -> unqualified model '$model'" >&2 ;;
      esac
    done

ROUTING_BAD=$(jq -r '.task_routing | to_entries[] | select(.value.provider != null) | "\(.value.provider)|\(.value.model)"' src/data/routing.json 2>/dev/null \
  | awk -F'|' '$1 == "minimax-coding-plan" && $2 !~ /^MiniMax/ {print}' | wc -l | tr -d ' ')
[ "$ROUTING_BAD" -eq 0 ] || mismatch "routing.json: ${ROUTING_BAD} task route(s) point minimax-coding-plan at a non-MiniMax model"

# ── Stale anti-patterns must never reappear ───────────────────────────────
# Only the table-shaped claims are forbidden; a historical sentence such as
# "the 64 modules that could never be reached" stays valid.
for pat in "13 LSP" "22 LLM" "24 MCP servers" "21 OpenCode plugins" "| OpenCode plugins | 21 |" \
           "| Модулей | 64 |" "| Modules | 64 |" "726 lines" "726 строк" "| Tests | 140 |" \
           "| Тесты | 140 |" "22 AI providers" "22 AI-провайдера"; do
  if grep -qF -- "$pat" README.md README.ru.md AGENTS.md docs/index.en.md docs/index.ru.md; then
    mismatch "stale count '$pat' still present"
  fi
done

if [ "$FAIL" -ne 0 ]; then
  echo "doc-counts: FAIL ($FAIL mismatches)" >&2
  exit 1
fi

echo "doc-counts: OK (unit=$UNIT intg=$INTG e2e=$E2E total=$TOTAL providers=$PROVIDERS oc_providers=$OC_PROVIDERS lsp=$LSP mcp=$MCP mcp_active=$MCP_ACTIVE plugins=$PLUGINS modules=$MODULES orch=$ORCH steps=$STEPS workflows=$WORKFLOWS)"
