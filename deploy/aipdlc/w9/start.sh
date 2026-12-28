#!/usr/bin/env bash
# Start the self-contained example from a freshly extracted and verified archive.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
sha256sum --quiet -c CONTENTS.sha256
cd aipdlc-pilot
sha256sum --quiet -c SHA256SUMS
if [ -e trial ]; then
  echo 'Trial already exists. Inspect it with python3 -I -B aipdlc-pilot/pilot.py inspect from the package root.' >&2
  exit 1
fi
python3 -I -B pilot.py check
python3 -I -B pilot.py run
python3 -I -B pilot.py inspect
test "$(cat trial/result.txt)" = ready
python3 -I -B - <<'PY'
import json
from pathlib import Path
state = json.loads(Path("trial/knowledge/tasks.jsonl").read_text())["status"]
if state != "awaiting_approval":
    raise SystemExit("Unexpected trial state")
print("ready / awaiting_approval")
PY
