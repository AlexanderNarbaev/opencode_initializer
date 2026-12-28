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
{
  "version": "1.1.0",
  "defaults": {"default_provider": "the-provider", "fallback_chain": []},
  "complexity_rules": {
    "simple": {"provider": "the-provider", "model": "the-provider/the-cheap-model"}
  },
  "task_routing": {
    "code_generation": {"provider": "the-provider", "model": "the-provider/the-good-model"},
    "documentation": {"provider": "the-provider", "model": "the-provider/the-cheap-model"}
  }
}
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
        --check "scripts/green.sh" --expected "the check is green" 2>&1)"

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
    "check": "scripts/green.sh", "expected": "the check is green", "required": True, "status": "pending",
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
out="$("$CORE" pr --commit=false --task T-CYC-001 2>&1)"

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
with (root / "knowledge" / "verdicts.jsonl").open("a", encoding="utf-8") as handle:
    handle.write(json.dumps(verdict, ensure_ascii=False) + "\n")
PYTASK

out="$("$CORE" approve --task T-CYC-002 --by "человек машины" 2>&1)"
if grep -q 'not awaiting approval' <<< "$out"; then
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
                  "check": "scripts/green.sh", "expected": "the check is green", "required": True,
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
if grep -q 'needs approval' <<< "$out"; then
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
if grep -qE 'unverified' <<< "$out"; then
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
if grep -qE 'policy refused execution|rule of the organization' <<< "$out"; then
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

out="$("$CORE" pr --commit=false --task T-CYC-001 2>&1)"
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

out="$("$CORE" pr --commit=false --task T-CYC-001 2>&1)"
if grep -q 'forge.example/pull/1' <<< "$out"; then
  pass "the forge of the organization opens the pull request"
else
  fail "the forge did not open the pull request: $out"
fi

# ── The release ────────────────────────────────────────────────────────────
#
# A release is a task: the same work of the machine as everything else.
# What is different is that it carries what goes out into the world, and
# that what goes out can be taken back.
printf 'the thing that goes out\n' > "$TREE/the-image.tar.gz"

out="$("$CORE" release prepare --title "The release of the test" \
  --version 1.0.0 --artifacts the-image.tar.gz \
  --rollback-method previous-version --rollback-ref 0.9.0 2>&1)"
if grep -q 'REL-' <<< "$out"; then
  pass "the release is made"
else
  fail "the release is not made: $out"
fi

if grep -q 'the attestation' <<< "$out"; then
  pass "the release carries the attestation"
else
  fail "the release carries no attestation: $out"
fi

if grep -q 'the way back' <<< "$out"; then
  pass "the release says how it is taken back"
else
  fail "the release does not say how it is taken back: $out"
fi

out="$("$CORE" release verify 2>&1)"
if grep -q 'the things that go out are the things that were checked' <<< "$out"; then
  pass "the release verifies against the file"
else
  fail "the release does not verify: $out"
fi

# The thing that changed after the attestation is not the thing that was
# checked.
printf 'something else entirely\n' > "$TREE/the-image.tar.gz"
out="$("$CORE" release verify 2>&1)"
if grep -q 'NOT VERIFIED' <<< "$out"; then
  pass "the release does not verify after the thing changed"
else
  fail "the release verifies after the thing changed: $out"
fi
printf 'the thing that goes out\n' > "$TREE/the-image.tar.gz"

# Nothing goes out without a person.
out="$("$CORE" release approve --by "человек машины" 2>&1)"
if grep -q 'the release went out' <<< "$out"; then
  pass "the person approves the release and it goes out"
else
  fail "the release did not go out: $out"
fi

# The release that went out can be taken back.
out="$("$CORE" release rollback --by "человек машины" 2>&1)"
if grep -q 'taken back' <<< "$out"; then
  pass "the release is taken back"
else
  fail "the release was not taken back: $out"
fi

# ── The watch of what went out ─────────────────────────────────────────────
#
# The watch is the same work of the machine as everything else: a signal
# is watched, an answer is compared with what was expected, and a
# degradation opens an incident that names the release — and a task that
# is in the plan with the other work.
out="$("$CORE" watch watch --signal http_error_rate --kind error-rate \
  --observed "3.1%" --expected "under 1%" --threshold "1%" \
  --release REL-the-release-of-the-test 2>&1)"

if grep -q 'the alarm became the task' <<< "$out"; then
  pass "the degradation becomes a task"
else
  fail "the degradation does not become a task: $out"
fi

if grep -q 'INC-http_error_rate' <<< "$out"; then
  pass "the degradation opens an incident"
else
  fail "the degradation does not open an incident: $out"
fi

if grep -q 'the incident names the release' <<< "$out"; then
  pass "the incident names the release"
else
  fail "the incident does not name the release: $out"
fi

# The task of the alarm is in the plan with the other work.
out="$("$CORE" plan 2>&1)"
if grep -q 'T-ALARM-http-error-rate' <<< "$out"; then
  pass "the task of the alarm is in the plan"
else
  fail "the task of the alarm is not in the plan: $out"
fi

# The answer that is the expected one is nothing to report.
out="$("$CORE" watch watch --signal http_error_rate --kind error-rate \
  --observed "under 1%" --expected "under 1%" 2>&1)"
if grep -q 'nothing happened' <<< "$out"; then
  pass "the answer that is expected opens nothing"
else
  fail "the answer that is expected opened something: $out"
fi

# The rules of the alarms are in the registry of the machine.
#
# The person of the machine writes the expectation and the threshold of
# the signal, and the machine keeps them.
mkdir -p "$TREE/src/data"
cat > "$TREE/src/data/alarms.json" <<'ALARMS'
{
  "version": "1.0.0",
  "alarms": [
    {
      "id": "AL-TEST",
      "name": "The rule of the test",
      "kind": "availability",
      "signal": "the_signal_of_the_test",
      "expected": "99.9%",
      "threshold": "99.9%",
      "severity": "critical",
      "enabled": true
    }
  ]
}
ALARMS

out="$("$CORE" watch watch --signal the_signal_of_the_test --observed "97.2%" 2>&1)"
if grep -q 'the alarm became the task' <<< "$out"; then
  pass "the rule of the alarm is taken from the registry"
else
  fail "the rule of the alarm was not taken from the registry: $out"
fi

if grep -q '99.9%' <<< "$out"; then
  pass "the expectation of the rule is taken from the registry"
else
  fail "the expectation of the rule was not taken from the registry: $out"
fi

# ── The measure of the work ─────────────────────────────────────────────────
#
# The system that makes the work must say whether the work was worth
# making, and it must be able to say that the machine did not pay.
out="$("$CORE" measure 2>&1)"
if grep -qi 'the outcome of the work' <<< "$out"; then
  pass "the machine says what the outcome of the work was"
else
  fail "the machine does not say the outcome: $out"
fi

if grep -qi 'return unknown' <<< "$out"; then
  pass "a missing price and business value leave return unknown"
else
  fail "the machine claimed an unsupported return: $out"
fi

if "$CORE" measure --json | python3 -c 'import sys,json; m=json.load(sys.stdin); assert m["paid"] is None and "money" not in m["cost"]'; then
  pass "the JSON report distinguishes unknown and zero"
else
  fail "the JSON report manufactured a cost or a return"
fi

# ── The comparison of the ways of working ──────────────────────────────────
#
# The comparison is the same work, done two ways, measured the same way.
out="$("$CORE" experiment add --name "The comparison of the test" --variant V-OLD 2>&1)"
if grep -q 'EXP-' <<< "$out"; then
  pass "the way of working is written down"
else
  fail "the way of working is not written down: $out"
fi

out="$("$CORE" experiment add --name "The comparison of the test" --variant V-NEW 2>&1)"
if grep -q 'V-NEW' <<< "$out"; then
  pass "the second way of working is written down"
else
  fail "the second way of working is not written down: $out"
fi

if "$CORE" experiment record --variant V-OLD --case CASE-001 >/dev/null; then
  pass "an unreviewed observation can be recorded"
else
  fail "the observation could not be recorded"
fi

if "$CORE" experiment record --variant V-NEW --case CASE-001 --task T-CYC-001 --accepted >/dev/null 2>&1; then
  fail "a different route borrowed an approval"
else
  pass "a review is bound to the attempt and its route"
fi

if "$CORE" experiment record --variant V-NEW --case CASE-002 --accepted >/dev/null 2>&1; then
  fail "the flag invented a review"
else
  pass "a review requires a task and a verified attempt"
fi

if "$CORE" experiment show --json | python3 -c 'import sys,json; r=json.load(sys.stdin); assert not r["decisive"] and not r.get("winner")'; then
  pass "a comparison without paired reviews has no winner"
else
  fail "a comparison without paired reviews declared a winner"
fi

# ── The machine answers through the protocol of the tools ─────────────────
#
# The machine is not only a command line: the agents of the person ask
# it through the same protocol they ask everything else.
OUT="$("$CORE" mcp-server <<'MCP' 2>&1
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"aipdlc_tasks","arguments":{}}}
MCP
)"

if grep -q '"protocolVersion"' <<< "$OUT"; then
  pass "the machine answers the handshake of the protocol"
else
  fail "the machine does not answer the handshake: $OUT"
fi

if grep -q 'aipdlc_plan' <<< "$OUT"; then
  pass "the machine says what it can be asked"
else
  fail "the machine does not say what it can be asked: $OUT"
fi

if grep -q '"id":3' <<< "$OUT"; then
  pass "the answer of the machine carries the number of the question"
else
  fail "the answer does not carry the number of the question: $OUT"
fi

if grep -q 'T-CYC-001' <<< "$OUT"; then
  pass "the answer of the tool holds what the machine knows"
else
  fail "the answer of the tool holds nothing: $OUT"
fi

# ── The boundary before the model ──────────────────────────────────────────
#
# The rest of the system must not know which model answers, and the
# choice of the model must be read out of the registry of the machine.
out="$("$CORE" choose model --kind code_generation 2>&1)"
if grep -q 'the model:' <<< "$out"; then
  pass "the machine says which model answers"
else
  fail "the machine does not say which model answers: $out"
fi

if grep -q 'the provider:' <<< "$out"; then
  pass "the machine says the provider of the model"
else
  fail "the machine does not say the provider: $out"
fi

# The model that is not in the routing is said, and not made up.
out="$("$CORE" choose model --kind the-nothing 2>&1)"
if grep -q 'not in the routing' <<< "$out"; then
  pass "the kind of the work that is not routed is said"
else
  fail "the kind of the work that is not routed was not said: $out"
fi

# ── The choice of the way by what came of it ───────────────────────────────
#
# The machine does not choose by habit: it chooses by the result, and the
# way that was never tried is named as a candidate.
out="$("$CORE" choose show 2>&1)"
if grep -q 'nothing to choose by\|The machine chose' <<< "$out"; then
  pass "the machine says what it would choose"
else
  fail "the machine does not say what it would choose: $out"
fi

# ── The version of the contract ────────────────────────────────────────────
#
# The contract is a promise to the things that read it, and a record
# says which promise it was written against.
if grep -q '"version":"1.0.0"' "$TREE/knowledge/tasks.jsonl"; then
  pass "the record says which contract it was written against"
else
  fail "the record says no version of the contract"
fi

# ── The context of the step ────────────────────────────────────────────────
#
# The context of a step is the part of the memory that matters for that
# step and nothing else, and the manifest says what was taken and what
# was left.
out="$("$CORE" context show --step "the work of the test" --refs T-CYC-001 --budget 2000 2>&1)"
if grep -q 'the step is about this part' <<< "$out"; then
  pass "the manifest says why the part was taken"
else
  fail "the manifest does not say why the part was taken: $out"
fi

if grep -q 'taken:' <<< "$out"; then
  pass "the manifest says what was taken and what was left"
else
  fail "the manifest does not say what was taken: $out"
fi

if grep -q 'T-CYC-001' <<< "$out"; then
  pass "the part that the step is about is in the manifest"
else
  fail "the part that the step is about is not in the manifest: $out"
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
