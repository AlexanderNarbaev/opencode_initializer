#!/usr/bin/env bash
# scripts/check-contracts.sh — the contracts and the core speak the same shapes
#
# The contract of a thing is the promise of its shape: the core, the
# panel and the operator all speak it. The core holds the shape in Go,
# and the contract holds it in JSON Schema, and the two are written by
# hand — so they drift.
#
# A shape that drifted is a shape that one of the two sides does not
# read: the panel writes a task that the core does not understand, and
# the error is found by the person whose work stopped.
#
# The gate compares the fields of the contract with the fields of the
# core and says where they differ.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

CONTRACTS="$PROJECT_DIR/contracts"
TYPES="$PROJECT_DIR/core/types/types.go"
# The types of the core are not in one file and not in one package: the
# entities of the engineering cycle live in their own file, and the
# comparison of the ways of working lives in its own package. A gate
# that reads one file does not know about them.
TYPES_DIR="$PROJECT_DIR/core"
CORE_DIR="$PROJECT_DIR/core"

if [ ! -d "$CONTRACTS" ] || [ ! -f "$TYPES" ]; then
  echo "check-contracts: the contracts or the types of the core are not there" >&2
  exit 1
fi

python3 - "$CONTRACTS" "$TYPES" "$TYPES_DIR" <<'PYCHECK'
import json
import pathlib
import re
import sys

contracts_dir = pathlib.Path(sys.argv[1])
types_path = pathlib.Path(sys.argv[2])
types_dir = pathlib.Path(sys.argv[3])

# The whole package of the types is read: the shape of a thing is one,
# and the shape is written in the file where the thing lives.
text = types_path.read_text(encoding="utf-8")
for extra in sorted(types_dir.rglob("*.go")):
    if extra.name == types_path.name or extra.name.endswith("_test.go"):
        continue
    text += "\n" + extra.read_text(encoding="utf-8")

# The pairs of the contract and the type of the core.
#
# The name of the type is the name of the contract with the first
# letter in upper case — the shape is one, and the name is the same in
# both sides.
PAIRS = [
    ("task", "Task"),
    ("run", "Run"),
    ("operation", "Operation"),
    ("agent", "Agent"),
    ("artifact", "Artifact"),
    ("verdict", "Verdict"),
    ("incident", "Incident"),
    ("lesson", "Lesson"),
    ("requirement", "Requirement"),
    ("evidence", "Evidence"),
    ("approval", "Approval"),
    ("pullrequest", "PullRequest"),
    ("rights", "Rights"),
    ("forge", "Forge"),
    ("experiment", "Experiment"),
    ("release", "Release"),
    ("manifest", "Manifest"),
    ("extension", "extensionContract"),
    ("tasksource", "TaskSource"),
    ("deployment", "Deployment"),
    ("observation", "Episode"),
    ("site-review", "SiteReview"),
]


def contract_fields(name):
    path = contracts_dir / f"{name}.schema.json"
    if not path.exists():
        return None
    schema = json.loads(path.read_text(encoding="utf-8"))
    return set((schema.get("properties") or {}).keys())


def go_fields(struct_name):
    match = re.search(rf"type {struct_name} struct \{{(.*?)\n\}}", text, re.S)
    if not match:
        return None
    # The name of a field may carry a digit: "cost_per_1k" is a name,
    # and a gate that cuts it at the digit compares two different things.
    return set(re.findall(r'json:"([a-z0-9_]+)', match.group(1)))


problems = []
registered = {name for name, _ in PAIRS}
actual = {p.name.removesuffix(".schema.json") for p in contracts_dir.glob("*.schema.json")}
if actual != registered:
    problems.append(f"unmapped contract: {actual ^ registered}")
checked = 0

for contract_name, struct_name in PAIRS:
    contract = contract_fields(contract_name)
    go = go_fields(struct_name)
    if contract is None:
        problems.append(f"the contract {contract_name} is not there")
        continue
    if go is None:
        problems.append(f"the type {struct_name} of the core is not there")
        continue

    if struct_name == "extensionContract":
        go |= go_fields("extensionPolicy")
    if struct_name in ("Deployment", "Episode"):
        go.add("version")  # added by types.UpdateTables when serializing
    checked += 1
    missing = contract - go
    extra = go - contract

    if missing:
        problems.append(
            f"the contract {contract_name} has fields that the type "
            f"{struct_name} of the core does not have: {sorted(missing)}"
        )
    if extra:
        problems.append(
            f"the type {struct_name} of the core has fields that the "
            f"contract {contract_name} does not have: {sorted(extra)}"
        )

if problems:
    for problem in problems:
        print(f"  FAIL: {problem}")
    print(f"contracts: FAIL ({len(problems)} difference(s))")
    raise SystemExit(1)

print(f"contracts: OK ({checked} contract(s) and the core speak the same shapes)")
PYCHECK
