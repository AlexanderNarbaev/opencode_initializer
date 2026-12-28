#!/usr/bin/env bash
# check-doc-counts.sh — keep the user-facing texts free of volatile numbers.
#
# The problem this gate solves: the documentation used to advertise the size
# of the project ("97 modules", "1422-line orchestrator", "139 tests",
# "23 providers"). Every one of those numbers was correct on the day it was
# written and wrong after the next commit, and the repository carried a
# whole gate whose only job was to keep the numbers in sync. That is a
# maintenance treadmill, and every future contributor has to remember to
# update the prose after touching the code.
#
# The policy now is the opposite: the prose states *what* the project does,
# never *how much* of it there is. A reader who needs the exact inventory
# runs a command that prints it from the code, so the answer cannot be stale.
#
# What this gate enforces:
#   1. No volatile inventory numbers in the user-facing texts.
#   2. The inventory is still discoverable: the canonical texts point at a
#      command that prints it from the code.
#   3. The structural facts that are NOT volatile stay correct: the two
#      OpenCode configs describe the same stack, every enabled provider
#      exists in the catalog, every task route names a model of its own
#      provider.
#
# Version numbers are explicitly not in scope: they are checked by
# check-version-consistency.sh, which has a single source of truth.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

FAIL=0

# violation <what> [detail]
#
# The gate reports two kinds of finding: a volatile number in the prose,
# and a structural fact that is not true any more. The wording says which
# one it is, because a reader who is told "VOLATILE NUMBER" for a
# structural problem has no idea where to look.
violation() {
  echo "VIOLATION: $1" >&2
  [ -n "${2:-}" ] && echo "  $2" >&2
  FAIL=$((FAIL + 1))
}

# prose_violation <file> <line> — a volatile number in the user-facing text
prose_violation() {
  echo "VOLATILE NUMBER: volatile inventory number in prose" >&2
  echo "  $1" >&2
  FAIL=$((FAIL + 1))
}

# ── The texts a reader actually sees ───────────────────────────────────────
# The user-facing surfaces: the two READMEs, the agent contract, and the
# documentation site. Historical plans and reviews are excluded on purpose -
# they describe a moment in time and rewriting them would be falsifying a
# record.
CANONICAL=(
  README.md
  README.ru.md
  AGENTS.md
  CONTRIBUTING.md
  SECURITY.md
  CODE_OF_CONDUCT.md
  docs/index.en.md
  docs/index.ru.md
  docs/getting-started/index.en.md
  docs/getting-started/index.ru.md
  docs/user-guide/index.en.md
  docs/user-guide/index.ru.md
  docs/advanced/index.en.md
  docs/advanced/index.ru.md
  docs/architecture/index.en.md
  docs/architecture/index.ru.md
  docs/reference/index.en.md
  docs/reference/index.ru.md
  docs/reference/governance.en.md
  docs/reference/governance.ru.md
  docs/reference/security-compliance.en.md
  docs/reference/security-compliance.ru.md
  docs/runbook/operations-runbook.md
  docs/comparison.en.md
  docs/comparison.ru.md
  docs/guides/team-setup.en.md
  docs/guides/team-setup.ru.md
  docs/guides/airgap-offline.en.md
  docs/guides/airgap-offline.ru.md
  docs/guides/deployment-profiles.en.md
  docs/guides/deployment-profiles.ru.md
  docs/compliance/iso27001-mapping.en.md
  docs/compliance/iso27001-mapping.ru.md
  docs/compliance/soc2-checklist.en.md
  docs/compliance/soc2-checklist.ru.md
  docs/container/README.md
  docs/modules/core.md
  docs/modules/config.md
  docs/modules/logging.md
  docs/portfolio-inventory.en.md
  docs/portfolio-inventory.ru.md
  docs/guides/skills-audit.en.md
  docs/guides/skills-audit.ru.md
)

EXISTING=()
for f in "${CANONICAL[@]}"; do
  [ -f "$f" ] && EXISTING+=("$f")
done

# Every document that has a translation is a document a reader sees, and
# it is checked as well.
#
# The list was written by hand, and it was shorter than the set of the
# documents: seventeen of the living documents were not checked, and a
# number that was not allowed in one document was allowed in the next
# one. The list is now the set itself - a document that has a
# translation is checked, whatever its name.
while IFS= read -r live_doc; do
  [ -n "$live_doc" ] || continue
  case " ${EXISTING[*]} " in
    *" $live_doc "*) continue ;;
  esac
  EXISTING+=("$live_doc")
done < <(find docs -name '*.en.md' -type f 2>/dev/null | sort)

while IFS= read -r live_doc; do
  [ -n "$live_doc" ] || continue
  case " ${EXISTING[*]} " in
    *" $live_doc "*) continue ;;
  esac
  EXISTING+=("$live_doc")
done < <(find docs -name '*.ru.md' -type f 2>/dev/null | sort)

# Every document that is published is checked.
#
# The documents with a translation were checked, and the documents
# without one were not - and the ones without one are the plans, the
# reports and the guides that a reader of the site lands on. The
# inventory they carry was the inventory of the day they were written,
# and nothing said so.
#
# The documents that the site does not publish are not checked: the
# plans of the work, the notes of the research and the archive are for
# the people of the project, and they keep their numbers.
while IFS= read -r published_doc; do
  [ -n "$published_doc" ] || continue
  case "$published_doc" in
    docs/plans/*|docs/research/*|docs/superpowers/*|docs/.archive/*) continue ;;
    # The notes of the releases are the history of the project: they say
    # what was true at the moment of the release, and a release that is
    # rewritten is a release that never happened.
    docs/changelog/posts/*) continue ;;
  esac
  case " ${EXISTING[*]} " in
    *" $published_doc "*) continue ;;
  esac
  EXISTING+=("$published_doc")
done < <(find docs -name '*.md' -type f 2>/dev/null | sort)

# The hits are collected in a file: a pipeline would put the counting loop in
# a subshell, and the failure count would never reach the parent shell.
HITS_FILE="$(mktemp)"
trap 'rm -f "$HITS_FILE"' EXIT

# ── 1. No volatile inventory numbers ───────────────────────────────────────
# Each pattern is a number that describes the size of this project. Ports,
# language versions, file names and CVE identifiers are deliberately absent:
# those are identifiers, not inventory, and they do not go stale.
#
# The pattern list is the enforcement mechanism, so it has to be precise.
# "18 MCP servers" is forbidden; "MCP servers" and "18 MCP" inside a port
# range are not.
declare -a VOLATILE=(
  # shell modules
  '[0-9]+[ -]shell modules'
  '[0-9]+[ -]modules'
  '[0-9]+[ -]модул'
  # tests
  '[0-9]+[ -]tests'
  '[0-9]+[ -]unit files'
  '[0-9]+[ -]unit[ -]*[+][0-9]+[ -]integration'
  '[0-9]+[ -]тест'
  # providers - the trailing boundary keeps "providers.json" out of scope
  '[0-9]+[ -](AI |LLM )?providers([^.]|$)'
  '[0-9]+[ -]провайдер([^.]|$)'
  # MCP / LSP / plugins
  '[0-9]+[ -]MCP[ -]servers'
  '[0-9]+[ -]MCP[ -]серверов'
  '[0-9]+[ -]LSP[ -]servers'
  '[0-9]+[ -]LSP[ -]серверов'
  '[0-9]+[ -]OpenCode plugins'
  # The inventory in a cell of a table: "24 MCP + 21 plugins + 12 LSP".
  #
  # The unit has to be the last thing in the cell, so that a count of
  # something else - a number of roles in a table of people, a number of
  # extensions in a plan - is not mistaken for a count of what this
  # project holds.
  '[|][^|]*[0-9]+[ ]*(MCP|LSP|plugins|modules?|tests?|провайдер|модул|тест)[ ]*[|][ ]*$'
  '[0-9]+[ -]плагинов OpenCode'
  # orchestrator size
  '[0-9]+[ -]line orchestrator'
  '[0-9]+[ -]lines of Bash'
  # The size of the orchestrator. The word "строк" on its own is not an
  # inventory claim: "a file of 400 lines" is a threshold of a tool, and
  # it says nothing about how much of this project there is.
  '[0-9]+[ -]строк[ -](кода|Bash|bash|в оркестраторе|в setup.sh|в модул)'
  # other inventory
  '[0-9]+[ ]*[+]?[ -]checks([^u]|$)'
  '[0-9]+[ ]*[+]?[ -]diagnostics'
  '[0-9]+[ -]deployment profiles'
  '[0-9]+[ -]Deployment Profiles'
  '[0-9]+[ -]CLI[ -]Modes'
  '[0-9]+[ -]-tab'
  # The table form: a count in a cell next to the name of the thing.
  # "| Modules | 42 |" says the same thing as "42 modules" and has to be
  # rejected the same way.
  #
  # The count is matched as a whole cell with a unit or nothing after it, so
  # a control identifier such as "| CC5.2.1 | ..." is not mistaken for a
  # count of providers.
  #
  # The pipe is written as "[|]" and not as an escaped pipe: the awk
  # implementations disagree about what a backslash in an -v value means,
  # and a bracket expression reads the same way everywhere.
  #
  # The same rule applies to every other pattern in this list: no backslash
  # escapes at all. "+" is written as "[+]" for the same reason - an escaped
  # "+" is a literal plus in one awk and a quantifier in another.
  # The count stands next to the unit: "24 MCP | 21 plugins | 12 LSP".
  #
  # The unit and the number are in one cell, so that a number that
  # belongs to another column - the size of a change, the number of the
  # steps of a plan - is not read as a count of what this project holds.
  # The inventory of a table cell, in either order: "24 MCP | 21
  # plugins" and "| Modules | 42 |".
  #
  # The word before the number has to be a whole word, so that "module
  # 53" - which names a file, and a file name is an identifier that
  # does not go stale - is not read as a count.
  '[|][^|]*(modules|tests|providers|mcp servers|lsp servers|plugins|checks)[ ]+[0-9]+[ ]*[|]'
  '[|][ ]*(modules|tests|providers|mcp servers|lsp servers|plugins|checks)[ ]*[|][ ]*[0-9]+[ ]*[|]'
)

for f in "${EXISTING[@]}"; do
  # One grep per file, not one per line per pattern: the pattern list is
  # joined into a single alternation, which turns 30 process spawns per line
  # into one spawn per file.
  #
  # Code fences are skipped: a command line legitimately contains numbers.
  # Tables are NOT skipped - that is where the inventory claims live.
  if [ ! -r "$f" ]; then continue; fi
  # The pattern is brought to the same case as the text it is matched
  # against.
  #
  # The text is lowercased before the match, and a pattern that kept its
  # capitals could never match it: "[0-9]+ lines of Bash" against
  # "4200 lines of bash" is no match. Nine of the patterns were written
  # that way, and every one of them was dead - the gate passed on the
  # claims it was written to reject.
  INLINE_PATTERN="$(IFS='|'; printf '%s' "${VOLATILE[*]}" | tr '[:upper:]' '[:lower:]')"
  # The pattern is passed through the environment, not through -v.
  #
  # -v processes escape sequences in its value, and the awk implementations
  # disagree about which ones: gawk turns "\|" into "|" - which in a POSIX
  # ERE is an empty alternative, so the pattern matches every line - while
  # mawk leaves the value alone. The gate then reports every line of every
  # document as a violation on one machine and passes on another.
  # ENVIRON is handed the value verbatim by every implementation.
  export OI_VOLATILE_PATTERN="$INLINE_PATTERN"
  # awk removes the fenced blocks and reports the offending lines with their
  # numbers, so the message can point at the place that has to change.
  awk '
    /^[[:space:]]*```/ { infence = !infence; next }
    infence { next }
    {
      line = $0
      gsub(/^[[:space:]]+/, "", line)
      if (tolower(line) ~ ENVIRON["OI_VOLATILE_PATTERN"]) { print FILENAME ":" FNR ": " substr(line, 1, 120) }
    }
  ' "$f" > "$HITS_FILE"

  if [ -s "$HITS_FILE" ]; then
    while IFS= read -r hit; do
      prose_violation "$hit"
    done < "$HITS_FILE"
  fi
done
rm -f "$HITS_FILE"

# ── 2. The inventory must stay discoverable ────────────────────────────────
# A reader who wants the exact numbers is told how to obtain them, and the
# command is derived from the code, so it cannot be out of date.
for f in README.md README.ru.md docs/index.en.md docs/index.ru.md; do
  [ -f "$f" ] || continue
  if ! grep -qE 'dev (list|health|doctor)|scripts/audit-module-reachability|dev\.sh (list|health)' "$f"; then
    violation "$f: does not tell the reader how to get the live inventory" \
      "add a pointer to a command that prints the counts from the code"
  fi
done

# ── 2b. The checks of the project are a configuration, and the scripts ────
#
# The gates of the machine are read by the core from src/data/gates.json.
# The configuration names the scripts that exist in the tree, and a gate
# that names a script that is not there makes every work unproved for a
# reason that nobody can fix.
GATES_FILE="src/data/gates.json"
if [ -f "$GATES_FILE" ]; then
  while IFS= read -r gate_script; do
    [ -z "$gate_script" ] && continue
    if [ ! -f "$gate_script" ]; then
      violation "the gate $gate_script is named in $GATES_FILE and the script is not there"
    fi
  done < <(jq -r '.gates[]?.script // empty' "$GATES_FILE" 2>/dev/null)
fi

# ── 3. Structural facts that are not volatile ──────────────────────────────
MCP=$(jq '.mcp | length' opencode.json)
LSP=$(jq '.lsp | length' opencode.json)
PLUGINS=$(jq '.plugin | length' opencode.json)
MODULES=$(find src/lib -maxdepth 1 -name '*.sh' | wc -l | tr -d ' ')
TOTAL=$(find tests/unit tests/integration tests/e2e -maxdepth 1 \( -name '*.sh' -o -name '*.py' \) | wc -l | tr -d ' ')
PROVIDERS=$(jq '.providers | length' src/data/providers.json)
ORCH=$(wc -l < setup.sh | tr -d ' ')
TPL_MCP=$(jq '.mcp | length' src/data/opencode.global.template.json)
TPL_LSP=$(jq '.lsp | length' src/data/opencode.global.template.json)
TPL_PLUGINS=$(jq '.plugin | length' src/data/opencode.global.template.json)
[ "$MCP" = "$TPL_MCP" ]       || violation "MCP registry differs between opencode.json ($MCP) and the template ($TPL_MCP)"
[ "$LSP" = "$TPL_LSP" ]       || violation "LSP registry differs between opencode.json ($LSP) and the template ($TPL_LSP)"
[ "$PLUGINS" = "$TPL_PLUGINS" ] || violation "plugin registry differs between opencode.json ($PLUGINS) and the template ($TPL_PLUGINS)"

# The shape of the configuration has to be the shape OpenCode reads.
#
# "agents" is the key OpenCode 2.4 reads and "agent" is the deprecated
# spelling it ignores. A configuration that used the singular form
# carried no agents at all - no permissions, no models, no prompts - and
# nothing said so: the file looked complete and the agent behaved as if
# none of it was there.
#
# The same is true of "enabled_providers": OpenCode 2.4 does not read it.
# The policy list is what is enforced, so a configuration without one has
# no limit on which provider the agent may call.
for cfg in opencode.json src/data/opencode.global.template.json; do
  [ -f "$cfg" ] || continue
  if jq -e 'has("agent")' "$cfg" >/dev/null 2>&1; then
    violation "$cfg uses the deprecated \"agent\" key — OpenCode 2.4 reads \"agents\" and ignores it"
  fi
  if ! jq -e 'has("agents")' "$cfg" >/dev/null 2>&1; then
    violation "$cfg has no \"agents\" key — the agent configuration would not be read"
  fi
  if ! jq -e 'has("policies")' "$cfg" >/dev/null 2>&1; then
    violation "$cfg has no \"policies\" key — nothing would limit which provider the agent may call"
  fi
  # The permissions of an agent have to be the list of rules OpenCode 2.4
  # reads. The older form - a "permission" object keyed by the kind of
  # action - is not read at all, and a configuration that used it carried
  # no permissions: the agent could do everything.
  if jq -e '[.agents // {} | to_entries[] | select(.value | has("permission"))] | length > 0' "$cfg" >/dev/null 2>&1; then
    violation "$cfg still carries the deprecated \"permission\" form — OpenCode 2.4 reads \"permissions\" and ignores it"
  fi
done

# The configuration of the runner of the pipeline carries the rules of
# the agent and the limit on the providers.
#
# The runner of the pipeline is a machine like any other, and a
# repository that is built there is a repository that could load a
# plugin of its own. A configuration without the rules gave the agent
# everything, and nothing said so.
CI_CFG_TEMPLATE="src/modes/ci.sh"
if [ -f "$CI_CFG_TEMPLATE" ]; then
  if ! grep -q "'action': 'plugin.use'" "$CI_CFG_TEMPLATE"; then
    violation "$CI_CFG_TEMPLATE writes no rule that stops a repository from loading its own plugins"
  fi
  if ! grep -q "'action': 'mcp.use'" "$CI_CFG_TEMPLATE"; then
    violation "$CI_CFG_TEMPLATE writes no rule that stops a repository from loading its own MCP servers"
  fi
  if ! grep -q "'agents': {" "$CI_CFG_TEMPLATE"; then
    violation "$CI_CFG_TEMPLATE writes no agents — the rules of the agent would not be read"
  fi
  if ! grep -q "'policies': \[" "$CI_CFG_TEMPLATE"; then
    violation "$CI_CFG_TEMPLATE writes no policies — nothing would limit which provider the agent may call"
  fi
fi

# The capability registry has to agree with the routing registry.
#
# A route that is in the registry of what the machine can do, but not in
# the registry of what the machine can call, is a route the router will
# recommend and the machine will refuse. The other way round is worse: a
# route the machine can call but that the router knows nothing about is
# a route that never gets chosen.
if [ -f src/data/model-capabilities.json ]; then
  for route_name in $(jq -r '.models | keys[]' src/data/model-capabilities.json); do
    provider="${route_name%%/*}"
    short="${route_name#*/}"
    # The route has to be one the machine can actually call: the model
    # has to be in the routing registry or in the provider catalogue,
    # and the provider has to be a known one.
    if ! jq -e --arg m "$short" '.cost_table | to_entries | any(.key | endswith("/" + $m) or . == $m)' src/data/routing.json >/dev/null 2>&1 \
       && ! jq -e --arg p "$provider" --arg m "$short" '
             ((.providers // {}) | to_entries | any(.key == $p and ((.value.models // []) | any(. == $m))))
             or ((.token_plans // {}) | to_entries | any(.key == $p and ((.value.models // []) | any(. == $m))))
           ' src/data/providers.json >/dev/null 2>&1; then
      violation "the capability registry names $route_name, which neither the routing registry nor the provider catalogue has"
    fi
  done
fi

# enabled_providers must exist in the provider catalog.
for prov in $(jq -r '.enabled_providers[]?' opencode.json); do
  if ! jq -e --arg p "$prov" '.providers | has($p)' src/data/providers.json >/dev/null 2>&1 \
     && ! jq -e --arg p "$prov" '.token_plans | has($p)' src/data/providers.json >/dev/null 2>&1 \
     && ! jq -e --arg p "$prov" '.provider | has($p)' opencode.json >/dev/null 2>&1; then
    violation "enabled_provider '$prov' has no entry in providers.json or opencode.json.provider" \
      "add the provider to the catalog or remove it from enabled_providers"
  fi
done

# A task route must name a model of the provider it routes through.
ROUTING_BAD=$(jq -r '.task_routing | to_entries[] | select(.value.provider != null and .value.model != null) | "\(.value.provider)|\(.value.model)"' src/data/routing.json 2>/dev/null \
  | awk -F'|' '$1 == "minimax-coding-plan" && $2 !~ /^MiniMax/ {print}' | wc -l | tr -d ' ')
[ "$ROUTING_BAD" -eq 0 ] || violation "routing.json: ${ROUTING_BAD} task route(s) point minimax-coding-plan at a non-MiniMax model" \
  "name a model that belongs to the provider the route uses"

# ── 4. The machine-readable manifest must agree with the code ────────────
# platform-manifest.json is consumed by tooling, not read by a human, so its
# counts are a contract rather than prose. The rule is the opposite of the
# one above: the manifest may carry counts, but they must be true.
if [ -f src/data/platform-manifest.json ]; then
  MAN_VERSION=$(jq -r '.version // ""' src/data/platform-manifest.json)
  PKG_VERSION=$(jq -r '.version' package.json)
  [ "$MAN_VERSION" = "$PKG_VERSION" ] || violation "platform-manifest version '$MAN_VERSION' != package.json '$PKG_VERSION'" \
    "align the manifest version with the canonical one"

  MAN_MODULES=$(jq -r '.modules.count // empty' src/data/platform-manifest.json)
  MAN_TESTS=$(jq -r '.tests.test_files // empty' src/data/platform-manifest.json)
  MAN_PROVIDERS=$(jq -r '.providers.total // empty' src/data/platform-manifest.json)
  MAN_MCP=$(jq -r '.mcp_servers // empty' src/data/platform-manifest.json)
  MAN_MCP_ACTIVE=$(jq -r '.mcp_servers_active // empty' src/data/platform-manifest.json)
  MAN_LSP=$(jq -r '.lsp_servers // empty' src/data/platform-manifest.json)
  MAN_PLUGINS=$(jq -r '.plugins // empty' src/data/platform-manifest.json)
  MAN_ORCH=$(jq -r '.orchestrator_lines // empty' src/data/platform-manifest.json)
  MAN_FORGES=$(jq -r '.forges.total // empty' src/data/platform-manifest.json)

  FORGES=0
  if [ -f src/data/forges.json ]; then
    FORGES=$(jq -r '.forges | length // 0' src/data/forges.json 2>/dev/null || echo 0)
  fi
  [ -z "$MAN_FORGES" ] || [ "$MAN_FORGES" = "$FORGES" ] || violation "platform-manifest forges.total
    '$MAN_FORGES' != '$FORGES' — the manifest is a contract: regenerate it from the code"

  [ -z "$MAN_MODULES" ] || [ "$MAN_MODULES" = "$MODULES" ] || violation "platform-manifest modules '$MAN_MODULES' != '$MODULES'" \
    "the manifest is a contract: regenerate it from the code"
  [ -z "$MAN_TESTS" ] || [ "$MAN_TESTS" = "$TOTAL" ] || violation "platform-manifest test_files '$MAN_TESTS' != '$TOTAL'" \
    "the manifest is a contract: regenerate it from the code"
  [ -z "$MAN_PROVIDERS" ] || [ "$MAN_PROVIDERS" = "$PROVIDERS" ] || violation "platform-manifest providers '$MAN_PROVIDERS' != '$PROVIDERS'" \
    "the manifest is a contract: regenerate it from the code"
  [ -z "$MAN_MCP" ] || [ "$MAN_MCP" = "$MCP" ] || violation "platform-manifest mcp_servers '$MAN_MCP' != '$MCP'" \
    "the manifest is a contract: regenerate it from the code"
  [ -z "$MAN_LSP" ] || [ "$MAN_LSP" = "$LSP" ] || violation "platform-manifest lsp_servers '$MAN_LSP' != '$LSP'" \
    "the manifest is a contract: regenerate it from the code"
  [ -z "$MAN_PLUGINS" ] || [ "$MAN_PLUGINS" = "$PLUGINS" ] || violation "platform-manifest plugins '$MAN_PLUGINS' != '$PLUGINS'" \
    "the manifest is a contract: regenerate it from the code"
  [ -z "$MAN_ORCH" ] || [ "$MAN_ORCH" = "$ORCH" ] || violation "platform-manifest orchestrator_lines '$MAN_ORCH' != '$ORCH'" \
    "the manifest is a contract: regenerate it from the code"
fi

if [ "$FAIL" -ne 0 ]; then
  echo "doc-counts: FAIL ($FAIL violation(s))" >&2
  echo "The prose must state what the project does, not how much of it there is." >&2
  exit 1
fi

echo "doc-counts: OK (no volatile inventory numbers in the user-facing texts; structural checks pass)"
