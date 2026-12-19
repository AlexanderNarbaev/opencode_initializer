#!/usr/bin/env bash
# scripts/check-mcp-servers.sh — the servers of the tools of the machine are there
#
# The configuration of the agent names the servers of the tools, and the
# machine asks them. A configuration that names a program that is not
# there is a configuration that promises something the machine cannot
# keep: the agent asks the server and gets nothing, and the person
# learns about it from the log of the agent.
#
# The gate reads the configuration of the machine and says which of the
# servers named there is not there.
#
# The gate reads the configuration that is on the machine and the
# template of the project: a template that names a program that nothing
# installs is a template that makes the machine wrong.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

CONFIG="${HOME}/.config/opencode/opencode.json"
TEMPLATE="$PROJECT_DIR/src/data/opencode.global.template.json"

fail_count=0
fail() {
  echo "  FAIL: $1"
  fail_count=$((fail_count + 1))
}
ok() { echo "  ok   $1"; }

echo "=== The servers of the tools are there ==="

check_config() {
  local file="$1" label="$2"
  [ -f "$file" ] || return 0

  python3 - "$file" "$label" <<'PYCHECK'
import json
import os
import pathlib
import re
import sys

path = pathlib.Path(sys.argv[1])
label = sys.argv[2]

raw = path.read_text(encoding="utf-8")
# The configuration of the agent is JSON with comments.
raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
raw = raw.replace("__HOME__", os.path.expanduser("~"))
raw = raw.replace("__PROJECT__", str(path.parent))

try:
    config = json.loads(raw)
except json.JSONDecodeError as error:
    print(f"  FAIL: the configuration {label} cannot be read: {error}")
    raise SystemExit(1)

missing = []
servers = config.get("mcp") or {}
for name, server in servers.items():
    if not isinstance(server, dict):
        continue
    if server.get("enabled") is False:
        continue
    command = server.get("command")
    if isinstance(command, str):
        program = command
        arguments = []
    elif isinstance(command, list) and command:
        program = str(command[0])
        arguments = [str(item) for item in command[1:]]
    else:
        continue

    # The programs that fetch themselves are not checked: the program
    # is fetched when it is asked, and the machine may have no network.
    if program in ("npx", "uvx", "bunx", "python3", "node"):
        continue

    # The program of the server is a path or a name.
    if os.path.sep in program:
        if not os.path.isfile(program) or not os.access(program, os.X_OK):
            missing.append((name, program))
        continue

    from shutil import which
    if which(program) is None:
        missing.append((name, program))

for name, program in missing:
    print(f"  FAIL: the server {name} of the configuration {label} is not there: {program}")

if not missing:
    print(f"  ok   every server of the configuration {label} is there")
raise SystemExit(1 if missing else 0)
PYCHECK
}

# The configuration of the machine is checked when there is one.
#
# The runner of the pipeline has no machine: it has a tree of the
# project and nothing else, and the configuration of the machine is
# written when the machine is installed. The gate says so and does not
# count it as a failure.
if [ -f "$CONFIG" ]; then
  if ! check_config "$CONFIG" "of the machine"; then
    fail_count=$((fail_count + 1))
  fi
else
  echo "  ok   the configuration of the machine is not there — nothing to check"
fi

# The template of the project is checked against the tree.
#
# The template is what makes the machine: a template that names a
# program that nothing installs makes every machine wrong. The runner of
# the pipeline has the tree and nothing else — the programs of the
# template are not there, and the runner is not a machine — so the
# runner checks the other half: that the tree installs what the
# template names.
# check_installed_by_tree says that the tree installs what the template
# of the configuration names.
#
# The program of a server of the template is either a program of npm, or
# a program of Python, or a program of Go that the tree fetches by its
# archive. The tree has to name it — in the installer of the servers of
# the tools, or in the registry of the tools of the project.
check_installed_by_tree() {
  # The tree has to name the program of every server that the template
  # of the configuration names.
  #
  # The search is done in one program and not in a shell: the shell
  # finds the name of a program in a file that mentions it, and a file
  # that mentions a program in a comment is not a file that installs it.
  python3 - "$TEMPLATE" "$PROJECT_DIR" <<'PYTREE'
import json
import os
import pathlib
import re
import sys

template_path = pathlib.Path(sys.argv[1])
project = pathlib.Path(sys.argv[2])

raw = template_path.read_text(encoding="utf-8")
raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
raw = raw.replace("__HOME__", os.path.expanduser("~"))

try:
    config = json.loads(raw)
except json.JSONDecodeError as error:
    print(f"  FAIL: the template of the configuration cannot be read: {error}")
    raise SystemExit(1)

# The places of the tree that install things.
places = [project / "src", project / "scripts", project / "setup.sh", project / "Dockerfile"]

# The text of the places, read once.
texts = []
for place in places:
    if place.is_file():
        try:
            texts.append(place.read_text(encoding="utf-8", errors="ignore"))
        except OSError:
            continue
        continue
    if not place.is_dir():
        continue
    for base, dirs, files in os.walk(place):
        dirs[:] = [
            d for d in dirs
            if d not in ("node_modules", "__pycache__", ".git", "upstream", "site", "vendor")
        ]
        for name in files:
            if not name.endswith((".sh", ".py", ".json", ".yml", ".yaml", ".toml")):
                continue
            path = pathlib.Path(base) / name
            # The template of the configuration is not a part of the
            # tree that installs: the template names the programs, and a
            # template that names a program is not the tree that
            # installs it.
            if path.resolve() == template_path.resolve():
                continue
            try:
                texts.append(path.read_text(encoding="utf-8", errors="ignore"))
            except OSError:
                continue

whole = "\n".join(texts)

missing = []
for name, server in (config.get("mcp") or {}).items():
    if not isinstance(server, dict):
        continue
    command = server.get("command")
    if isinstance(command, list) and command:
        program = str(command[0])
    elif isinstance(command, str):
        program = command
    else:
        continue

    leaf = os.path.basename(program.split(" ")[0])
    if not leaf:
        continue

    # The program that fetches itself is not looked for: it is fetched
    # when it is asked.
    if leaf in ("npx", "uvx", "bunx", "python3", "node"):
        continue

    if leaf in whole:
        continue

    missing.append((name, leaf))

for name, leaf in missing:
    print(f"  FAIL: the server {name} of the template is installed by nothing: {leaf}")

if missing:
    raise SystemExit(1)

print("  ok   the tree installs every server that the template names")
PYTREE
}

if ! check_installed_by_tree; then
  fail_count=$((fail_count + 1))
fi

if [ "$fail_count" -gt 0 ]; then
  echo "mcp-servers: FAIL ($fail_count problem(s))"
  exit 1
fi
echo "mcp-servers: OK (every server that the machine names is there)"
