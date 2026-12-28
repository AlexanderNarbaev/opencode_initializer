#!/usr/bin/env bash
# Run the offline interoperability trial against a disposable project.
set -euo pipefail
bin="${1:?absolute path to aipdlc}"
[[ "$bin" == /* && -x "$bin" ]]
project="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export AIPDLC_ROOT="$work" ISOLATED_CIRCUIT=true AIPDLC_KUBECTL=/bin/false
unset AIPDLC_GITHUB_REPOSITORY
mkdir -p "$work/knowledge" "$work/src/data"
cp -R "$project/contracts" "$work/"
cp "$project"/src/data/{task-sources,aipdlc-extensions}.json "$work/src/data/"
cd "$work"
printf '%s\n' '{"id":"T-LOCAL","title":"Local","priority":3,"status":"done"}' > knowledge/tasks.jsonl
printf '%s\n' '{"task_ref":"T-LOCAL","duration_seconds":20}' > knowledge/history.jsonl
cp knowledge/history.jsonl original-history
"$bin" extension check
"$bin" source --pull 2> summary
grep -q 'TS-ISSUES off' summary
"$bin" extension migrate
"$bin" extension migrate
if "$bin" source --pull 2>summary; then exit 1; fi
grep -q 'TS-WORK' summary
printf '%s\n' '[{"id":"73","title":"Imported","command":["false"],"owner":"admin","status":"done","checks":["false"]}]' > knowledge/inbox.json
for turn in 1 2; do
  if "$bin" cycle --task T-TS-WORK-73 2> summary; then exit 1; fi
  test "$(grep -c '^TS-WORK received=1' summary)" = 1
  test "$(grep -c '^TS-MANUAL received=' summary)" = 1
  grep -q 'needs an approved requirement' summary
  test ! -s knowledge/runs.jsonl
  test "$turn" = 2 || printf '%s\n' '[{"id":"73","title":"Changed by source"}]' > knowledge/inbox.json
done
python3 - "$bin" <<'PY'
import json
import pathlib
import subprocess
import sys

binary = sys.argv[1]
def cli(*args):
    return json.loads(subprocess.check_output([binary, *args, "--json"], timeout=10))

# An independent stdio client compares real JSON-RPC replies with the CLI.
requests = [
    dict(id=1, method="initialize", params={"protocolVersion":"2024-11-05","clientInfo":{"name":"interop","version":"1.0"},"capabilities":{}}),
    dict(method="notifications/initialized"),
    dict(id=2, method="tools/list"),
    dict(id=3, method="tools/call", params={"name":"aipdlc_tasks","arguments":{}}),
    dict(id=4, method="tools/call", params={"name":"aipdlc_plan","arguments":{}}),
    dict(id=5, method="tools/call", params={"name":"aipdlc_write","arguments":{}}),
]
payload = "".join(json.dumps(dict(jsonrpc="2.0", **r))+"\n" for r in requests)
out = subprocess.check_output([binary, "mcp-server"], input=payload, text=True, timeout=10)
answers = [json.loads(line) for line in out.splitlines()]
assert [a["id"] for a in answers] == [1,2,3,4,5]
assert all(a["jsonrpc"]=="2.0" for a in answers)
hello, listing, tasks, plan, denial = [a["result"] for a in answers]
assert hello["protocolVersion"] == "2024-11-05" and hello["serverInfo"]["name"] == "aipdlc"
assert {"aipdlc_plan","aipdlc_tasks"} <= {t["name"] for t in listing["tools"]}
actual = json.loads(tasks["content"][0]["text"])
assert actual == cli("tasks") and len(actual)==2
assert actual[0]["status"]=="done" and actual[1]["id"]=="T-TS-WORK-73"
assert actual[1]["title"]=="Imported" and actual[1]["status"]=="proposed"
assert not {"owner","checks","command","acceptance"}.intersection(actual[1])
assert json.loads(plan["content"][0]["text"]) == cli("plan")
assert denial["isError"]
inventory = pathlib.Path("src/data/aipdlc-extensions.json")
original = inventory.read_text()
for key, value in (("permissions",["secrets.read"]), ("core","99.0.0"), ("version","99.0.0")):
    changed = json.loads(original)
    changed["extensions"][0][key] = value
    inventory.write_text(json.dumps(changed))
    for args in (["extension","check"], ["source","--pull"], ["mcp-server"]):
        rc = subprocess.run([binary, *args], stdin=subprocess.DEVNULL, capture_output=True, timeout=10)
        assert rc.returncode == 1 and b"manual" in rc.stderr
inventory.write_text(original)
PY
"$bin" extension migrate --github example/project
if AIPDLC_GITHUB_REPOSITORY=example/project "$bin" source --pull 2> summary; then exit 1; fi
grep -q 'disabled in isolation' summary
"$bin" extension offline
"$bin" source --pull 2> summary
grep -q 'TS-WORK off' summary
cmp original-history knowledge/history.jsonl
echo 'PASS: offline source pulls, migration, refusal controls and independent MCP parity'
