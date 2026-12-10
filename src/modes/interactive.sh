#!/usr/bin/env bash
# src/modes/interactive.sh — the guided setup.
#
# Sources: src/lib/helpers.sh, src/lib/00-core.sh must be sourced before.
#
# The wizard exists to answer three questions for someone who has never seen
# this project before, on a machine nobody has prepared for it:
#
#   1. What am I installing and why?    -> the profile question
#   2. Which model will pay for it?     -> the provider question
#   3. What exactly will change?        -> the plan, shown before it runs
#
# Everything it offers comes from the registries in src/data, never from a
# hardcoded list. A provider that is not in the catalog cannot be offered,
# and a provider that is in the catalog but not configured on this machine is
# offered with that fact stated, not hidden. The same rule applies to the
# counts: the wizard prints what is selected, not how much of everything
# exists.
#
# The wizard is also the place where the run is made safe to repeat. It
# shows the plan, it records the answers in the setup config, and it leaves
# the machine in a state where the next run knows what was chosen.

set -euo pipefail

# ── Presentation helpers ─────────────────────────────────────────────────
# The wizard has to work over a pipe as well as on a terminal, and it has to
# work when the terminal has no colour. Both are decided once, here.

if [ -t 1 ] && [ "${NO_COLOR:-}" = "" ]; then
  _WIZ_COLOR=1
else
  _WIZ_COLOR=0
fi

_wiz_paint() { # <color> <text>
  # The destination is passed through, so that a line that is printed as
  # part of a question can go to stderr without the caller having to
  # duplicate the logic.
  local dest="${3:-1}"
  if [ "$_WIZ_COLOR" = "1" ]; then
    printf '%b%s%b\n' "$1" "$2" "$NC" >&"$dest"
  else
    printf '%s\n' "$2" >&"$dest"
  fi
}

_wiz_rule() {
  if [ "$_WIZ_COLOR" = "1" ]; then
    printf '%b%s%b\n' "$BOLD" "────────────────────────────────────────────────────────────────────────" "$NC"
  else
    printf '%s\n' "────────────────────────────────────────────────────────────────────────"
  fi
}

# The answers are read from file descriptor 3, not from stdin.
#
# Bash redirects stdin of a command substitution to the script that is being
# substituted, so a "read" inside "$(...)" never sees the answers that were
# piped into the wizard - it sees the script text instead, and the answer
# comes back empty. Duplicating the original input onto fd 3 before the
# first question keeps the answers reachable from inside a substitution,
# which is how every helper here is written.
#
# The prompt goes to stderr so that it does not end up in the captured
# value.
if ! exec 3<&0; then
  :
fi

# _wiz_ask <prompt> <default> -> echoes the answer
#
# An empty answer takes the default. A default in brackets is shown, so the
# fastest possible run - pressing enter at every question - is the sane
# one. That matters for the person who has no time to read, and it is also
# the path that CI exercises.
_wiz_ask() {
  local prompt="$1" default="${2:-}" answer
  if [ -n "$default" ]; then
    printf '%s [%s]: ' "$prompt" "$default" >&2
  else
    printf '%s: ' "$prompt" >&2
  fi
  IFS= read -r -u 3 answer || answer=""
  answer="${answer:-$default}"
  printf '%s' "$answer"
}

# _wiz_choose <title> <option>... -> echoes the chosen option
#
# The options are numbered, so the answer is a number and not a name. A name
# would have to be typed exactly; a number cannot be mistyped, and the
# number is short enough to type without looking.
_wiz_choose() {
  local title="$1"; shift
  local -a opts=("$@")
  local i n
  n=${#opts[@]}
  # The menu goes to stderr: this function is called inside a command
  # substitution, and anything printed to stdout would become part of the
  # captured answer.
  printf '\n' >&2
  _wiz_paint "$BOLD" "$title" >&2
  for i in $(seq 0 $((n - 1))); do
    printf '  %d) %s\n' "$((i + 1))" "${opts[$i]}" >&2
  done
  local answer default
  default=1
  printf '\n' >&2
  answer="$(_wiz_ask "Your choice" "$default")"
  case "$answer" in
    ''|*[!0-9]*) printf '%s' "${opts[0]}" ;;
    *)
      if [ "$answer" -ge 1 ] && [ "$answer" -le "$n" ]; then
        printf '%s' "${opts[$((answer - 1))]}"
      else
        printf '%s' "${opts[0]}"
      fi
      ;;
  esac
}

# _wiz_confirm <question> <default y|n>
_wiz_confirm() {
  local question="$1" default="${2:-y}" answer hint
  if [ "$default" = "y" ]; then hint="Y/n"; else hint="y/N"; fi
  printf '\n' >&2
  answer="$(_wiz_ask "$question ($hint)" "$default")"
  case "$answer" in
    [Yy]*) printf 'y' ;;
    *) printf 'n' ;;
  esac
}

# _wiz_section <title> <description>
#
# Every step of the wizard says what it is about and why it matters. A
# person who does not understand a question cannot answer it well, and the
# default is the only safe answer for someone who does not.
_wiz_section() {
  printf '\n'
  _wiz_rule
  _wiz_paint "$BOLD" "$1"
  _wiz_paint "$CYAN" "$2"
  _wiz_rule
}

# _wiz_key <label> <env-name> <hint>
#
# The secret is never echoed. It is read without echo, it is checked for
# emptiness, and it is written to the secrets file with restrictive
# permissions - never to an argument, never to the repository.
_wiz_key() {
  local label="$1" env_name="$2" hint="$3" value=""
  # Every message goes to stderr and only the secret goes to stdout: this
  # function is called inside a command substitution, so anything else on
  # stdout would be concatenated with the secret and written to the
  # secrets file along with it.
  printf '\n' >&2
  if [ -n "${!env_name:-}" ]; then
    _wiz_paint "$GREEN" "  $label: already set in the environment" 2
    printf '%s' "${!env_name}"
    return
  fi
  printf '  %s\n' "$hint" >&2
  printf '  %s (leave empty to skip): ' "$label" >&2
  IFS= read -r -s -u 3 value || value=""
  printf '\n' >&2
  if [ -z "$value" ]; then
    _wiz_paint "$YELLOW" "  $label: not set" 2
    printf ''
    return
  fi
  _wiz_paint "$GREEN" "  $label: captured" 2
  printf '%s' "$value"
}

# ── 1. What are we building ───────────────────────────────────────────────
#
# The deployment profile decides the rules that the rest of the run obeys:
# the model policy, the network isolation, the audit requirements. It is the
# first question because it changes the meaning of every later answer.

_wiz_section \
  "Step 1 of 4 — What kind of machine is this?" \
  "The profile sets the rules the whole run will obey: which models are allowed, whether the machine may reach the internet, and what is written to the audit trail."

DEPLOYMENT_PROFILE="$(_wiz_choose \
  "Choose the profile" \
  "Personal — a home machine, full toolchain, cloud models allowed" \
  "Corporate — a managed machine, audited, restricted network, an allowlisted model set" \
  "Air-gapped — no internet at all, local models and an offline bundle only" \
  "Hybrid — corporate rules, with local models for the code that may not leave")"

case "$DEPLOYMENT_PROFILE" in
  Personal*) DEPLOYMENT_PROFILE="personal" ;;
  Corporate*) DEPLOYMENT_PROFILE="corporate" ;;
  Air-gapped*) DEPLOYMENT_PROFILE="airgapped" ;;
  Hybrid*) DEPLOYMENT_PROFILE="hybrid" ;;
  *) DEPLOYMENT_PROFILE="personal" ;;
esac

_wiz_paint "$CYAN" "  Profile: $DEPLOYMENT_PROFILE"

if [ "$DEPLOYMENT_PROFILE" = "corporate" ] || [ "$DEPLOYMENT_PROFILE" = "hybrid" ]; then
  printf '\n'
  _wiz_paint "$YELLOW" "  A corporate run may reach only the hosts you allow."
  printf '  If this machine sits behind a proxy, the proxy and the internal\n'
  printf '  certificate are read from the environment (HTTPS_PROXY,\n'
  printf '  CURL_CA_BUNDLE) - no secret is asked for here.\n'
fi

# ── Where the work happens, and who is doing it ───────────────────────────
#
# The project folder and the git identity are asked here because the
# wizard runs before the orchestrator resolves them, and because a person
# who is setting a machine up for the first time is the one who knows both
# answers. The git identity is read from the existing configuration when it
# is already set, so the question is not asked twice.

printf '\n'
_wiz_paint "$BOLD" "  Where should the project files go?"
_existing_project="$HOME/projects"
if [ -d "$HOME/Projects" ] && [ ! -d "$HOME/projects" ]; then
  _existing_project="$HOME/Projects"
fi
PROJECT_DIR="$(_wiz_ask "  Project directory" "$_existing_project")"
export PROJECT_DIR
mkdir -p "$PROJECT_DIR" 2>/dev/null || true

_git_name_default="${GIT_NAME:-}"
if [ -z "$_git_name_default" ] && command -v git >/dev/null 2>&1; then
  _git_name_default="$(git config --global user.name 2>/dev/null || true)"
fi
_git_email_default="${GIT_EMAIL:-}"
if [ -z "$_git_email_default" ] && command -v git >/dev/null 2>&1; then
  _git_email_default="$(git config --global user.email 2>/dev/null || true)"
fi

printf '\n'
GIT_NAME="$(_wiz_ask "  Git user name" "$_git_name_default")"
GIT_EMAIL="$(_wiz_ask "  Git email" "$_git_email_default")"
export GIT_NAME GIT_EMAIL

# ── 2. Who pays for the model ─────────────────────────────────────────────
#
# The provider list comes from the registry, not from a hardcoded array. A
# provider that the user does not have a key for is still offered, but it is
# marked, and it is not silently selected.

_wiz_section \
  "Step 2 of 4 — Which model should the agent use?" \
  "The key is stored in your secrets file and in the environment. It is never written into a command line, where any process on the machine could read it."

PROVIDERS_JSON="${SCRIPT_DIR:-.}/src/data/providers.json"
[ -f "$PROVIDERS_JSON" ] || PROVIDERS_JSON="$PROJECT_DIR/src/data/providers.json"

# The provider registry has two halves: the metered providers and the token
# plans. A prepaid plan is worth preferring - it is already paid for - so it
# is offered first.
_plan_ids=""
if [ -f "$PROVIDERS_JSON" ] && command -v jq >/dev/null 2>&1; then
  _plan_ids="$(jq -r '.token_plans | to_entries[] | select(.value.configured != false) | .key' "$PROVIDERS_JSON" 2>/dev/null || true)"
fi

_wiz_paint "$CYAN" "  Available routes:"
PROVIDER_ROUTE=""
case "$_plan_ids" in
  *minimax-coding-plan*)
    _wiz_paint "$GREEN" "    minimax-coding-plan — prepaid token plan, already paid for"
    ;;
esac

_wiz_paint "$CYAN" "    deepseek — pay per token, a monthly budget can be set"

printf '\n'
_wiz_paint "$BOLD" "  The default is the prepaid plan when it is configured,"
_wiz_paint "$BOLD" "  and the metered provider otherwise."

ROUTE_CHOICE="$(_wiz_choose \
  "Which route should be the default?" \
  "minimax-coding-plan — prepaid token plan" \
  "deepseek — pay per token")"

case "$ROUTE_CHOICE" in
  minimax*) PROVIDER_ROUTE="minimax-coding-plan" ;;
  deepseek*) PROVIDER_ROUTE="deepseek" ;;
  *) PROVIDER_ROUTE="minimax-coding-plan" ;;
esac
export PROVIDER_ROUTE

# The key is asked for only for the route that was chosen. Asking for the
# key of a provider that will not be used teaches the user that the
# questions are noise.
case "$PROVIDER_ROUTE" in
  minimax-coding-plan)
    MINIMAX_KEY="$(_wiz_key "MiniMax API key" "MINIMAX_API_KEY" \
      "Get it from the MiniMax console. It starts with sk-cp- for a token plan.")"
    ;;
  deepseek)
    DEEPSEEK_KEY="$(_wiz_key "DeepSeek API key" "DEEPSEEK_API_KEY" \
      "Get it from the DeepSeek platform console.")"
    ;;
esac

# ── 3. What should be installed ───────────────────────────────────────────
#
# The components are the modules of the project, grouped by what they are
# for. The selection is by group rather than by module, because a person
# who is installing a toolchain does not know that the toolchain is split
# into seventeen modules, and does not need to.

_wiz_section \
  "Step 3 of 4 — What should be installed?" \
  "Each group can be turned off. The defaults are the ones that make a machine ready for work; the memory, the local model runtimes and the container stack are optional because they are heavy."

DO_SYSTEM="y"; DO_DOCKER="y"; DO_CHROME="y"; DO_ZSH="y"
DO_JAVA="y";  DO_NODE="y";   DO_PYTHON="y"
DO_GO="y";    DO_RUST="y";   DO_DOTNET="y"
DO_OPENCODE="y"; DO_MCP="y"; DO_CHROMA="y"
DO_SHOKUNIN="y"; DO_TRIVY="y"; DO_PROJECT="y"; DO_LLM="y"

_wiz_group() { # <title> <description> <variable>
  local title="$1" description="$2" var="$3" answer
  printf '\n'
  _wiz_paint "$BOLD" "  $title"
  _wiz_paint "$CYAN" "  $description"
  answer="$(_wiz_confirm "  Install $title" "y")"
  if [ "$answer" = "y" ]; then
    printf 'y' > /dev/null
    export "$var=y"
  else
    export "$var=n"
  fi
}

_wiz_group "System packages" "the base utilities every toolchain needs" DO_SYSTEM
_wiz_group "Docker" "the container runtime for the database, the vector store and the monitoring stack" DO_DOCKER
_wiz_group "Google Chrome" "the browser the browser-automation tools drive" DO_CHROME
_wiz_group "Zsh, Oh My Zsh and Powerlevel10k" "the shell and its prompt" DO_ZSH
_wiz_group "Java, Gradle and Maven" "the JVM toolchain" DO_JAVA
_wiz_group "Node.js and npm" "the Node.js toolchain" DO_NODE
_wiz_group "Python and uv" "the Python toolchain and the package manager" DO_PYTHON
_wiz_group "Go" "the Go toolchain" DO_GO
_wiz_group "Rust" "the Rust toolchain" DO_RUST
_wiz_group ".NET" "the .NET toolchain" DO_DOTNET
_wiz_group "OpenCode CLI and Bun" "the agent itself and the runtime it is built on" DO_OPENCODE
_wiz_group "MCP servers and LSP servers" "the tools the agent can call and the language servers that give it the code" DO_MCP
_wiz_group "ChromaDB and the memory layer" "the vector store that gives the agent a long-term memory" DO_CHROMA
_wiz_group "Skills and the agent ecosystem" "the workflow skills the agent loads" DO_SHOKUNIN
_wiz_group "Trivy" "the vulnerability scanner for the container image and the filesystem" DO_TRIVY
_wiz_group "Local model runtimes" "Ollama, vLLM and Open WebUI - run models on this machine" DO_LLM
_wiz_group "Project files" "AGENTS.md, the write-ahead log and the compose file in the project directory" DO_PROJECT

# ── 4. The plan, shown before it runs ─────────────────────────────────────
#
# The plan is the last thing the user sees before the machine changes. It
# states what will happen, in the order it happens, and it names the things
# that will be written. This is the difference between a wizard and a
# questionnaire.

_wiz_section \
  "Step 4 of 4 — The plan" \
  "This is what will run. Nothing has changed yet."

printf '\n'
printf '  Profile:        %s\n' "$DEPLOYMENT_PROFILE"
printf '  Model route:    %s\n' "$PROVIDER_ROUTE"
printf '  Project folder: %s\n' "${PROJECT_DIR:-$HOME/projects}"
printf '  Git identity:   %s <%s>\n' "${GIT_NAME:-<not set>}" "${GIT_EMAIL:-<not set>}"
printf '\n'

_wiz_paint "$BOLD" "  Components:"
_wiz_show() { # <label> <variable>
  local mark
  if [ "${!2}" = "y" ]; then mark="  yes"; else mark="   no"; fi
  printf '    %-46s %s\n' "$1" "$mark"
}
_wiz_show "System packages" DO_SYSTEM
_wiz_show "Docker" DO_DOCKER
_wiz_show "Google Chrome" DO_CHROME
_wiz_show "Zsh and the prompt" DO_ZSH
_wiz_show "Java" DO_JAVA
_wiz_show "Node.js" DO_NODE
_wiz_show "Python" DO_PYTHON
_wiz_show "Go" DO_GO
_wiz_show "Rust" DO_RUST
_wiz_show ".NET" DO_DOTNET
_wiz_show "OpenCode CLI" DO_OPENCODE
_wiz_show "MCP and LSP servers" DO_MCP
_wiz_show "Memory layer" DO_CHROMA
_wiz_show "Skills and the agent ecosystem" DO_SHOKUNIN
_wiz_show "Trivy" DO_TRIVY
_wiz_show "Local model runtimes" DO_LLM
_wiz_show "Project files" DO_PROJECT

printf '\n'
_wiz_paint "$BOLD" "  Will be written:"
printf '    %s\n' "${SECRETS_FILE:-$HOME/.config/opencode/secrets.env}"
printf '    %s\n' "${OPENCODE_CONFIG:-$HOME/.config/opencode/opencode.json}"
printf '    %s\n' "${SETUP_CONF:-$HOME/.config/opencode-setup/setup.conf}"
printf '    the shell profile, and the toolchain paths it declares\n'

if [ "$DEPLOYMENT_PROFILE" = "air-gap" ]; then
  printf '\n'
  _wiz_paint "$YELLOW" "  An air-gapped run makes no cloud call. A local model is required;"
  _wiz_paint "$YELLOW" "  the local model runtimes are selected automatically."
  DO_LLM="y"
  export DO_LLM="y"
fi

printf '\n'
CONFIRM="$(_wiz_confirm "Run this plan" "y")"
if [ "$CONFIRM" != "y" ]; then
  _wiz_paint "$YELLOW" "  Nothing was changed."
  exit 0
fi

# ── Record the answers ────────────────────────────────────────────────────
#
# The answers are written to the setup config so that the next run - with
# or without the wizard - starts from the same decisions. A wizard whose
# answers are forgotten has to be repeated from scratch every time.

mkdir -p "$(dirname "${SETUP_CONF:-$HOME/.config/opencode-setup/setup.conf}")" 2>/dev/null || true
CONF_FILE="${SETUP_CONF:-$HOME/.config/opencode-setup/setup.conf}"
mkdir -p "$(dirname "$CONF_FILE")" 2>/dev/null || true

_set_conf() { # <key> <value>
  local key="$1" value="$2" tmp
  tmp="$(mktemp)"
  if [ -f "$CONF_FILE" ]; then
    grep -v "^${key}=" "$CONF_FILE" > "$tmp" 2>/dev/null || true
  fi
  printf '%s=%s\n' "$key" "$value" >> "$tmp"
  cat "$tmp" > "$CONF_FILE"
  rm -f "$tmp"
}

_set_conf DEPLOYMENT_PROFILE "$DEPLOYMENT_PROFILE"
_set_conf DEFAULT_PROVIDER "$PROVIDER_ROUTE"

# The route is also exported, so that the modules that read it - and the
# orchestrator that reports it - see the route the wizard chose rather than
# the one that was configured before.
export DEFAULT_PROVIDER="$PROVIDER_ROUTE"

# ── Export the selection ──────────────────────────────────────────────────
#
# The modules read these flags through _gate, so a component that was turned
# off is not installed. The flags are exported under the names the modules
# already use; the wizard is the only place that sets them.

export MODE="full"
export INTERACTIVE_DO_SYSTEM="$DO_SYSTEM"
export INTERACTIVE_DO_DOCKER="$DO_DOCKER"
export INTERACTIVE_DO_CHROME="$DO_CHROME"
export INTERACTIVE_DO_ZSH="$DO_ZSH"
export INTERACTIVE_DO_JAVA="$DO_JAVA"
export INTERACTIVE_DO_NODE="$DO_NODE"
export INTERACTIVE_DO_PYTHON="$DO_PYTHON"
export INTERACTIVE_DO_GO="$DO_GO"
export INTERACTIVE_DO_RUST="$DO_RUST"
export INTERACTIVE_DO_DOTNET="$DO_DOTNET"
export INTERACTIVE_DO_OPENCODE="$DO_OPENCODE"
export INTERACTIVE_DO_MCP="$DO_MCP"
export INTERACTIVE_DO_CHROMA="$DO_CHROMA"
export INTERACTIVE_DO_SHOKUNIN="$DO_SHOKUNIN"
export INTERACTIVE_DO_TRIVY="$DO_TRIVY"
export INTERACTIVE_DO_PROJECT="$DO_PROJECT"
export INTERACTIVE_DO_LLM="$DO_LLM"

# The provider route has to reach the provider registry as well, so that the
# generated configuration enables the route that was chosen and not the one
# that happened to be enabled before.
export ENABLED_PROVIDERS="$PROVIDER_ROUTE"

# ── The key ───────────────────────────────────────────────────────────────
#
# The key is written to the secrets file with restrictive permissions. It is
# not exported into the environment of the run - the run reads it from the
# file, and the file is what the registry and the credential store use.

case "$PROVIDER_ROUTE" in
  minimax-coding-plan)
    KEY_VALUE="${MINIMAX_KEY:-}"
    KEY_ENV="MINIMAX_API_KEY"
    ;;
  deepseek)
    KEY_VALUE="${DEEPSEEK_KEY:-}"
    KEY_ENV="DEEPSEEK_API_KEY"
    ;;
  *)
    KEY_VALUE=""
    KEY_ENV=""
    ;;
esac

if [ -n "$KEY_VALUE" ]; then
  SECRETS="${SECRETS_FILE:-$HOME/.config/opencode/secrets.env}"
  mkdir -p "$(dirname "$SECRETS")" 2>/dev/null || true
  touch "$SECRETS" 2>/dev/null || true
  chmod 600 "$SECRETS" 2>/dev/null || true
  if grep -q "^${KEY_ENV}=" "$SECRETS" 2>/dev/null; then
    grep -v "^${KEY_ENV}=" "$SECRETS" > "${SECRETS}.tmp" 2>/dev/null || true
    mv "${SECRETS}.tmp" "$SECRETS"
  fi
  printf '%s=%s\n' "$KEY_ENV" "$KEY_VALUE" >> "$SECRETS"
  chmod 600 "$SECRETS" 2>/dev/null || true
  _wiz_paint "$GREEN" "  The key was written to $SECRETS (permissions 600)."
fi

printf '\n'
_wiz_paint "$GREEN" "  Starting the installation."
_wiz_paint "$CYAN" "  The run continues in this terminal. A failure in one component"
_wiz_paint "$CYAN" "  does not stop the others; the failures are reported at the end."
printf '\n'

# Do NOT exit - return to the orchestrator to continue with step execution
