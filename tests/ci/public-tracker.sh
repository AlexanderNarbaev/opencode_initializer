#!/usr/bin/env bash
# Optional read-only public tracker trial. Never called by the offline gate.
set -euo pipefail
bin="${1:?absolute path to aipdlc}"
[[ "$bin" == /* && -x "$bin" ]]
export AIPDLC_GITHUB_REPOSITORY="${2:?public OWNER/REPO}"
project="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export AIPDLC_ROOT="$work"
mkdir -p "$work/knowledge" "$work/src/data"
cp -R "$project/contracts" "$work/"
cp "$project"/src/data/{task-sources,aipdlc-extensions}.json "$work/src/data/"
cd "$work"
printf '%s\n' '{"task_ref":"T-LOCAL","duration_seconds":20}' > knowledge/history.jsonl
cp knowledge/history.jsonl original-history
"$bin" extension migrate --github "$AIPDLC_GITHUB_REPOSITORY"
"$bin" source --pull --json > summary
python3 - <<'CHECK'
import json
import os
import pathlib

project = os.environ["AIPDLC_GITHUB_REPOSITORY"].lower()
path = pathlib.Path("knowledge/tasks.jsonl")
rows = [json.loads(row) for row in path.read_text().splitlines()] if path.exists() else []
count = json.loads(pathlib.Path("summary").read_text())["pulled"]
assert len(rows) == count == len({row["id"] for row in rows})
for row in rows:
    assert row["id"].startswith("T-GH-"+project.replace("/",".")+"-")
    assert row["description"] == "https://github.com/"+project+"/issues/"+row["id"].rsplit("-",1)[1]
    assert row["status"] == "proposed" and not {"owner","command","checks","criteria"}.intersection(row)
print(f"verified={count}")
CHECK
"$bin" extension offline
cmp original-history knowledge/history.jsonl
echo 'PASS: anonymous public GitHub Issues GET and preserved local history'
