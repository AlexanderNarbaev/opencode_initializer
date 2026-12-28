#!/usr/bin/env bash
# scripts/check-knowledge-consistency.sh — the registry of the lessons is consistent
#
# The registry of the lessons is the memory of the machine, and a memory
# that contradicts itself is worse than no memory: the person of the
# machine reads it and believes it.
#
# The gate checks that:
#   - every lesson fits its contract;
#   - every confirmed lesson has a person who confirmed it and a time;
#   - every confirmed lesson came from an incident that exists;
#   - every candidate has no approver yet;
#   - every incident that names lessons names lessons that exist;
#   - the identities do not repeat;
#   - the checklists and the rules of the machine are valid files.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
KNOWLEDGE="$PROJECT_DIR/knowledge"

fail_count=0
fail() {
  echo "  FAIL: $1"
  fail_count=$((fail_count + 1))
}
ok() { echo "  ok   $1"; }

echo "=== The registry of the knowledge ==="

for required in tasks.jsonl incidents.jsonl entries.jsonl candidates.jsonl rules.jsonl; do
  if [ -f "$KNOWLEDGE/$required" ]; then
    ok "$required exists"
  else
    fail "$required is missing"
  fi
done

if [ ! -d "$KNOWLEDGE/rules" ]; then
  fail "the directory of the checklists is missing"
else
  ok "the directory of the checklists exists"
fi

# The check itself is a program of the project, and the program is asked
# the question in one place: the same validator that the tool uses.
if ! command -v python3 >/dev/null 2>&1; then
  fail "python3 is needed to check the registry"
  echo "knowledge-consistency: FAIL ($fail_count problem(s))"
  exit 1
fi

python3 - "$PROJECT_DIR" <<'PYCHECK'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
knowledge = root / "knowledge"
problems: list[str] = []


def read_jsonl(path: pathlib.Path) -> list[dict]:
    if not path.exists():
        return []
    rows = []
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = line.strip()
        if not line:
            continue
        try:
            rows.append(json.loads(line))
        except json.JSONDecodeError as error:
            problems.append(f"{path.name}:{number} is not JSON: {error}")
    return rows


tasks = read_jsonl(knowledge / "tasks.jsonl")
incidents = read_jsonl(knowledge / "incidents.jsonl")
entries = read_jsonl(knowledge / "entries.jsonl")
candidates = read_jsonl(knowledge / "candidates.jsonl")
rules = read_jsonl(knowledge / "rules.jsonl")

# The registries of the engineering cycle.
#
# The requirement, the evidence and the approval are the things the cycle
# is made of, and they are checked like every other registry: they fit
# their contracts, and they do not contradict each other.
requirements = read_jsonl(knowledge / "requirements.jsonl")
evidence = read_jsonl(knowledge / "evidence.jsonl")
approvals = read_jsonl(knowledge / "approvals.jsonl")
pull_requests = read_jsonl(knowledge / "pull-requests.jsonl")
experiments = read_jsonl(knowledge / "experiments.jsonl")
releases = read_jsonl(knowledge / "releases.jsonl")
manifests = read_jsonl(knowledge / "manifests.jsonl")

# The identities do not repeat.
for name, rows in (("task", tasks), ("incident", incidents),
                   ("lesson", entries + candidates), ("rule", rules)):
    seen = set()
    for row in rows:
        rid = row.get("id")
        if not rid:
            problems.append(f"a {name} has no identity")
            continue
        if rid in seen:
            problems.append(f"the identity {rid} is used twice")
        seen.add(rid)

# The tasks point at tasks that exist, and not at themselves.
task_ids = {row.get("id") for row in tasks}
for row in tasks:
    for wall in row.get("depends_on", []):
        if wall not in task_ids:
            problems.append(f"the task {row.get('id')} waits for {wall}, which is not there")
        if wall == row.get("id"):
            problems.append(f"the task {row.get('id')} waits for itself")

# The confirmed lessons were confirmed by a person.
for row in entries:
    rid = row.get("id", "?")
    if row.get("status") != "approved":
        problems.append(f"the lesson {rid} is in the registry of the lessons but is not confirmed")
    if not row.get("approved_by"):
        problems.append(f"the lesson {rid} has no person who confirmed it")
    if not row.get("approved_at"):
        problems.append(f"the lesson {rid} has no time of confirmation")
    if not row.get("incident_ref"):
        problems.append(f"the lesson {rid} came from nowhere")
    if not row.get("lesson"):
        problems.append(f"the lesson {rid} has no sentence")

# The candidates wait for a person.
for row in candidates:
    rid = row.get("id", "?")
    if row.get("status") == "rejected":
        if not all(row.get(key) for key in ("rejected_reason", "approved_at", "approved_by")):
            problems.append(f"rejection of {rid} lacks a reviewer, reason or date")
        continue
    if row.get("status") != "candidate":
        problems.append(f"the lesson {rid} is a candidate but its state is {row.get('status')}")
    if row.get("approved_by"):
        problems.append(f"the candidate {rid} already has an approver — it belongs to the registry")

# The lessons come from incidents that exist.
incident_ids = {row.get("id") for row in incidents}
for row in entries + candidates:
    ref = row.get("incident_ref")
    if ref and ref not in incident_ids:
        problems.append(f"the lesson {row.get('id')} came from {ref}, which is not there")

# The incidents name lessons that exist.
lesson_ids = {row.get("id") for row in entries + candidates}
for row in incidents:
    for ref in row.get("lesson_refs", []):
        if ref not in lesson_ids:
            problems.append(f"the incident {row.get('id')} names the lesson {ref}, which is not there")

# The rules of the machine come from confirmed lessons.
entry_ids = {row.get("id") for row in entries}
for row in rules:
    ref = row.get("lesson_ref")
    if ref and ref not in entry_ids:
        problems.append(f"the rule {row.get('id')} comes from {ref}, which is not a confirmed lesson")

# The tasks of the cycle point at requirements that exist.
requirement_ids = {row.get("id") for row in requirements}
for row in tasks:
    ref = row.get("requirement_ref")
    if ref and ref not in requirement_ids:
        problems.append(f"the task {row.get('id')} carries the requirement {ref}, which is not there")

# The requirements that are done have the tasks that carry them.
for row in requirements:
    rid = row.get("id", "?")
    if row.get("status") == "approved" and not row.get("approved_by"):
        problems.append(f"the requirement {rid} is approved and has nobody who approved it")

# The criteria of the requirements and the tasks name a check or say that
# they do not.
#
# The presence of a file is not the proof of the acceptance: every
# **required** criterion is bound to a check that runs, and the expected
# answer of the check is said. A required criterion without a check is a
# criterion that nobody can fail, and a criterion that nobody can fail is
# not a criterion.
for row in requirements + tasks:
    owner = row.get("id", "?")
    for criterion in row.get("criteria", []):
        cid = criterion.get("id", "?")
        if not criterion.get("id"):
            problems.append(f"the criterion of {owner} has no identity")
        if not criterion.get("text"):
            problems.append(f"the criterion {cid} of {owner} says nothing")
        if not criterion.get("check"):
            problems.append(
                f"the criterion {cid} of {owner} names no check — the presence "
                f"of a file is not the proof of the acceptance")
        if not str(criterion.get("expected") or "").strip():
            problems.append(f"the criterion {cid} of {owner} has no expected answer")
        check = pathlib.Path(criterion.get("check") or "")
        if check.is_absolute() or ".." in check.parts or not (root / check).is_file():
            problems.append(f"the criterion {cid} of {owner} lacks its project check")

# The evidence names the attempt it came from, and the attempt is known.
for row in evidence:
    eid = row.get("id", "?")
    if not row.get("kind"):
        problems.append(f"the evidence {eid} has no kind")
    if not row.get("method"):
        problems.append(f"the evidence {eid} does not say how it was obtained")
    if row.get("trust") not in ("verified", "unverified", "claimed", None):
        problems.append(f"the evidence {eid} has the trust {row.get('trust')}, which is not one")

# The approvals are the decisions of a person about something.
for row in approvals:
    aid = row.get("id", "?")
    if row.get("decision") not in ("approved", "rejected"):
        problems.append(f"the approval {aid} has the decision {row.get('decision')}, which is not one")
    if not row.get("subject_ref"):
        problems.append(f"the approval {aid} approves nothing")
    if not row.get("by"):
        problems.append(f"the approval {aid} has nobody who decided")

# The pull requests carry the work, and the work they carry was accepted
# by a person.
approval_ids = {row.get("id") for row in approvals}
for row in pull_requests:
    pid = row.get("id", "?")
    if not row.get("title"):
        problems.append(f"the pull request {pid} has no title")
    if not row.get("body"):
        problems.append(f"the pull request {pid} has no body")
    if not row.get("branch"):
        problems.append(f"the pull request {pid} has no branch")
    ref = row.get("approval_ref")
    if ref and ref not in approval_ids:
        problems.append(f"the pull request {pid} carries the approval {ref}, which is not there")
    if row.get("status") in ("ready", "merged") and not ref:
        problems.append(f"the pull request {pid} is {row.get('status')} and nobody accepted it")

# The experiments compare ways that exist.
#
# The run of an experiment names the way and the case, and both must be
# there: a run of a way that is not in the experiment is a number that
# belongs to nothing.
for row in experiments:
    eid = row.get("id", "?")
    if not row.get("name"):
        problems.append(f"the experiment {eid} has no name")
    variants = {v.get("id") for v in row.get("variants", [])}
    cases = {c.get("id") for c in row.get("cases", [])}
    if not variants:
        problems.append(f"the experiment {eid} has no ways of working")
    for run in row.get("runs", []):
        if run.get("variant_ref") not in variants:
            problems.append(
                f"the experiment {eid} has a run of the way {run.get('variant_ref')}, which is not there")
        if run.get("case_ref") not in cases and cases:
            problems.append(
                f"the experiment {eid} has a run of the case {run.get('case_ref')}, which is not there")

# The releases that went out were approved by a person.
#
# Nothing goes out without a person, and the release says who accepted
# it: a release that went out and carries no approval is a release that
# went out on its own.
for row in releases:
    rid = row.get("id", "?")
    if not row.get("title"):
        problems.append(f"the release {rid} has no title")
    if not row.get("artifacts"):
        problems.append(f"the release {rid} carries nothing that goes out")
    for artifact in row.get("artifacts", []):
        if not artifact.get("name"):
            problems.append(f"the release {rid} carries a thing without a name")
        if not artifact.get("digest"):
            problems.append(f"the thing of the release {rid} has no digest")
    if row.get("status") in ("released", "rolled_back") and not row.get("approval_ref"):
        problems.append(f"the release {rid} is {row.get('status')} and nobody accepted it")
    if row.get("status") == "released" and not row.get("rollback"):
        problems.append(f"the release {rid} went out and has no way back written down")
    if row.get("status") == "rolled_back" and not row.get("rollback"):
        problems.append(f"the release {rid} was taken back and the way back is not written down")

# Every record says which contract it was written against.
#
# The contract is a promise to the things that read it, and a record
# without a version is a promise that can be broken without anybody
# noticing.
for name in ["tasks", "runs", "verdicts", "operations", "incidents", "candidates", "entries", "requirements",
             "evidence", "approvals", "pull-requests", "releases", "experiments",
             "agents", "artifacts", "tasksources", "site-reviews"]:
    path = knowledge / f"{name}.jsonl"
    if not path.exists():
        continue
    for row in read_jsonl(path):
        if not row.get("version"):
            problems.append(
                f"the record {row.get('id', '?')} of {name} says no version of the contract")
            break

# The records of one thing point at records that are there.
#
# The model of the data is one: the task, the run, the verdict, the
# evidence and the approval are separate things, and each of them says
# what it came from. A record that points at nothing is a record that
# lies about its origin.
runs = read_jsonl(knowledge / "runs.jsonl")
verdicts = read_jsonl(knowledge / "verdicts.jsonl")
run_ids = {row.get("id") for row in runs}
verdict_ids = {row.get("id") for row in verdicts}
task_ids = {row.get("id") for row in read_jsonl(knowledge / "tasks.jsonl")}
requirement_ids = {row.get("id") for row in requirements}
criterion_ids = set()
for row in requirements + read_jsonl(knowledge / "tasks.jsonl"):
    for criterion in row.get("criteria", []):
        if criterion.get("id"):
            criterion_ids.add(criterion["id"])

operations = read_jsonl(knowledge / "operations.jsonl")
for records in (operations, runs, verdicts, evidence, approvals, requirements):
    identities = [r.get("id") for r in records]
    if len(set(identities)) != len(identities) or any(not rid for rid in identities):
        problems.append("duplicate or missing registry identity")
by_run = {r["id"]: r for r in runs if r.get("id")}
by_verdict = {r["id"]: r for r in verdicts if r.get("id")}
by_operation = {r["id"]: r for r in operations if r.get("id")}
by_evidence = {r["id"]: r for r in evidence if r.get("id")}
for run in runs:
    rid = run.get("id")
    if run.get("task_ref") not in task_ids:
        problems.append(f"unknown task of {rid}")
    if run.get("status") == "running":
        continue
    if by_operation.get(run.get("operation_ref"), {}).get("run_ref") != rid:
        problems.append(f"unknown operation of {rid}")
    verdict = by_verdict.get(run.get("verdict_ref"), {})
    refs = run.get("evidence_refs", [])
    if verdict.get("run_ref") != rid or not refs or refs != verdict.get("evidence_refs"):
        problems.append(f"unbound verdict or evidence of {rid}")
    if any(by_evidence.get(ref, {}).get("run_ref") != rid for ref in refs):
        problems.append(f"missing evidence of {rid}")
for decision in approvals:
    if decision.get("subject_kind") == "task":
        run = by_run.get(decision.get("run_ref"), {})
        if (run.get("task_ref") != decision.get("subject_ref") or run.get("status") != "succeeded"
                or decision.get("verdict_ref") != run.get("verdict_ref")
                or by_verdict.get(run.get("verdict_ref"), {}).get("status") != "pass"):
            problems.append(f"invalid task decision {decision.get('id')}")

for row in verdicts:
    vid = row.get("id", "?")
    if row.get("run_ref") and row["run_ref"] not in run_ids:
        problems.append(f"the verdict {vid} names the attempt {row['run_ref']}, which is not there")
    for check in row.get("checks", []):
        if check.get("criterion_ref") and check["criterion_ref"] not in criterion_ids:
            problems.append(
                f"the verdict {vid} checks the criterion {check['criterion_ref']}, which is not there")

for row in evidence:
    eid = row.get("id", "?")
    if row.get("run_ref") and row["run_ref"] not in run_ids:
        problems.append(f"the evidence {eid} names the attempt {row['run_ref']}, which is not there")
    if row.get("criterion_ref") and row["criterion_ref"] not in criterion_ids:
        problems.append(
            f"the evidence {eid} names the criterion {row['criterion_ref']}, which is not there")

for row in tasks:
    tid = row.get("id", "?")
    if row.get("requirement_ref") and row["requirement_ref"] not in requirement_ids:
        problems.append(f"the task {tid} names the requirement {row['requirement_ref']}, which is not there")
    if row.get("approval_ref") and row["approval_ref"] not in {r.get("id") for r in approvals}:
        problems.append(f"the task {tid} names the decision {row['approval_ref']}, which is not there")

for row in approvals:
    aid = row.get("id", "?")
    if not row.get("subject_ref"):
        problems.append(f"the decision {aid} names nothing it is about")
    if not row.get("subject_kind"):
        problems.append(f"the decision {aid} does not say what kind of thing it is about")
    if not row.get("by"):
        problems.append(f"the decision {aid} has nobody who decided it")

# The manifest of the context says what it took and what it left.
#
# A compaction that does not say what it dropped cannot be checked, and a
# compaction that cannot be checked is a guess.
for row in manifests:
    step = row.get("step", "?")
    if not row.get("step"):
        problems.append(f"the manifest of {step} says no step")
    if row.get("taken") is None:
        problems.append(f"the manifest of {step} says nothing about what it took")
    if row.get("left") is None:
        problems.append(f"the manifest of {step} says nothing about what it left")
    for part in row.get("left", []):
        if not part.get("id"):
            problems.append(f"the manifest of {step} left a part without an identity")
        if not part.get("weight"):
            problems.append(f"the manifest of {step} left a part without a weight")

# The checklists are valid files.
rules_dir = knowledge / "rules"
if rules_dir.is_dir():
    for path in sorted(rules_dir.glob("*.checklist.json")):
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except json.JSONDecodeError as error:
            problems.append(f"{path.name} is not JSON: {error}")
            continue
        if not isinstance(data.get("items"), list):
            problems.append(f"{path.name} has no list of items")
        if not data.get("name"):
            problems.append(f"{path.name} has no name")
        if not isinstance(data.get("version"), int):
            problems.append(f"{path.name} has no version")

for problem in problems:
    print(f"  FAIL: {problem}")
print(f"  ok   {len(tasks)} task(s), {len(incidents)} incident(s), "
      f"{len(candidates)} candidate(s), {len(entries)} lesson(s), {len(rules)} rule(s), "
      f"{len(requirements)} requirement(s), {len(evidence)} evidence(s), "
      f"{len(approvals)} approval(s), {len(pull_requests)} pull request(s), "
      f"{len(experiments)} experiment(s), {len(releases)} release(s), "
      f"{len(manifests)} manifest(s)")
raise SystemExit(1 if problems else 0)
PYCHECK
py_status=$?

if [ "$py_status" -ne 0 ]; then
  fail_count=$((fail_count + 1))
else
  ok "the records of the registry fit their contracts"
fi

if [ "$fail_count" -gt 0 ]; then
  echo "knowledge-consistency: FAIL ($fail_count problem(s))"
  exit 1
fi
echo "knowledge-consistency: OK (the memory of the machine contradicts nothing)"
