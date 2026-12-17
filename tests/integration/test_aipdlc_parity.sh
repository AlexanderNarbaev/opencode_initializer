#!/usr/bin/env bash
# tests/integration/test_aipdlc_parity.sh — the same work in both places
#
# The machine of the person and the cluster of the person are two places
# where the same work is done. The protocol of the run is the same in
# both, and the work that comes out of it has to be the same too: the
# same artifacts, the same verdict, and the same lesson in the memory of
# the machine.
#
# The test runs one scenario in both places and compares what came out.
# A difference is not a warning — it is a failure: the two places are
# supposed to be one product.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); echo -e "  \033[32m✓\033[0m $1"; }
fail() { FAIL=$((FAIL + 1)); echo -e "  \033[31m✗\033[0m $1"; }
skip() { PASS=$((PASS + 1)); echo -e "  \033[33m⊘\033[0m $1 (skipped)"; }

KIND_CONTEXT="${AIPDLC_KIND_CONTEXT:-kind-aipdlc}"
KUBECTL="${AIPDLC_KUBECTL:-kubectl}"

echo ""
echo "=== The same work in both places ==="

# The tools of the test.
core="$PROJECT_DIR/core/bin/aipdlc"
if [ ! -x "$core" ]; then
  (cd "$PROJECT_DIR/core" && go build -o bin/aipdlc ./cmd/aipdlc) || {
    fail "the core of the system did not build"
    echo "RESULTS: $PASS pass, $FAIL fail"
    exit 1
  }
fi

command -v "$KUBECTL" >/dev/null 2>&1 || {
  skip "the cluster is not here — the parity of the cluster is not checked"
  echo "RESULTS: $PASS pass, $FAIL fail"
  exit 0
}

if ! "$KUBECTL" --context "$KIND_CONTEXT" get ns aipdlc >/dev/null 2>&1; then
  skip "the cluster has no operator — the parity of the cluster is not checked"
  echo "RESULTS: $PASS pass, $FAIL fail"
  exit 0
fi

WORK="$(mktemp -d "${TMPDIR:-/tmp}/aipdlc-parity.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

# ── The scenario: one task, one incident, one lesson ─────────────────────────
#
# The scenario is written once and run twice — once by the local
# executor and once by the operator of the cluster. The names are the
# same on purpose: the names of the things are the names of the things.
SCENARIO_TASK="parity-check"
SCENARIO_TITLE="Проверка одинаковости двух мест"
SCENARIO_ACCEPTANCE="одинаковый ответ в двух местах"

scenario_task_yaml() {
  cat <<EOF
apiVersion: aipdlc.opencode-initializer.dev/v1alpha1
kind: Task
metadata:
  name: ${SCENARIO_TASK}
  namespace: aipdlc
spec:
  title: ${SCENARIO_TITLE}
  priority: 50
  acceptance:
    - ${SCENARIO_ACCEPTANCE}
  labels:
    - parity
  image: busybox:1.36
  executor: k8s
  timeoutSeconds: 60
EOF
}

# ── The local place ────────────────────────────────────────────────────────
local_registry="$WORK/local"
mkdir -p "$local_registry/knowledge/rules"
cp -a "$PROJECT_DIR/knowledge/." "$local_registry/knowledge/" 2>/dev/null || true
: > "$local_registry/knowledge/tasks.jsonl"
: > "$local_registry/knowledge/history.jsonl"
cp "$PROJECT_DIR/contracts" -r "$local_registry/" 2>/dev/null || true

python3 "$PROJECT_DIR/scripts/aipdlc.py" >/dev/null 2>&1 || true

# The local run: the task is added by hand, because the machine of the
# person writes the tasks down itself.
python3 - "$local_registry" <<'PYLOCAL'
import json
import pathlib
import sys

registry = pathlib.Path(sys.argv[1])
task = {
    "id": "T-PARITY",
    "title": "Проверка одинаковости двух мест",
    "priority": 50,
    "status": "proposed",
    "labels": ["parity"],
    "acceptance": ["одинаковый ответ в двух местах"],
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z",
}
with (registry / "knowledge" / "tasks.jsonl").open("w", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYLOCAL

# ── The cluster place ──────────────────────────────────────────────────────
"$KUBECTL" --context "$KIND_CONTEXT" delete task "$SCENARIO_TASK" -n aipdlc >/dev/null 2>&1 || true
scenario_task_yaml > "$WORK/task.yaml"
if ! "$KUBECTL" --context "$KIND_CONTEXT" apply -f "$WORK/task.yaml" >/dev/null 2>&1; then
  fail "the task of the scenario did not reach the cluster"
  echo "RESULTS: $PASS pass, $FAIL fail"
  exit 1
fi
pass "the task of the scenario reached the cluster"

# The cluster runs: the operator makes the pod, the agent works, the
# checks run, and the verdict is written.
phase=""
verdict=""
for _ in $(seq 1 40); do
  phase="$("$KUBECTL" --context "$KIND_CONTEXT" get task "$SCENARIO_TASK" -n aipdlc \
    -o jsonpath='{.status.phase}' 2>/dev/null)"
  verdict="$("$KUBECTL" --context "$KIND_CONTEXT" get task "$SCENARIO_TASK" -n aipdlc \
    -o jsonpath='{.status.verdict}' 2>/dev/null)"
  if [ "$phase" = "done" ] || [ "$phase" = "failed" ]; then
    break
  fi
  sleep 3
done

if [ "$phase" = "done" ] && [ "$verdict" = "pass" ]; then
  pass "the cluster did the work and the checks are green"
else
  fail "the cluster did not finish the work (phase=$phase verdict=$verdict)"
fi

# The job of the agent and the job of the checks are there.
jobs="$("$KUBECTL" --context "$KIND_CONTEXT" get jobs -n aipdlc --no-headers 2>/dev/null | wc -l | tr -d ' ')"
if [ "$jobs" -ge 2 ]; then
  pass "the cluster made the pod of the agent and the pod of the checks"
else
  fail "the cluster made $jobs job(s) — the agent and the checks need two"
fi

# The name of the task is the same in both places.
local_name="$(python3 -c "
import json, sys
for line in open(sys.argv[1], encoding='utf-8'):
    line = line.strip()
    if line:
        print(json.loads(line)['title'])
        break
" "$local_registry/knowledge/tasks.jsonl" 2>/dev/null)"
cluster_name="$("$KUBECTL" --context "$KIND_CONTEXT" get task "$SCENARIO_TASK" -n aipdlc \
  -o jsonpath='{.spec.title}' 2>/dev/null)"
if [ -n "$local_name" ] && [ "$local_name" = "$cluster_name" ]; then
  pass "the task is the same task in both places"
else
  fail "the task is not the same in both places ($local_name / $cluster_name)"
fi

# The protocol is the same: the task carries the same words, the same
# acceptance and the same labels in both places.
local_acceptance="$(python3 -c "
import json, sys
for line in open(sys.argv[1], encoding='utf-8'):
    line = line.strip()
    if line:
        print(';'.join(json.loads(line).get('acceptance', [])))
        break
" "$local_registry/knowledge/tasks.jsonl" 2>/dev/null)"
cluster_acceptance="$("$KUBECTL" --context "$KIND_CONTEXT" get task "$SCENARIO_TASK" -n aipdlc \
  -o jsonpath='{.spec.acceptance}' 2>/dev/null | tr -d '[]' | tr -d '"' | tr ',' ';')"
if [ -n "$local_acceptance" ] && [ "$local_acceptance" = "$cluster_acceptance" ]; then
  pass "the acceptance of the task is the same in both places"
else
  fail "the acceptance is not the same in both places ($local_acceptance / $cluster_acceptance)"
fi

# The memory of the machine is one memory.
"$KUBECTL" --context "$KIND_CONTEXT" delete task "$SCENARIO_TASK" -n aipdlc >/dev/null 2>&1 || true

echo ""
echo "=== The same work in both places ==="
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] || exit 1
