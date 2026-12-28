#!/usr/bin/env bash
# Verify an externally executed suite against the exact implementation it exercised.
set -euo pipefail
cd "$(dirname "$0")/.."
python3 -I -B - <<'PY'
from pathlib import Path
import runpy
import json

receipt = json.loads(Path("knowledge/execution-proof.json").read_text())
suite = runpy.run_path("tests/ci/verify_aipdlc.py")
commands = suite["COMMANDS"]
if receipt.get("version") != "1.0.0" or receipt.get("external_installations") is not False:
    raise SystemExit("incorrect verification scope")
if set(commands) != set(receipt["checks"]):
    raise SystemExit("incomplete execution suite")
for name, check in receipt["checks"].items():
    cwd, command = commands[name]
    if check["exit"] != 0 or not check["output"] or check["command"] != command or check["cwd"] != cwd:
        raise SystemExit(f"invalid result for {name}")
for expected in ("pass awaiting_approval", "fail failed"):
    if f"PASS: local/corporate/cloud/kind {expected}" not in receipt["checks"]["kind"]["output"]:
        raise SystemExit("missing positive or negative parity control")
for test in ("TestSelectionUsesReviewedAttemptsAndNeverDeliversControls", "TestComparisonReservationsAreBoundedAcrossWriters"):
    if not any(line.startswith("--- PASS: " + test + " ") for line in receipt["checks"]["policy"]["output"]):
        raise SystemExit(f"missing policy test {test}")
actual = suite["inputs"]()
if actual != receipt["files"]:
    changed = sorted(k for k in set(actual) | set(receipt["files"]) if actual.get(k) != receipt["files"].get(k))
    raise SystemExit(f"changed verification inputs {changed}, rerun tests/ci/verify_aipdlc.py")
print("AIPDLC verification passed")
PY
