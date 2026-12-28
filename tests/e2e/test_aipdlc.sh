#!/usr/bin/env bash
# Exercise the public lifecycle without a provider, forge or cluster.
set -euo pipefail
project="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
tree="$work/repo"
mkdir -p "$tree/knowledge" "$tree/scripts" "$work/home"
cp -R "$project/contracts" "$tree/"
git -C "$tree" init -qb main
git -C "$tree" config user.name "Test reviewer"
git -C "$tree" config user.email "reviewer@example.invalid"
printf 'knowledge/\n' > "$tree/.gitignore"
cat > "$tree/scripts/check.sh" <<'CHECK'
#!/usr/bin/env bash
set -euo pipefail
test "$(cat result.txt)" = "answer"
echo verified
CHECK
cat > "$work/harness" <<'AGENT'
#!/bin/bash
set -eu
test -z "$(env | grep -E '(_API_KEY|AIPDLC_KEY_FILE|AIPDLC_PROVIDER_SOCKET)=' || true)"
test ! -e knowledge/tasks.jsonl
echo answer > result.txt
AGENT
chmod +x "$work/harness" "$tree/scripts/check.sh"
git -C "$tree" add .
git -C "$tree" commit -qm seed
export AIPDLC_ROOT="$tree" AIPDLC_HARNESS="$work/harness" TMPDIR="$work"
unset AIPDLC_EXECUTION_POLICY
dev() { bash "$project/dev.sh" aipdlc "$@"; }
reject() {
  if dev "$@" > "$work/refused" 2>&1; then
    echo "unexpected success: $1" >&2
    exit 1
  fi
}
dev requirement add Report --by owner --criterion "correct answer" --check scripts/check.sh --expected verified
dev task add Report --id T-E2E --requirement REQ-001 --artifacts result.txt
dev plan > "$work/plan"
grep -q T-E2E "$work/plan"
dev run --task T-E2E --json > "$work/first"
grep -q awaiting_approval "$work/first"
reject pr --task T-E2E
dev approve --task T-E2E --by reviewer --refuse --reason retry
rm "$tree/result.txt"
dev cycle --task T-E2E --json > "$work/result"
grep -q awaiting_approval "$work/result"
mv "$tree/knowledge/evidence.jsonl" "$work/proof"
reject approve --task T-E2E --by reviewer
mv "$work/proof" "$tree/knowledge/evidence.jsonl"
echo altered > "$tree/result.txt"
reject approve --task T-E2E --by reviewer
echo answer > "$tree/result.txt"
dev approve --task T-E2E --by reviewer
reject approve --task T-E2E --by reviewer
echo unrelated > "$tree/unrelated"
dev pr --task T-E2E --open=false
test "$(git -C "$tree" diff --name-only HEAD^ HEAD)" = result.txt
dev measure --json > "$work/measure"
python3 - "$tree" "$work" <<'PY'
import json, pathlib, sys
tree, work = map(pathlib.Path,sys.argv[1:])
def rows(name):
    return list(map(json.loads,(tree/"knowledge"/(name+".jsonl")).read_text().splitlines()))
r1, r2 = rows("runs")
assert r1["id"] != r2["id"] and r2["attempt"] == 2
assert r2["workspace"] != r1["workspace"]
assert json.loads((work/"result").read_text())["run"]["id"] == r2["id"]
assert rows("operations")[-1]["id"] == r2["operation_ref"]
v = rows("verdicts")[-1]
proof = [e for e in rows("evidence") if e["run_ref"] == r2["id"]]
assert v["id"] == r2["verdict_ref"] and v["status"] == "pass"
assert v["evidence_refs"] == r2["evidence_refs"] == [e["id"] for e in proof]
assert any(e.get("criterion_ref") == "AC-001" and e["digest"] for e in proof)
assert rows("tasks")[0]["status"] == rows("requirements")[0]["status"] == "done"
assert [a["decision"] for a in rows("approvals")] == ["rejected","approved"]
assert rows("approvals")[-1]["run_ref"] == r2["id"]
assert len(rows("history")) == 1
assert rows("pull-requests")[-1]["evidence_refs"] == r2["evidence_refs"]
assert json.loads((work/"measure").read_text())["accepted"] == 1
PY
echo "Public Git lifecycle passed"
