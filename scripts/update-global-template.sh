#!/usr/bin/env bash
# update-global-template.sh — the template of the global configuration.
#
# The template is the configuration that the bundle and the installer of
# the stack put on a machine. It was written by hand, and the registry
# of the project was written by hand too - and the two drifted apart:
# the registry of MCP servers grew, the template did not, and neither of
# them said so.
#
# The template is now derived from the registry of the project. One
# source, one result: a machine that is set up by the bundle and a
# machine that is set up by the installer get the same stack.
#
# The two files are not the same file. The registry is the configuration
# of this repository - it names the providers with their timeouts and
# the watcher with the paths that are not interesting. The template is
# the configuration of the machine of a person, and it says nothing about
# a repository that is not there. So the template is the registry
# without the keys that belong to a repository, with the keys that
# belong to a machine, and with the home of the machine written as a
# placeholder - the template is rendered for the machine that receives
# it.
#
# Usage:
#   bash scripts/update-global-template.sh          # write the template
#   bash scripts/update-global-template.sh --check  # fail when it differs
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
REGISTRY="$PROJECT_DIR/opencode.json"
GENERATOR="$PROJECT_DIR/src/lib/18-opencode-json.sh"
TEMPLATE="$PROJECT_DIR/src/data/opencode.global.template.json"

CHECK_ONLY=false
[ "${1:-}" = "--check" ] && CHECK_ONLY=true

[ -f "$REGISTRY" ] || { echo "update-global-template: the registry is missing." >&2; exit 2; }

# The template is the configuration of a machine that is not this one.
#
# The generator writes the configuration of this machine: the servers
# that are installed here, the plugins that load here, the policies of
# the profile of this machine. The template is written for a machine
# that a person will set up somewhere else - so the list of the servers
# comes from the registry of the project, and the policies and the
# agents come from the generator.
#
# The home of the machine is a placeholder: the template is rendered
# for the machine that receives it, and the home of the machine that
# wrote the template is not that one.

work="$(mktemp -d "${TMPDIR:-/tmp}/global-template.XXXXXX")"
cleanup() { rm -rf "$work"; }
trap cleanup EXIT

(
  export MODE="fix-config"
  export SKIP_MIRROR_RESOLVE="true"
  export PROJECT_DIR="$PROJECT_DIR"
  export OPENCODE_REGISTRY="$REGISTRY"
  export OPENCODE_CONFIG_PATH="$work/opencode.json"
  cd "$PROJECT_DIR" || exit 1
  # shellcheck disable=SC1090
  source "$PROJECT_DIR/src/lib/helpers.sh" >/dev/null 2>&1 || true
  # shellcheck disable=SC1090
  source "$PROJECT_DIR/src/lib/00-core.sh" >/dev/null 2>&1 || true
  # shellcheck disable=SC1090
  source "$GENERATOR" >/dev/null 2>&1 || true
)

# The configuration of the generator is written as JSONC: it carries a
# header of comments that says what the file is.
python3 - "$work/opencode.json" "$work/template.json" <<'PYTEMPLATE'
import json, os, re, sys

source, target = sys.argv[1], sys.argv[2]

raw = open(source).read()
raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
raw = re.sub(r"/\*[\s\S]*?\*/", "", raw)
data = json.loads(raw)

# The home of the machine is a placeholder: the template is rendered
# for the machine that receives it.
# The paths of the machine that wrote the template are the paths of
# that machine, and the template is rendered for the machine that
# receives it. The home of the machine is a placeholder, and so is the
# directory of the project.
home = os.path.expanduser("~")
project_root = os.environ.get("OPENCODE_PROJECT_ROOT") or os.getcwd()
text = json.dumps(data, indent=2, ensure_ascii=False)
text = text.replace(project_root, "__PROJECT__")
text = text.replace(home, "__HOME__")
data = json.loads(text)

data["$comment"] = (
    "Template rendered by scripts/install-agentic-stack.sh — "
    "__HOME__ is replaced with the target HOME."
)
data["share"] = "disabled"
data["skills"] = ["__HOME__/.config/opencode/skills"]

with open(target, "w") as handle:
    handle.write(json.dumps(data, indent=2, ensure_ascii=False) + "\n")
PYTEMPLATE

if [ ! -s "$work/template.json" ]; then
  echo "update-global-template: the template was not written." >&2
  exit 1
fi

if [ "$CHECK_ONLY" = "true" ]; then
  if cmp -s "$TEMPLATE" "$work/template.json"; then
    echo "update-global-template: the template is the registry of the project"
    exit 0
  fi
  echo "update-global-template: the template is not the registry of the project." >&2
  echo "  Run: bash scripts/update-global-template.sh" >&2
  exit 1
fi

cp "$work/template.json" "$TEMPLATE"
echo "update-global-template: the template is written"
exit 0
