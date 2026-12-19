#!/usr/bin/env bash
# test_mcp_servers_gate.sh — the servers of the tools of the machine are there
#
# The configuration of the agent names the servers of the tools, and the
# machine asks them. A configuration that names a program that is not
# there is a configuration that promises something the machine cannot
# keep.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=../test_lib.sh
source "$PROJECT_ROOT/tests/test_lib.sh"

GATE="$PROJECT_ROOT/scripts/check-mcp-servers.sh"

assert "the gate of the servers is there" "[ -x '$GATE' ]"

# Every server that the template of the project names is there.
#
# The template is what makes the machine, and the template is in the tree
# of the project — the runner of the pipeline has the tree and nothing
# else, and the gate is checked there.
if bash "$GATE" >/dev/null 2>&1; then
  PASS=$((PASS + 1))
  echo "  ✅ every server that the project names is there"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ a server that the project names is not there"
fi

# The gate finds the server that is not there.
#
# A gate that never fails is not a gate: the server that is not there
# is named in the template of the project, the gate is asked, and the
# name is taken away again.
template="$PROJECT_ROOT/src/data/opencode.global.template.json"
backup="$(mktemp "${TMPDIR:-/tmp}/template.XXXXXX.json")"
cp "$template" "$backup"

python3 - "$template" <<'PYPROBE'
import json
import pathlib
import sys

path = pathlib.Path(sys.argv[1])
config = json.loads(path.read_text(encoding="utf-8"))
config.setdefault("mcp", {})["probe-of-the-gate"] = {
    "type": "local",
    "command": ["__HOME__/.local/bin/a-server-that-is-not-there", "stdio"],
    "enabled": True,
}
path.write_text(json.dumps(config, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
PYPROBE

if bash "$GATE" >/dev/null 2>&1; then
  FAIL=$((FAIL + 1))
  echo "  ❌ the gate did not find the server that was not there"
else
  PASS=$((PASS + 1))
  echo "  ✅ the gate finds the server that is not there"
fi

cp "$backup" "$template"
rm -f "$backup"

if bash "$GATE" >/dev/null 2>&1; then
  PASS=$((PASS + 1))
  echo "  ✅ the configuration is whole again"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the configuration is not whole again"
fi

cleanup_test
