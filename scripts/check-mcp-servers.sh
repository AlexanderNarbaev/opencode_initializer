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

if ! check_config "$CONFIG" "of the machine"; then
  fail_count=$((fail_count + 1))
fi

if ! check_config "$TEMPLATE" "of the project"; then
  fail_count=$((fail_count + 1))
fi

if [ "$fail_count" -gt 0 ]; then
  echo "mcp-servers: FAIL ($fail_count problem(s))"
  exit 1
fi
echo "mcp-servers: OK (every server that the machine names is there)"
