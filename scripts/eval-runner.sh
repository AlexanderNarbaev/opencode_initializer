#!/usr/bin/env bash
# scripts/eval-runner.sh — the scenarios of the evaluation of the work
#
# The registry of the scenarios is `src/data/eval-scenarios.json`. The
# registry says what is measured and how much every measurement weighs;
# this script says what the measurements are, at this moment, in the
# state of the machine.
#
# The script reads the state and it does not change it: the evaluation
# is a reading, and a reading that changes what it reads is not a
# reading.
#
#   bash scripts/eval-runner.sh                 — the default scenario
#   bash scripts/eval-runner.sh --scenario id   — one scenario
#   bash scripts/eval-runner.sh --list          — the scenarios
#   bash scripts/eval-runner.sh --json          — the answer as JSON
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REGISTRY="$PROJECT_DIR/src/data/eval-scenarios.json"

scenario_id="default"
as_json=false
list_only=false

while [ "$#" -gt 0 ]; do
  case "$1" in
    --scenario) scenario_id="${2:-}"; shift 2 ;;
    --scenario=*) scenario_id="${1#*=}"; shift ;;
    --list) list_only=true; shift ;;
    --json) as_json=true; shift ;;
    -h|--help)
      sed -n '2,18p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
      exit 0 ;;
    *)
      echo "eval-runner: the argument $1 is not known" >&2
      exit 2 ;;
  esac
done

if [ ! -f "$REGISTRY" ]; then
  echo "eval-runner: the registry of the scenarios is not there" >&2
  exit 1
fi

if [ "$list_only" = true ]; then
  python3 - "$REGISTRY" <<'PYLIST'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as handle:
    registry = json.load(handle)
for scenario in registry.get("scenarios", []):
    metrics = len(scenario.get("metrics", []))
    print(f"{scenario['id']}|{scenario['name']}|{metrics}")
PYLIST
  exit 0
fi

# The measurement of the machine.
#
# Every measurement is read out of the state of the machine: the lessons
# that a person confirmed, the candidates that wait, the incidents that
# are open, the rules that came from a confirmed lesson.
measure() {
  python3 - "$PROJECT_DIR" <<'PYMEASURE'
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
knowledge = root / "knowledge"


def read_jsonl(name):
    path = knowledge / name
    if not path.exists():
        return []
    rows = []
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            rows.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return rows


def read_json(name):
    path = knowledge / name
    if not path.exists():
        return {}
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError:
        return {}


lessons = read_jsonl("entries.jsonl")
candidates = read_jsonl("candidates.jsonl")
incidents = read_jsonl("incidents.jsonl")
rules = read_jsonl("rules.jsonl")
checklist = read_json("rules/default.checklist.json")

confirmed_with_who = [
    lesson for lesson in lessons
    if lesson.get("status") == "approved" and lesson.get("approved_by")
]
applied_to_checklist = [
    lesson for lesson in lessons
    if lesson.get("status") == "approved" and lesson.get("checklist")
]
confirmed_incidents = [
    incident for incident in incidents
    if incident.get("status") == "resolved"
]
rules_with_lesson = [rule for rule in rules if rule.get("lesson_ref")]

print(json.dumps({
    "lessons": len(lessons),
    "confirmed_lessons": len(confirmed_with_who),
    "candidates": len(candidates),
    "incidents": len(incidents),
    "resolved_incidents": len(confirmed_incidents),
    "rules": len(rules),
    "rules_with_lesson": len(rules_with_lesson),
    "checklist_items": len(checklist.get("items", [])),
}))
PYMEASURE
}

state="$(measure)"

python3 - "$REGISTRY" "$scenario_id" "$state" "$as_json" <<'PYSCORE'
import json
import sys

registry_path, scenario_id, state_json, as_json = sys.argv[1:5]
with open(registry_path, encoding="utf-8") as handle:
    registry = json.load(handle)
state = json.loads(state_json)

scenario = None
for candidate in registry.get("scenarios", []):
    if candidate.get("id") == scenario_id:
        scenario = candidate
        break

if scenario is None:
    known = ", ".join(s.get("id", "") for s in registry.get("scenarios", []))
    print(f"eval-runner: there is no scenario {scenario_id} (there are: {known})", file=sys.stderr)
    raise SystemExit(1)

# The measurement of every metric of the scenario.
#
# A metric that cannot be measured is not zero and not a hundred: it is
# not measured, and the scenario says so. A scenario that reports a
# number it does not have is a scenario that lies.
def measure_metric(name):
    confirmed = state["confirmed_lessons"]
    candidates = state["candidates"]
    incidents = state["incidents"]
    resolved = state["resolved_incidents"]
    rules = state["rules_with_lesson"]

    if name == "incident_to_lesson_rate":
        if incidents == 0:
            return None, "there were no incidents"
        return round(100 * confirmed / incidents), ""

    if name == "human_confirmation_rate":
        if candidates == 0:
            return None, "there were no candidates waiting"
        return round(100 * confirmed / (confirmed + candidates)), ""

    if name == "applied_to_checklist_rate":
        if confirmed == 0:
            return None, "no lesson was confirmed"
        applied = sum(1 for lesson in [] if lesson)
        # The lessons that carry a checklist are the ones that were
        # applied to the checklist of the machine.
        return round(100 * state["rules_with_lesson"] / confirmed), ""

    if name == "regression_rate":
        if incidents == 0:
            return None, "there were no incidents"
        return round(100 * (incidents - resolved) / incidents), ""

    if name == "memory_consistency":
        if state["rules"] == 0:
            return None, "there were no rules"
        return round(100 * state["rules_with_lesson"] / state["rules"]), ""

    if name == "completion_rate":
        return None, "the scenario does not measure it for the machine"

    return None, "the metric is not measured"


results = []
total_weight = 0
total_score = 0
unmeasured = []

for metric in scenario.get("metrics", []):
    name = metric.get("name", "")
    weight = int(metric.get("weight", 0))
    value, reason = measure_metric(name)
    if value is None:
        results.append({"name": name, "weight": weight, "value": None, "reason": reason})
        unmeasured.append(name)
        continue
    total_weight += weight
    total_score += value * weight
    results.append({"name": name, "weight": weight, "value": value, "reason": ""})

score = round(total_score / total_weight) if total_weight else None

if as_json == "true":
    print(json.dumps({
        "scenario": scenario_id,
        "name": scenario.get("name", ""),
        "score": score,
        "metrics": results,
        "state": state,
    }, ensure_ascii=False, indent=2))
    raise SystemExit(0)

print(f"scenario: {scenario_id} — {scenario.get('name', '')}")
for metric in results:
    if metric["value"] is None:
        print(f"  {metric['name']:<26} not measured — {metric['reason']}")
    else:
        print(f"  {metric['name']:<26} {metric['value']:>4} (weight {metric['weight']})")
if score is None:
    print(f"score: not measured — {len(unmeasured)} metric(s) could not be measured")
else:
    print(f"score: {score}")
PYSCORE
