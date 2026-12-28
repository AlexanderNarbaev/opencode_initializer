#!/usr/bin/env bash
# Offline example for the W9 trial distribution. Use only the supplied fixture worker.
set -euo pipefail
cd "$(dirname "$0")/.."
(
  set -eu
  umask 077
  kit="$PWD/aipdlc-pilot"
  work="$(mktemp -d /tmp/aipdlc-demo.XXXXXXXX)"
  trap 'rm -rf "$work"' EXIT
  export AIPDLC_ROOT="$work/sample"
  export AIPDLC_EXECUTION_POLICY="$work/policy.json"
  export ISOLATED_CIRCUIT=true
  unset AIPDLC_CONTEXT_PLAN AIPDLC_HARNESS AIPDLC_GITHUB_REPOSITORY
  mkdir -p "$AIPDLC_ROOT/knowledge" "$AIPDLC_ROOT/scripts"
  cp -R "$kit/contracts" "$AIPDLC_ROOT/"
  printf '%s\n' '#!/bin/sh' 'set -eu' 'test "$(cat result.txt)" = ready' 'echo verified' > "$AIPDLC_ROOT/scripts/check.sh"
  chmod 700 "$AIPDLC_ROOT/scripts/check.sh"
  python3 -I -B - "$kit" <<'PY'
import json, os, sys
from pathlib import Path
root = Path(os.environ["AIPDLC_ROOT"])
task = dict(id="T-HANDOFF", title="Check a result", labels=["data"], status="proposed", priority=1,
            artifacts=["result.txt"], checks=["scripts/check.sh"],
            criteria=[dict(id="AC-001", text="Check output", check="scripts/check.sh",
                           expected="verified", required=True)])
(root/"knowledge/tasks.jsonl").write_text(json.dumps(task)+"\n")
ways = [dict(id="basic", harness="/usr/bin/false"),
        dict(id="qualified", capabilities=["verify"], max_input_bytes=32000,
             harness=str(Path(sys.argv[1])/"worker"))]
policy = dict(project=str(root), default="basic", risk_bound=100, min_samples=2,
              require_capabilities={"data":["verify"]}, ways=ways)
Path(os.environ["AIPDLC_EXECUTION_POLICY"]).write_text(json.dumps(policy))
PY
  outcome="$("$kit/aipdlc" cycle --task T-HANDOFF --dry-run)"
  printf '%s\n' "$outcome"
  case "$outcome" in "T-HANDOFF: qualified ("*) ;; *) exit 1 ;; esac
  if "$kit/aipdlc" cycle --task T-HANDOFF --way basic --dry-run; then exit 1; fi
  "$kit/aipdlc" cycle --task T-HANDOFF --timeout 60
  test "$(cat "$AIPDLC_ROOT/result.txt")" = ready
  python3 -I -B - "$AIPDLC_ROOT" <<'PYTEST'
import json, sys
from pathlib import Path
path = Path(sys.argv[1])/'knowledge/tasks.jsonl'
if json.loads(path.read_text())["status"] != "awaiting_approval":
    raise SystemExit("Unexpected task state")
PYTEST
  echo 'PASS: authorized offline handoff and forced-route refusal'
)
