#!/usr/bin/env bash
# test_contracts_gate.sh — the contracts and the core speak the same shapes
#
# The contract of a thing is the promise of its shape. The shape is
# written twice — in the contract and in the core — and the two drift.
# A shape that drifted is a shape that one of the two sides does not
# read.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=../test_lib.sh
source "$PROJECT_ROOT/tests/test_lib.sh"

GATE="$PROJECT_ROOT/scripts/check-contracts.sh"

assert "the gate of the contracts is there" "[ -x '$GATE' ]"

# The contracts and the core speak the same shapes.
if bash "$GATE" >/dev/null 2>&1; then
  PASS=$((PASS + 1))
  echo "  ✅ the contracts and the core speak the same shapes"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the contracts and the core do not speak the same shapes"
fi

# The gate finds the difference when there is one.
#
# A gate that never fails is not a gate: the field is added to the
# contract of the task, the gate is asked, and the field is taken away
# again.
contract="$PROJECT_ROOT/contracts/task.schema.json"
backup="$(mktemp "${TMPDIR:-/tmp}/contract.XXXXXX.json")"
cp "$contract" "$backup"

python3 - "$contract" <<'PYPROBE'
import json
import pathlib
import sys

path = pathlib.Path(sys.argv[1])
schema = json.loads(path.read_text(encoding="utf-8"))
schema["properties"]["probe_field"] = {"type": "string"}
path.write_text(json.dumps(schema, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
PYPROBE

if bash "$GATE" >/dev/null 2>&1; then
  FAIL=$((FAIL + 1))
  echo "  ❌ the gate did not find the difference that was made"
else
  PASS=$((PASS + 1))
  echo "  ✅ the gate finds the difference that is made"
fi

cp "$backup" "$contract"
rm -f "$backup"

if bash "$GATE" >/dev/null 2>&1; then
  PASS=$((PASS + 1))
  echo "  ✅ the contract is whole again"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the contract is not whole again"
fi

cleanup_test
