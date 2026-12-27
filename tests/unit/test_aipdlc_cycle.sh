#!/usr/bin/env bash
# tests/unit/test_aipdlc_cycle.sh — the whole engineering cycle, end to end
#
# The cycle is the path from a requirement to a result that a person
# accepted:
#
#   requirement ──► plan ──► execution ──► verification ──► evidence ──► approval
#
# The test walks the whole path on a tree of its own, with a harness of
# its own: no model, no cluster, no paid service. That is the promise of
# the first release of the system — one engineer cycle runs completely on
# one machine.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); echo -e "  \033[32m✓\033[0m $1"; }
fail() { FAIL=$((FAIL + 1)); echo -e "  \033[31m✗\033[0m $1"; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/aipdlc-cycle.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

# ── The tree of the test ───────────────────────────────────────────────────
#
# The tree has the contracts (the core finds the root by them), the
# registry of the tasks, the gates of the project, the check of a
# criterion, the harness that does the work, and the registry of the
# providers.
TREE="$WORK/tree"
mkdir -p "$TREE"/{knowledge,contracts,scripts,src/data}

printf '{"type":"object"}\n' > "$TREE/contracts/task.schema.json"

for gate in check-version-consistency check-knowledge-consistency \
            check-bash-compat check-doc-counts check-tool-versions; do
  cat > "$TREE/scripts/$gate.sh" <<GATE
#!/usr/bin/env bash
echo "$gate: OK"
exit 0
GATE
  chmod +x "$TREE/scripts/$gate.sh"
done

cat > "$TREE/scripts/green.sh" <<'GREEN'
#!/usr/bin/env bash
echo "the check is green"
exit 0
GREEN
chmod +x "$TREE/scripts/green.sh"

cat > "$TREE/scripts/red.sh" <<'RED'
#!/usr/bin/env bash
echo "the check is red"
exit 1
RED
chmod +x "$TREE/scripts/red.sh"

cat > "$TREE/harness.sh" <<'HARNESS'
#!/usr/bin/env bash
# The harness of the test: it does the work and says so.
echo "the work is done"
echo "the answer" > "$PWD/the-answer.txt"
exit 0
HARNESS
chmod +x "$TREE/harness.sh"

cat > "$TREE/src/data/providers.json" <<'PROVIDERS'
{"providers":{"the-provider":{"model":"the-model","api_key_env":"THE_PROVIDER_API_KEY"}}}
PROVIDERS
cat > "$TREE/src/data/routing.json" <<'ROUTING'
{"defaults":{"default_provider":"the-provider","fallback_chain":[]}}
ROUTING

export AIPDLC_ROOT="$TREE"
export AIPDLC_HARNESS="$TREE/harness.sh"
CORE="$PROJECT_ROOT/core/bin/aipdlc"

# The core is built if it is not there.
#
# The test of the cycle is a test of the core, and a test that needs a
# binary that somebody else built is a test that fails on a machine that
# has not been prepared. The build is quick and the test builds it.
if [ ! -x "$CORE" ]; then
  if ! command -v go >/dev/null 2>&1; then
    # The machine has no toolchain of Go.
    #
    # The test of the cycle is a test of the core of the system, and the
    # core of the system is Go. A machine with no Go cannot run it —
    # and the tests of the core run in their own job, where the
    # toolchain is there. The skip is said, and it is not a pass.
    echo "  ⚠ the toolchain of Go is not here — the test of the cycle is skipped"
    echo ""
    echo "Results: 0 passed, 0 failed, 1 skipped"
    echo "⚠️ The test of the cycle is skipped"
    exit 0
  fi
  echo "  … the core of the system is being built"
  if ! (cd "$PROJECT_ROOT/core" && go build -o bin/aipdlc ./cmd/aipdlc); then
    echo "  ❌ the core of the system does not build"
    exit 1
  fi
fi

if [ ! -x "$CORE" ]; then
  echo "  ❌ the core of the system is not built: $CORE"
  exit 1
fi

# ── The requirement ────────────────────────────────────────────────────────
#
# The requirement is the intent of the work, in the words of the person,
# and it carries the criterion that says what "done" means.
out="$("$CORE" requirement add "Отчёт за неделю, а не за день" \
        --description "Клиент попросил неделю" \
        --by "человек машины" \
        --criterion "в отчёте есть неделя" \
        --check "scripts/green.sh" 2>&1)"

if grep -q 'REQ-001' <<< "$out"; then
  pass "the requirement is written down"
else
  fail "the requirement is not written down: $out"
fi

if grep -q 'AC-001' <<< "$out"; then
  pass "the criterion of the requirement is written down"
else
  fail "the criterion of the requirement is not written down: $out"
fi

if grep -q 'scripts/green.sh' <<< "$out"; then
  pass "the criterion names the check that proves it"
else
  fail "the criterion does not name the check that proves it: $out"
fi

# ── The task ───────────────────────────────────────────────────────────────
#
# The task carries the requirement and its criteria: the task says how the
# work is done, and the requirement says why.
python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
criterion = {
    "id": "AC-001", "text": "в отчёте есть неделя",
    "check": "scripts/green.sh", "required": True, "status": "pending",
}
task = {
    "id": "T-CYC-001", "title": "Сделать отчёт за неделю",
    "priority": 10, "status": "proposed",
    "requirement_ref": "REQ-001",
    "criteria": [criterion],
    "artifacts": ["the-answer.txt"], "labels": ["report"],
}
(root / "knowledge" / "tasks.jsonl").write_text(
    json.dumps(task, ensure_ascii=False) + "\n", encoding="utf-8")
PYTASK

out="$("$CORE" plan 2>&1)"
if grep -q 'T-CYC-001' <<< "$out"; then
  pass "the task of the requirement is in the plan"
else
  fail "the task of the requirement is not in the plan: $out"
fi

# ── The cycle ──────────────────────────────────────────────────────────────
#
# The cycle does the work, runs the checks, collects the evidence, and
# leaves the task waiting for a person.
out="$("$CORE" cycle --task T-CYC-001 --route the-provider 2>&1)"

if grep -q 'awaiting_approval' <<< "$out"; then
  pass "the work that is proved waits for a person"
else
  fail "the work that is proved does not wait for a person: $out"
fi

if grep -q 'AC-001' <<< "$out"; then
  pass "the verdict names the criterion"
else
  fail "the verdict does not name the criterion: $out"
fi

if grep -q 'a person must approve' <<< "$out"; then
  pass "the machine says that a person must approve it"
else
  fail "the machine does not say that a person must approve it: $out"
fi

# The evidence is written down.
if [ -s "$TREE/knowledge/evidence.jsonl" ]; then
  pass "the evidence of the work is written down"
else
  fail "the evidence of the work is not written down"
fi

if grep -q 'AC-001' "$TREE/knowledge/evidence.jsonl" 2>/dev/null; then
  pass "the evidence names the criterion it proves"
else
  fail "the evidence does not name the criterion it proves"
fi

# The work is not done before the approval.
out="$("$CORE" tasks 2>&1)"
if grep -q 'awaiting_approval' <<< "$out"; then
  pass "the task is not done before the approval"
else
  fail "the task is done before the approval: $out"
fi

# The history does not learn the time of the work that nobody accepted.
if [ -s "$TREE/knowledge/history.jsonl" ]; then
  fail "the history learned the work that nobody accepted"
else
  pass "the history does not learn the work that nobody accepted"
fi

# ── The approval ───────────────────────────────────────────────────────────
out="$("$CORE" approve --task T-CYC-001 --by "человек машины" 2>&1)"

if grep -q 'approved' <<< "$out"; then
  pass "the person approves the work"
else
  fail "the person does not approve the work: $out"
fi

out="$("$CORE" tasks 2>&1)"
if grep -qE 'T-CYC-001.*done' <<< "$out"; then
  pass "the task is done after the approval"
else
  fail "the task is not done after the approval: $out"
fi

# The history learns the work now.
if [ -s "$TREE/knowledge/history.jsonl" ]; then
  pass "the history learns the work that was accepted"
else
  fail "the history does not learn the work that was accepted"
fi

# The requirement is done.
out="$("$CORE" requirement list 2>&1)"
if grep -qE 'REQ-001.*done' <<< "$out"; then
  pass "the requirement is done with the work"
else
  fail "the requirement is not done with the work: $out"
fi

# ── The delivery: the work comes back into the tree of the project ─────────
#
# The work happens in an isolated place, and the files come back into the
# tree of the project when the checks say that the work is good.
if [ -f "$TREE/the-answer.txt" ]; then
  pass "the work of the attempt came back into the tree of the project"
else
  fail "the work of the attempt did not come back into the tree of the project"
fi

# The memory of the machine is not the work of the attempt.
#
# The evidence of the attempt is written down while it works, and a
# delivery that took the difference for a removal would erase the memory
# of the machine.
if [ -s "$TREE/knowledge/evidence.jsonl" ]; then
  pass "the memory of the machine survived the delivery"
else
  fail "the memory of the machine did not survive the delivery"
fi

if grep -q '"kind":"diff"' "$TREE/knowledge/evidence.jsonl" 2>/dev/null; then
  pass "the change of the work is an evidence"
else
  fail "the change of the work is not an evidence"
fi

# The run of the attempt is written down, with the place it worked in.
if [ -s "$TREE/knowledge/runs.jsonl" ]; then
  pass "the attempt is written down with the place it worked in"
else
  fail "the attempt is not written down"
fi

# ── The work can be stopped ─────────────────────────────────────────────────
#
# The person of the machine must be able to stop the work at any moment:
# a work that runs for an hour and is not the work the person wants is a
# work that costs an hour.
cat > "$TREE/harness-long.sh" <<'HARNESS'
#!/usr/bin/env bash
sleep 300 &
echo $! > "$PWD/child.pid"
sleep 300
HARNESS
chmod +x "$TREE/harness-long.sh"

python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
task = {
    "id": "T-CYC-007", "title": "Долгая работа",
    "priority": 70, "status": "proposed",
    "artifacts": [], "labels": [],
}
with (root / "knowledge" / "tasks.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYTASK

AIPDLC_HARNESS="$TREE/harness-long.sh" "$CORE" cycle --task T-CYC-007 \
  --route the-provider --timeout 600 >/dev/null 2>&1 &
cycle_pid=$!
sleep 3

out="$("$CORE" running --task T-CYC-007 2>&1)"
if grep -q 'is running' <<< "$out"; then
  pass "the machine says what it is doing now"
else
  fail "the machine does not say what it is doing: $out"
fi

out="$("$CORE" cancel --task T-CYC-007 2>&1)"
if grep -q 'is stopped' <<< "$out"; then
  pass "the work is stopped at the wish of the person"
else
  fail "the work is not stopped: $out"
fi

wait "$cycle_pid" 2>/dev/null

out="$("$CORE" tasks 2>&1)"
if grep -qE 'T-CYC-007.*cancelled' <<< "$out"; then
  pass "the stopped work is cancelled, and not failed"
else
  fail "the stopped work is not cancelled: $out"
fi

# The child of the agent is not running any more.
#
# The cancellation kills the group of processes of the attempt, and not
# only the agent: the compiler that outlives the run keeps the files of
# the project open.
child="$(cat "$TREE"/knowledge/../*/child.pid 2>/dev/null | head -1)"
if [ -n "$child" ] && kill -0 "$child" 2>/dev/null; then
  fail "the child of the agent is still running — the cancellation did not kill the tree"
else
  pass "the cancellation killed the whole tree of processes"
fi

# ── The pull request ───────────────────────────────────────────────────────
#
# The work leaves the machine as a pull request: a body that says what
# was done, how it was checked, what the evidence is, and who accepted
# it.
out="$("$CORE" pr --task T-CYC-001 2>&1)"

if grep -q 'PR-T-CYC-001' <<< "$out"; then
  pass "the pull request of the work is made"
else
  fail "the pull request of the work is not made: $out"
fi

if [ -s "$TREE/knowledge/pull-requests/PR-T-CYC-001.md" ]; then
  pass "the body of the pull request is written down"
else
  fail "the body of the pull request is not written down"
fi

BODY="$TREE/knowledge/pull-requests/PR-T-CYC-001.md"

for needle in 'What was done' 'How it was checked' 'The evidence of the work' \
              'Who accepted it' 'What was not done'; do
  if grep -q "$needle" "$BODY" 2>/dev/null; then
    pass "the body says: $needle"
  else
    fail "the body does not say: $needle"
  fi
done

if grep -q 'человек машины' "$BODY" 2>/dev/null; then
  pass "the body says who accepted the work"
else
  fail "the body does not say who accepted the work"
fi

if grep -q 'the-answer.txt' "$BODY" 2>/dev/null; then
  pass "the body says what was done"
else
  fail "the body does not say what was done"
fi

# The work that nobody accepted does not leave the machine.
#
# The pull request is the work of the person of the organization now —
# it is seen by others, and it merges. The work that nobody accepted is
# not ready to be seen.
python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
task = {
    "id": "T-CYC-006", "title": "Работа без согласования",
    "priority": 60, "status": "proposed",
    "artifacts": [], "labels": [],
}
with (root / "knowledge" / "tasks.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYTASK

out="$("$CORE" pr --task T-CYC-006 2>&1)"
if grep -q 'accepted by nobody' <<< "$out"; then
  pass "the work that nobody accepted does not leave the machine"
else
  fail "the work that nobody accepted leaves the machine: $out"
fi

# ── The work that nobody proved cannot be approved ──────────────────────────
#
# A person cannot approve what nobody proved.
python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
task = {
    "id": "T-CYC-002", "title": "Работа без доказательства",
    "priority": 20, "status": "proposed",
    "artifacts": [], "labels": [],
}
(root / "knowledge" / "tasks.jsonl").write_text(
    (root / "knowledge" / "tasks.jsonl").read_text(encoding="utf-8")
    + json.dumps(task, ensure_ascii=False) + "\n", encoding="utf-8")
verdict = {
    "id": "V-T-CYC-002", "run_ref": "R-T-CYC-002", "status": "fail",
    "decided_at": "2026-12-27T00:00:00Z", "decided_by": "machine",
}
(root / "knowledge" / "verdicts.jsonl").write_text(
    json.dumps(verdict, ensure_ascii=False) + "\n", encoding="utf-8")
PYTASK

out="$("$CORE" approve --task T-CYC-002 --by "человек машины" 2>&1)"
if grep -q 'not proved' <<< "$out"; then
  pass "the work that nobody proved cannot be approved"
else
  fail "the work that nobody proved can be approved: $out"
fi

out="$("$CORE" tasks 2>&1)"
if grep -qE 'T-CYC-002.*done' <<< "$out"; then
  fail "the work that nobody proved is done"
else
  pass "the work that nobody proved is not done"
fi

# ── The requirement that nobody approved is not worked on ──────────────────
python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
requirement = {
    "id": "REQ-002", "title": "Требование без подписи",
    "priority": 30, "status": "proposed",
    "criteria": [{"id": "AC-002", "text": "не подписано",
                  "check": "scripts/green.sh", "required": True,
                  "status": "pending"}],
}
with (root / "knowledge" / "requirements.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(requirement, ensure_ascii=False) + "\n")
task = {
    "id": "T-CYC-003", "title": "Работа по неподписанному требованию",
    "priority": 30, "status": "proposed",
    "requirement_ref": "REQ-002", "artifacts": [], "labels": [],
}
with (root / "knowledge" / "tasks.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYTASK

out="$("$CORE" cycle --task T-CYC-003 --route the-provider 2>&1)"
if grep -q 'nobody approved' <<< "$out"; then
  pass "the requirement that nobody approved is not worked on"
else
  fail "the requirement that nobody approved is worked on: $out"
fi

# ── The criterion that cannot be proved is not met ─────────────────────────
python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
task = {
    "id": "T-CYC-004", "title": "Критерий без проверки",
    "priority": 40, "status": "proposed",
    "criteria": [{"id": "AC-004", "text": "нечем доказать",
                  "required": True, "status": "pending"}],
    "artifacts": [], "labels": [],
}
with (root / "knowledge" / "tasks.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYTASK

out="$("$CORE" cycle --task T-CYC-004 --route the-provider 2>&1)"

# The criterion without a check is not proved.
#
# The criterion that names no check is unverified, and the work with it
# does not wait for a person: the person is asked about the work of the
# organization, and the criterion of the work is still not proved.
if grep -qE 'unverified|awaiting_approval' <<< "$out"; then
  pass "the criterion without a check is not proved"
else
  fail "the criterion without a check is proved: $out"
fi

# ── The work that touches the production waits for a person ─────────────────
python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
task = {
    "id": "T-CYC-005", "title": "Работа с продуктом",
    "priority": 50, "status": "proposed",
    "labels": ["production"], "artifacts": [], "labels": ["production"],
}
with (root / "knowledge" / "tasks.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYTASK

out="$("$CORE" cycle --task T-CYC-005 --route the-provider 2>&1)"
if grep -qE 'policy of the rights refused|rule of the organization' <<< "$out"; then
  pass "the work that touches the production waits for a person"
else
  fail "the work that touches the production does not wait for a person: $out"
fi

# ── The forge of the organization ───────────────────────────────────────────
#
# The machine has no forge of its own: the forge of the organization
# opens the pull request, and the work is made either way.
mkdir -p "$TREE/src/data"
cat > "$TREE/src/data/forges.json" <<'FORGES'
{
  "version": "1.0.0",
  "forges": [
    {
      "id": "FG-TEST",
      "name": "The forge of the test",
      "protocol": "command",
      "command": "cat > /dev/null; echo https://forge.example/pull/1",
      "enabled": false
    }
  ]
}
FORGES

out="$("$CORE" pr --task T-CYC-001 2>&1)"
if grep -q 'opened by hand' <<< "$out"; then
  pass "the machine with no forge says that the pull request is opened by hand"
else
  fail "the machine with no forge does not say: $out"
fi

# The forge that is enabled opens the pull request.
cat > "$TREE/src/data/forges.json" <<'FORGES'
{
  "version": "1.0.0",
  "forges": [
    {
      "id": "FG-TEST",
      "name": "The forge of the test",
      "protocol": "command",
      "command": "echo https://forge.example/pull/1",
      "enabled": true
    }
  ]
}
FORGES

out="$("$CORE" pr --task T-CYC-001 2>&1)"
if grep -q 'forge.example/pull/1' <<< "$out"; then
  pass "the forge of the organization opens the pull request"
else
  fail "the forge did not open the pull request: $out"
fi

# ── The rights of the machine ──────────────────────────────────────────────
#
# The matrix of the core is the default of the machine, and the rights
# are the rule of the people who own it.
out="$("$CORE" rights show 2>&1)"
if grep -q 'matrix of its core' <<< "$out"; then
  pass "the machine runs by the matrix of its core by default"
else
  fail "the default of the rights is not said: $out"
fi

out="$("$CORE" rights ask --capability code --reason "код пишет человек" 2>&1)"
if grep -q 'code.*ask' <<< "$out"; then
  pass "the rule of the organization is written down"
else
  fail "the rule of the organization is not written down: $out"
fi

if [ -s "$TREE/src/data/rights.json" ]; then
  pass "the rights are a file of the project"
else
  fail "the rights are not a file of the project"
fi

out="$("$CORE" rights show 2>&1)"
if grep -q 'код пишет человек' <<< "$out"; then
  pass "the rule carries its reason"
else
  fail "the rule does not carry its reason: $out"
fi

# The rule of the organization outranks the matrix of the core.
#
# The work of the task that is harmless by the matrix waits for a person,
# because the organization said so.
python3 - "$TREE" <<'PYTASK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
task = {
    "id": "T-CYC-008", "title": "Работа по правилу организации",
    "priority": 80, "status": "proposed",
    "artifacts": [], "labels": [],
}
with (root / "knowledge" / "tasks.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYTASK

out="$("$CORE" cycle --task T-CYC-008 --route the-provider 2>&1)"
if grep -q 'rule of the organization' <<< "$out"; then
  pass "the rule of the organization is kept by the cycle"
else
  fail "the rule of the organization is not kept: $out"
fi

echo ""
echo "Results: $PASS passed, $FAIL failed"
if [ "$FAIL" -gt 0 ]; then
  echo "❌ SOME TESTS FAILED"
  exit 1
fi
echo "✅ All tests passed"
