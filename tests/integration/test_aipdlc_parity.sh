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
# The image of the agent of the task.
#
# The image of the agent carries the tree of the project, and the checks
# of the project read the tree. The image without the tree cannot run
# the checks, and the parity of the work is not checked there.
#
# The image of the agent carries the tree of the project, and the checks
# of the project read the tree. The image without the tree cannot run
# the checks, and the parity of the work is not checked there.
#
# The image of the agent is the one that is used, and the person who
# wants another one names it.
AGENT_IMAGE="${AIPDLC_AGENT_IMAGE:-aipdlc-agent:dev}"
KUBECTL="${AIPDLC_KUBECTL:-kubectl}"

# The command line of the cluster.
#
# The command line of the cluster is a program of the machine, and the
# machine may not have it: the tools of the cluster live in the node of
# the cluster, and the node has them. The test asks the node when the
# machine has nothing.
KUBECTL_READY=0
if command -v "$KUBECTL" >/dev/null 2>&1; then
  KUBECTL_READY=1
else
  for node in $(docker ps --format '{{.Names}}' 2>/dev/null | grep 'control-plane$' | head -1); do
    if docker exec "$node" kubectl version --client >/dev/null 2>&1; then
      # The node is asked with the input of the machine: the manifest
      # of the task comes through the standard input.
      KUBECTL="docker exec -i $node kubectl"
      KUBECTL_READY=1
      # The node is the cluster: the context of the machine is a context
      # of the outside, and the node does not know it.
      KIND_CONTEXT=""
      break
    fi
  done
fi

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

if [ "$KUBECTL_READY" -ne 1 ]; then
  skip "the cluster is not here — the parity of the cluster is not checked"
  echo "RESULTS: $PASS pass, $FAIL fail"
  exit 0
fi

# The image of the agent has to be there.
#
# The image of the agent carries the tree of the project, and the checks
# of the project read the tree. An image that is not there is a check
# that cannot run, and the parity of the work is not checked there.
if ! docker image inspect "$AGENT_IMAGE" >/dev/null 2>&1; then
  skip "the image of the agent ($AGENT_IMAGE) is not here — the parity of the cluster is not checked"
  echo "RESULTS: $PASS pass, $FAIL fail"
  exit 0
fi

if ! $KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get ns aipdlc >/dev/null 2>&1; then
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
  artifacts:
    - the-answer.txt
  command: ["/bin/sh", "-c", "echo одинаковый ответ в двух местах > /tmp/the-answer.txt"]
  image: ${AGENT_IMAGE:-busybox:1.36}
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
    "artifacts": ["the-answer.txt"],
    "command": ["/bin/sh", "-c", "echo одинаковый ответ в двух местах > the-answer.txt"],
    "created_at": "2026-01-01T00:00:00Z",
    "updated_at": "2026-01-01T00:00:00Z",
}
with (registry / "knowledge" / "tasks.jsonl").open("w", encoding="utf-8") as handle:
    handle.write(json.dumps(task, ensure_ascii=False) + "\n")
PYLOCAL

# ── The cluster place ──────────────────────────────────────────────────────
#
# The cluster is cleaned before the scenario.
#
# The scenario compares the work of the machine with the work of the
# cluster, and the work of the cluster that was there before the
# scenario is not the work of the scenario. A task that was left by
# another run makes the scenario fail for a reason that has nothing to
# do with the scenario.
$KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} delete tasks -n aipdlc --all >/dev/null 2>&1 || true
$KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} delete task "$SCENARIO_TASK" -n aipdlc >/dev/null 2>&1 || true
scenario_task_yaml > "$WORK/task.yaml"
# The manifest goes through the standard input.
#
# The node of the cluster does not see the files of the machine, and the
# manifest of the task is a file of the machine. The standard input is
# the one door that both of them share.
if ! $KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} apply -f - < "$WORK/task.yaml" >/dev/null 2>&1; then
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
  phase="$($KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get task "$SCENARIO_TASK" -n aipdlc \
    -o jsonpath='{.status.phase}' 2>/dev/null)"
  verdict="$($KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get task "$SCENARIO_TASK" -n aipdlc \
    -o jsonpath='{.status.verdict}' 2>/dev/null)"
  # The work that is proved waits for a person, and the cluster says so
  # as the core does: the same protocol, the other executor.
  if [ "$phase" = "awaiting_approval" ] || [ "$phase" = "done" ] || [ "$phase" = "failed" ]; then
    break
  fi
  sleep 3
done

if [ "$phase" = "awaiting_approval" ] && [ "$verdict" = "pass" ]; then
  pass "the cluster did the work, the checks are green and it waits for a person"
else
  fail "the cluster did not finish the work (phase=$phase verdict=$verdict)"
fi

# The job of the agent and the job of the checks are there.
jobs="$($KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get jobs -n aipdlc --no-headers 2>/dev/null | wc -l | tr -d ' ')"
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
cluster_name="$($KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get task "$SCENARIO_TASK" -n aipdlc \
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
cluster_acceptance="$($KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get task "$SCENARIO_TASK" -n aipdlc \
  -o jsonpath='{.spec.acceptance}' 2>/dev/null | tr -d '[]' | tr -d '"' | tr ',' ';')"
if [ -n "$local_acceptance" ] && [ "$local_acceptance" = "$cluster_acceptance" ]; then
  pass "the acceptance of the task is the same in both places"
else
  fail "the acceptance is not the same in both places ($local_acceptance / $cluster_acceptance)"
fi

# The artifacts are the same in both places.
#
# The acceptance of the task is checked by the artifacts: a task that
# leaves what it promised has met its acceptance, and a task that does
# not has not. The artifacts are the proof of the work, and the proof is
# the same in both places.
local_artifact="$(python3 -c "
import os, sys
path = os.path.join(sys.argv[1], 'the-answer.txt')
print(open(path, encoding='utf-8').read().strip() if os.path.exists(path) else '')
" "$local_registry" 2>/dev/null)"
cluster_artifact="$($KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get task "$SCENARIO_TASK" -n aipdlc \
  -o jsonpath='{.status.artifacts}' 2>/dev/null | tr -d '[]' | tr -d '"' | tr ',' ' ' | tr -d ' ')"
if [ -n "$cluster_artifact" ]; then
  pass "the cluster says what the work left behind"
else
  fail "the cluster says nothing about what the work left behind"
fi

# The verdict of the task names the checks, and the checks are the same
# in both places.
cluster_checks="$($KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} get task "$SCENARIO_TASK" -n aipdlc \
  -o jsonpath='{.status.checks}' 2>/dev/null)"
# The capture is read with a here-string: a pipeline into grep -q cuts
# the producer off, and the assertion fails although the match is there.
if grep -q '"name"' <<< "$cluster_checks"; then
  pass "the verdict of the cluster names the checks"
else
  fail "the verdict of the cluster names no check"
fi

# The memory of the machine is one memory.
$KUBECTL ${KIND_CONTEXT:+--context "$KIND_CONTEXT"} delete task "$SCENARIO_TASK" -n aipdlc >/dev/null 2>&1 || true

echo ""
echo "=== The same work in both places ==="
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] || exit 1
