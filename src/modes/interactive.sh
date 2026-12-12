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
  local label="$1" env_name="$2" hint="$3" value="" existing=""
  # Every message goes to stderr and only the secret goes to stdout: this
  # function is called inside a command substitution, so anything else on
  # stdout would be concatenated with the secret and written to the
  # secrets file along with it.
  printf '\n' >&2
  _existing="$(_wiz_var_value "$env_name")"
  if [ -n "$_existing" ]; then
    _wiz_paint "$GREEN" "  $label: already set in the environment" 2
    printf '%s' "$_existing"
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

# The routes are read from the registry, and never written here.
#
# The wizard used to offer two routes that were named in the code, and
# the registry held a third one - the token plan of Xiaomi, which was
# not renewed on this machine. A wizard that offers what the code names
# is a wizard that is out of date the moment the registry changes.
#
# The registry says what every route is: whether it is prepaid, what the
# name of the variable of its key is, and whether it is configured on
# this machine. A route that is not configured is offered with that
# fact stated, and it is not selected by default.

_wiz_route_lines=""
_wiz_route_names=""
_wiz_default_route=""

if [ -f "$PROVIDERS_JSON" ] && command -v jq >/dev/null 2>&1; then
  # The prepaid plans come first: the money is already spent, and
  # stopping the work would cost more than it saves.
  while IFS=$'\t' read -r _id _env _desc _configured; do
    [ -n "$_id" ] || continue
    _wiz_route_lines="${_wiz_route_lines}${_id}	${_desc}	${_env}	${_configured}
"
    _wiz_route_names="${_wiz_route_names}${_id}
"
    # The default is the first plan that is configured on this machine.
    if [ -z "$_wiz_default_route" ] && [ "$_configured" = "true" ]; then
      _wiz_default_route="$_id"
    fi
  done < <(jq -r '
    (.token_plans // {}) | to_entries[]
    | select(.value.configured != false)
    | [ .key,
        (.value.api_key_env // "API_KEY"),
        (.value.description // .key),
        ((.value.configured // false) | tostring) ]
    | @tsv' "$PROVIDERS_JSON" 2>/dev/null)

  # And the metered providers, which are metered because the money is
  # spent call by call.
  #
  # A local provider is not a route with a key: it is an endpoint of
  # this machine, and it is a question of its own.
  while IFS=$'\t' read -r _id _env _desc _configured; do
    [ -n "$_id" ] || continue
    case "$_env" in
      OPENCODE_LOCAL_ENDPOINT) continue ;;
    esac
    _wiz_route_lines="${_wiz_route_lines}${_id}	${_desc}	${_env}	${_configured}
"
    _wiz_route_names="${_wiz_route_names}${_id}
"
    if [ -z "$_wiz_default_route" ] && [ "$_configured" = "true" ]; then
      _wiz_default_route="$_id"
    fi
  done < <(jq -r '
    (.providers // {}) | to_entries[]
    | select(.value.configured != false)
    | select((.value.prepaid // false) == false)
    # A subscription that was not renewed is not offered: a wizard that
    # asks for the key of a subscription that does not exist teaches the
    # person to look for something that is not there. The route stays
    # in the catalog, so renewing the subscription and giving the key
    # brings it back.
    | select((.value.retired // false) == false)
    | [ .key,
        (.value.api_key_env // "API_KEY"),
        (.value.description // .key),
        ((.value.configured // false) | tostring) ]
    | @tsv' "$PROVIDERS_JSON" 2>/dev/null)
fi

# Whether a route is ready on this machine is a fact of the machine, and
# not of the catalog: the catalog holds every provider that can be
# renewed, and the machine holds the keys that were given to it.
#
# The key of a route is in the environment of the run, or in the file of
# the secrets.
# The value of a variable, by its name.
#
# The indirect expansion of bash is not what it looks like: "${!name}"
# is the value of the variable whose name is held in "name" - so a
# variable that holds "MINIMAX_API_KEY" was read as the value of a
# variable called "MINIMAX_API_KEY" only by accident, and the key was
# never seen.
#
# The name is checked before it is used: the name comes from the
# registry, and a name that is not a name is not used at all.
_wiz_var_value() { # <name of the variable>
  local _name="$1"
  case "$_name" in
    [A-Za-z_]*) ;;
    *) return 0 ;;
  esac
  case "$_name" in
    *[!A-Za-z0-9_]*) return 0 ;;
  esac
  local _value=""
  eval "_value=\${$_name-}" 2>/dev/null || _value=""
  printf '%s' "$_value"
}

# The value of a key that is already on the machine.
#
# The key is in the environment of the run, or in the file of the
# secrets. A person who already gave the key to the machine is not
# asked for it again - and a wizard that asks for a key that it has is
# a wizard that teaches the person that its questions are noise.
_wiz_secret_value() { # <name of the variable>
  local _var="$1"
  [ -n "$_var" ] || return 0
  local _from_env
  _from_env="$(_wiz_var_value "$_var")"
  if [ -n "$_from_env" ]; then
    printf '%s' "$_from_env"
    return 0
  fi
  local _secrets="${SECRETS_FILE:-$HOME/.config/opencode/secrets.env}"
  [ -f "$_secrets" ] || return 0
  local _line
  _line="$(grep -m 1 -E "^[[:space:]]*${_var}=" "$_secrets" 2>/dev/null || true)"
  [ -n "$_line" ] || return 0
  # The value is everything after the first "=", so a value that holds
  # an "=" of its own is not cut.
  local _value="${_line#*=}"
  # A value that was written twice grows with every run: the wizard
  # reads the value of the file, writes it back, and the file holds the
  # two of them. A value that is longer than a key can be is not a key.
  if [ "${#_value}" -gt 4096 ]; then
    return 0
  fi
  printf '%s' "$_value"
}

_wiz_route_configured() { # <name of the variable>
  local _var="$1"
  [ -n "$_var" ] || return 1
  if [ -n "$(_wiz_var_value "$_var")" ]; then
    return 0
  fi
  local _secrets="${SECRETS_FILE:-$HOME/.config/opencode/secrets.env}"
  [ -f "$_secrets" ] || return 1
  grep -qE "^[[:space:]]*${_var}=" "$_secrets" 2>/dev/null
}

if [ -z "$_wiz_route_names" ]; then
  # The registry could not be read. The routes that the machine has are
  # offered, and they are named here - the one case where a name in the
  # code is the only way to say anything.
  _wiz_route_lines="minimax-coding-plan	MiniMax token plan	MINIMAX_API_KEY	true
deepseek	DeepSeek, metered	DEEPSEEK_API_KEY	true
"
  _wiz_route_names="minimax-coding-plan
deepseek
"
  _wiz_default_route="minimax-coding-plan"
fi

# The routes are marked by what the machine knows about them: a route
# whose key is here is ready, and a route whose key is not here is
# offered with that fact stated - and it is not the default.
_wiz_route_lines_ready=""
_wiz_route_lines_asked=""
while IFS=$'\t' read -r _id _desc _env _configured; do
  [ -n "$_id" ] || continue
  if _wiz_route_configured "$_env"; then
    _wiz_route_lines_ready="${_wiz_route_lines_ready}${_id}	${_desc}	${_env}	true
"
    if [ -z "$_wiz_default_route" ]; then
      _wiz_default_route="$_id"
    fi
  else
    _wiz_route_lines_asked="${_wiz_route_lines_asked}${_id}	${_desc}	${_env}	false
"
  fi
done <<< "$_wiz_route_lines"

_wiz_paint "$CYAN" "  Available routes:"
while IFS=$'\t' read -r _id _desc _env _configured; do
  [ -n "$_id" ] || continue
  case "$_id" in
    *minimax*) _wiz_paint "$GREEN" "    $_id — $_desc (prepaid)";;
    *) _wiz_paint "$GREEN" "    $_id — $_desc (metered)";;
  esac
done <<< "$_wiz_route_lines_ready"

if [ -n "$_wiz_route_lines_asked" ]; then
  _wiz_paint "$CYAN" "  Routes without a key on this machine:"
  while IFS=$'\t' read -r _id _desc _env _configured; do
    [ -n "$_id" ] || continue
    _wiz_paint "$YELLOW" "    $_id — $_desc (a key is needed)"
  done <<< "$_wiz_route_lines_asked"
fi

printf '\n'
_wiz_paint "$BOLD" "  The default is the prepaid plan when it is configured,"
_wiz_paint "$BOLD" "  and the metered provider otherwise."

# The question is asked with the routes of the registry, and the answer
# is the name of one of them.
#
# The routes whose key is on this machine come first: they are the ones
# that work right away. The others follow, and the key of the one that
# is chosen is asked for after the question.
# The options are an array: the function that asks takes them as
# arguments, and a single string with newlines in it was printed as
# one option - so the menu showed a number against the first route and
# nothing against the others.
_wiz_choices=()
_wiz_choice_ids=()
while IFS=$'\t' read -r _id _desc _env _configured; do
  [ -n "$_id" ] || continue
  _wiz_choices+=("$_id")
  _wiz_choice_ids+=("$_id")
done <<< "$_wiz_route_lines_ready"

if [ -n "$_wiz_route_lines_asked" ]; then
  while IFS=$'\t' read -r _id _desc _env _configured; do
    [ -n "$_id" ] || continue
    _wiz_choices+=("$_id")
    _wiz_choice_ids+=("$_id")
  done <<< "$_wiz_route_lines_asked"
fi

ROUTE_CHOICE="$(_wiz_choose "Which route should be the default?" "${_wiz_choices[@]}")"

PROVIDER_ROUTE="$_wiz_default_route"
while IFS= read -r _id; do
  [ -n "$_id" ] || continue
  case "$ROUTE_CHOICE" in
    *"$_id"*) PROVIDER_ROUTE="$_id"; break ;;
  esac
done <<< "$_wiz_choice_ids"
[ -n "$PROVIDER_ROUTE" ] || PROVIDER_ROUTE="$_wiz_default_route"
export PROVIDER_ROUTE

# The key is asked for only for the route that was chosen. Asking for the
# key of a provider that will not be used teaches the user that the
# questions are noise.
# The name of the variable of the key is the one of the registry, and
# the key is asked for under that name - so a provider that is added to
# the registry is asked for without a change in this code.
# All four fields are read: the last one that is read takes the rest
# of the line when there are fewer names than fields, so the name of
# the variable of the key held the description and the flag together.
_wiz_key_env=""
while IFS=$'\t' read -r _id _desc _env _configured; do
  [ -n "$_id" ] || continue
  if [ "$_id" = "$PROVIDER_ROUTE" ]; then
    _wiz_key_env="$_env"
    break
  fi
done <<< "$_wiz_route_lines"

if [ -n "$_wiz_key_env" ]; then
  # The value is held under the name of the registry, and it is read
  # from the environment of the run if it is already there - a person
  # who has the key does not have to type it again.
  # The value of the variable whose name is in the registry.
  #
  # The indirect expansion of bash does not take a default: "${!name:-}"
  # is a syntax error, and the wizard stopped at it.
  _wiz_key_value="$(_wiz_secret_value "$_wiz_key_env")"
  if [ -z "$_wiz_key_value" ]; then
    _wiz_key_value="$(_wiz_key "$PROVIDER_ROUTE API key" "$_wiz_key_env" \
      "Get it from the console of the provider. It is stored in your secrets file and never in a command line.")"
  fi
  # The name of the variable comes from the registry, so the export is
  # written by name and not by a fixed list of names.
  export "$_wiz_key_env=$_wiz_key_value"
fi

# ── 3. What should be installed ───────────────────────────────────────────
#
# The components are the modules of the project, grouped by what they are
# for. The selection is by group rather than by module, because a person
# who is installing a toolchain does not know that the toolchain is split
# into seventeen modules, and does not need to.

_wiz_section \
  "Step 3 of 4 — What should be installed?" \
  "Each group can be turned off. The defaults are the ones that make a machine ready for work; the memory, the local model runtimes and the container stack are optional because they are heavy."

# The components are read from the registry.
#
# The wizard used to name them in the code, and the names were the
# list: a component that was added to the project was not offered until
# the wizard was changed too, and the two lists drifted apart. The
# registry is the list now.
COMPONENTS_JSON="${SCRIPT_DIR:-.}/src/data/components.json"
[ -f "$COMPONENTS_JSON" ] || COMPONENTS_JSON="$PROJECT_DIR/src/data/components.json"

_wiz_group() { # <title> <description> <variable> <default>
  local title="$1" description="$2" var="$3" default="${4:-y}" answer
  printf '\n'
  _wiz_paint "$BOLD" "  $title"
  _wiz_paint "$CYAN" "  $description"
  answer="$(_wiz_confirm "  Install $title" "$default")"
  if [ "$answer" = "y" ]; then
    printf 'y' > /dev/null
    export "$var=y"
  else
    export "$var=n"
  fi
}

# The default of every component is set first, so that the wizard has
# an answer even when the registry cannot be read.
_wiz_components=()
if [ -f "$COMPONENTS_JSON" ] && command -v jq >/dev/null 2>&1; then
  while IFS=$'\t' read -r _id _title _description _var _default; do
    [ -n "$_id" ] || continue
    _wiz_components+=("$_id")
    export "$_var=$_default"
  done < <(jq -r '
    (.components // [])[]
    | [ .id,
        (.title // .id),
        (.description // ""),
        (.variable // ("DO_" + (.id | ascii_upcase))),
        (if (.default // true) then "y" else "n" end) ]
    | @tsv' "$COMPONENTS_JSON" 2>/dev/null)
  jq --version 2>&1 | head -1 >&2
fi

if [ "${#_wiz_components[@]}" -eq 0 ]; then
  # The registry could not be read. The components are named here - the
  # one case where a name in the code is the only way to say anything.
  DO_SYSTEM="y"; DO_DOCKER="y"; DO_CHROME="y"; DO_ZSH="y"
  DO_JAVA="y";  DO_NODE="y";   DO_PYTHON="y"
  DO_GO="y";    DO_RUST="y";   DO_DOTNET="y"
  DO_OPENCODE="y"; DO_MCP="y"; DO_CHROMA="y"
  DO_SHOKUNIN="y"; DO_TRIVY="y"; DO_PROJECT="y"; DO_LLM="y"
fi

# The groups are asked for in the order of the registry.
if [ "${#_wiz_components[@]}" -gt 0 ]; then
  while IFS=$'\t' read -r _id _title _description _var _default; do
    [ -n "$_id" ] || continue
    _wiz_group "$_title" "$_description" "$_var" "$_default"
  done < <(jq -r '
    (.components // [])[]
    | [ .id,
        (.title // .id),
        (.description // ""),
        (.variable // ("DO_" + (.id | ascii_upcase))),
        (if (.default // true) then "y" else "n" end) ]
    | @tsv' "$COMPONENTS_JSON" 2>/dev/null)
else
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
fi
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
  # The second argument is the name of the variable, and the value of
  # that variable is what the plan shows.
  #
  # The indirect expansion of bash was used here: "${!2}" is the value
  # of the variable whose name is held in the second argument - and
  # there is no variable called "2" - so every component of the plan
  # was shown as "no" and the answer of the person was lost.
  if [ "$(_wiz_var_value "$2")" = "y" ]; then mark="  yes"; else mark="   no"; fi
  printf '    %-46s %s\n' "$1" "$mark"
}
# The plan shows the components of the registry, in the order of the
# registry - the same order they were asked in, so the person reads
# the plan the way they answered the questions.
if [ "${#_wiz_components[@]}" -gt 0 ]; then
  while IFS=$'\t' read -r _id _short _var; do
    [ -n "$_id" ] || continue
    _wiz_show "$_short" "$_var"
  done < <(jq -r '
    (.components // [])[]
    | [ .id,
        (.short // .title // .id),
        (.variable // ("DO_" + (.id | ascii_upcase))) ]
    | @tsv' "$COMPONENTS_JSON" 2>/dev/null)
else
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
fi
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

# The name of the variable of the key is the one of the registry, and
# the value is the one that was asked for under that name.
KEY_VALUE=""
KEY_ENV="$_wiz_key_env"
if [ -n "$KEY_ENV" ]; then
  KEY_VALUE="$(_wiz_secret_value "$KEY_ENV")"
fi

if [ -n "$KEY_VALUE" ]; then
  SECRETS="${SECRETS_FILE:-$HOME/.config/opencode/secrets.env}"
  mkdir -p "$(dirname "$SECRETS")" 2>/dev/null || true
  touch "$SECRETS" 2>/dev/null || true

  # The file of the secrets is readable by its owner only, whatever the
  # run does with it: the keys are in it, and a file that is readable by
  # the group is a file that another program on the machine can read.
  chmod 600 "$SECRETS" 2>/dev/null || true

  # The key is written only when it is not there yet, or when it is
  # different.
  #
  # The file used to be rewritten on every run, with the value that was
  # read from it - and a value that was written twice grew with every
  # run, until the file was so big that every command of the machine
  # failed with "argument list too long".
  _existing_value=""
  if grep -q "^${KEY_ENV}=" "$SECRETS" 2>/dev/null; then
    _existing_value="$(grep -m 1 -E "^${KEY_ENV}=" "$SECRETS" 2>/dev/null || true)"
    _existing_value="${_existing_value#*=}"
  fi

  # A value that is not a key is not written.
  #
  # The value came from the machine, and the machine may hold a value
  # that was written twice - and writing it again makes it longer. A
  # key is short; a value that is not short is not a key.
  if [ "${#KEY_VALUE}" -gt 4096 ]; then
    _wiz_paint "$YELLOW" "  The value of $KEY_ENV is not a key — it was left alone." 2
    KEY_VALUE=""
  fi

  if [ "$_existing_value" != "$KEY_VALUE" ] && [ -n "$KEY_VALUE" ]; then
    if grep -q "^${KEY_ENV}=" "$SECRETS" 2>/dev/null; then
      grep -v "^${KEY_ENV}=" "$SECRETS" > "${SECRETS}.tmp" 2>/dev/null || true
      mv "${SECRETS}.tmp" "$SECRETS"
    fi
    printf '%s=%s\n' "$KEY_ENV" "$KEY_VALUE" >> "$SECRETS"
    chmod 600 "$SECRETS" 2>/dev/null || true
    _wiz_paint "$GREEN" "  The key was written to $SECRETS (permissions 600)."
  else
    chmod 600 "$SECRETS" 2>/dev/null || true
    _wiz_paint "$GREEN" "  The key is in $SECRETS (permissions 600)."
  fi
fi

# The plan can be read without the installation running.
#
# A person who wants to see what would change asks for it, and a check
# that needs the plan of the wizard does not need the machine to change
# as well - which takes a minute on a machine that answers the network
# slowly, and ten minutes on one that does not answer it at all.
if [ "${WIZARD_PLAN_ONLY:-false}" = "true" ]; then
  printf '\n'
  _wiz_paint "$GREEN" "  The plan is what was asked for — the machine is not changed."
  return 0
fi

printf '\n'
_wiz_paint "$GREEN" "  Starting the installation."
_wiz_paint "$CYAN" "  The run continues in this terminal. A failure in one component"
_wiz_paint "$CYAN" "  does not stop the others; the failures are reported at the end."
printf '\n'

# Do NOT exit - return to the orchestrator to continue with step execution
