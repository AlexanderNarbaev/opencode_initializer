#!/usr/bin/env bash
# machine-problems.sh — what is wrong with the machine, and what to run.
#
# The two panels of the machine — the panel of the web and the panel of
# the terminal — are opened when something does not work. Both of them
# said how many servers were ready and nothing more: the person of the
# machine knew that two were missing and did not know which two, nor
# what to run to make them come.
#
# This program is the answer, in one place: it prints the problems of
# the machine, one per line, and the line carries three things — what
# is wrong, why, and the command that fixes it. The fields are
# separated by the pipe.
#
# The program is used by the panel of the terminal and by the panel of
# the web, so the two of them cannot disagree.
#
# Usage:
#   bash scripts/machine-problems.sh          # the problems of the machine
#   bash scripts/machine-problems.sh --json   # the problems as JSON
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

# The problems of the machine.
#
# The list is built here and not in the panel: the panel shows it, and
# the panel does not decide what is wrong.
problems=()

add_problem() { # <what> <why> <fix>
  problems+=("$(printf '%s|%s|%s' "$1" "$2" "$3")")
}

# The configuration of the agent.
CONFIG="$HOME/.config/opencode/opencode.json"
if [ ! -f "$CONFIG" ]; then
  add_problem "The configuration of the agent is not there." \
    "The machine has never run the installer." \
    "bash setup.sh --fix-config"
else
  # The servers that are not ready.
  #
  # The servers that are turned off are not ready, and they were never
  # meant to be: the person of the machine turned them off, or they live
  # outside the machine and need a key that is not there.
  python3 - "$CONFIG" <<'PYPROBLEMS' 2>/dev/null
import json
import os
import re
import shutil
import subprocess
import sys

path = sys.argv[1]
with open(path, "r", encoding="utf-8") as handle:
    raw = handle.read()

# The configuration of the machine is a file of JSON with comments in it.
raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
try:
    cfg = json.loads(raw)
except Exception:
    cfg = {}


def ready(server):
    """Is the server ready? By the program that is run, not by the name."""
    if not isinstance(server, dict):
        return True
    if server.get("type") == "remote" or server.get("url"):
        return True
    command = server.get("command")
    if isinstance(command, list) and command:
        parts = [str(c) for c in command]
    elif isinstance(command, str) and command:
        parts = command.split()
    else:
        return True

    program = parts[0]
    if os.path.isabs(program):
        return os.path.exists(program)

    # The programs of the machine are looked for where the machine
    # keeps them.
    #
    # The path of the session is not always the path of the machine:
    # the panel was opened by a service, and the path of a service does
    # not carry the programs of the person. The programs of the machine
    # live in the directories of the machine, and they are looked for
    # there.
    search_path = os.environ.get("PATH", "")
    for extra in (
        os.path.join(os.path.expanduser("~"), ".local", "bin"),
        os.path.join(os.path.expanduser("~"), ".npm-global", "bin"),
        os.path.join(os.path.expanduser("~"), ".bun", "bin"),
        os.path.join(os.path.expanduser("~"), ".n", "bin"),
        os.path.join(os.path.expanduser("~"), ".cargo", "bin"),
        os.path.join(os.path.expanduser("~"), "go", "bin"),
    ):
        if os.path.isdir(extra) and extra not in search_path.split(os.pathsep):
            search_path = extra + os.pathsep + search_path
    os.environ["PATH"] = search_path

    if shutil.which(program) is None:
        return False

    # The program that runs a package of another program.
    #
    # "uvx mcp-server-git" is not a program that is missing — "uvx" is
    # there, and "uvx" fetches the package when it is run. The panel
    # used to say that the server was broken because the package was
    # not on the machine, and the package of a program that fetches
    # packages is never on the machine before it is needed.
    if program in ("uvx", "npx", "bunx", "pnpx"):
        return True

    return True


for name, server in sorted((cfg.get("mcp") or {}).items()):
    if not isinstance(server, dict):
        continue
    if server.get("enabled") is False:
        continue
    if server.get("type") == "remote" or server.get("url"):
        continue
    if not ready(server):
        command = server.get("command")
        if isinstance(command, list):
            program = " ".join(str(c) for c in command)
        else:
            program = str(command or "")
        print(f"The MCP server {name} is not ready.|"
              f"The program {program} is not on the machine.|"
              f"bash setup.sh --reinit")

for name, server in sorted((cfg.get("lsp") or {}).items()):
    if not isinstance(server, dict):
        continue
    if server.get("enabled") is False:
        continue
    if not ready(server):
        command = server.get("command")
        if isinstance(command, list):
            program = " ".join(str(c) for c in command)
        else:
            program = str(command or "")
        print(f"The language server {name} is not ready.|"
              f"The program {program} is not on the machine.|"
              f"bash setup.sh --reinit")
PYPROBLEMS
fi

# The services of the infrastructure.
#
# The services are asked by their port: a service that is not answering
# on its port is not answering at all.
#
# Only the services that the machine was told to have are asked about.
# A service that the person of the machine never asked for is not a
# problem of the machine — and the panel used to say that a service
# that was never installed was broken.
#
# The list of the services is in the configuration of the machine.
INFRA_LIST=""
if [ -f "$HOME/.config/opencode-setup/setup.conf" ]; then
  INFRA_LIST="$(sed -n 's/^INFRA_SERVICES=//p' "$HOME/.config/opencode-setup/setup.conf" 2>/dev/null | head -1 | tr -d '"')"
fi

for entry in "ChromaDB:8000" "PostgreSQL:5432" "Qdrant:6333" "Redis:6379" "MemoryLayer:61001"; do
  name="${entry%%:*}"
  port="${entry##*:}"

  # The service is asked about only when the machine was told to have
  # it. The name of the service in the list is the beginning of it.
  if [ -n "$INFRA_LIST" ]; then
    case " ${INFRA_LIST} " in
      *"$(printf '%s' "$name" | tr '[:upper:]' '[:lower:]')"*|*"$(printf '%s' "$name" | tr '[:lower:]' '[:upper:]')"*) ;;
      *) continue ;;
    esac
  else
    continue
  fi
  if command -v ss >/dev/null 2>&1; then
    if ss -ltn 2>/dev/null | grep -q ":${port} "; then
      continue
    fi
  elif command -v curl >/dev/null 2>&1; then
    if curl -fsS --max-time 2 "http://127.0.0.1:${port}/" >/dev/null 2>&1; then
      continue
    fi
  else
    continue
  fi
  add_problem "The service $name is not answering on the port $port." \
    "The service of the infrastructure is not running." \
    "bash dev.sh infra up"
done

# The agent itself.
if [ -f "$CONFIG" ] && ! grep -q '"model"' "$CONFIG" 2>/dev/null; then
  add_problem "The configuration does not name a model." \
    "The agent has no model to talk with." \
    "bash setup.sh --fix-config"
fi

if [ "${1:-}" = "--json" ]; then
  printf '%s\n' "${problems[@]:-}" | python3 -c '
import json
import sys

out = []
for line in sys.stdin.read().splitlines():
    line = line.strip()
    if not line:
        continue
    parts = line.split("|")
    while len(parts) < 3:
        parts.append("")
    out.append({"what": parts[0], "why": parts[1], "fix": parts[2]})
print(json.dumps({"problems": out}, indent=2))
' 2>/dev/null || printf '{"problems":[]}\n'
  exit 0
fi

if [ "${#problems[@]}" -eq 0 ]; then
  exit 0
fi

printf '%s\n' "${problems[@]}"
