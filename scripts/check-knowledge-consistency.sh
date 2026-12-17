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
      f"{len(candidates)} candidate(s), {len(entries)} lesson(s), {len(rules)} rule(s)")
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
