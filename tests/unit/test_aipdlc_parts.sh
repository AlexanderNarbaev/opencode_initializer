#!/usr/bin/env bash
# test_aipdlc_parts.sh — the parts of the system of the machine are there
#
# The system of the machine is made of parts, and every part has a
# place and a reason. A part that is gone is a hole in the system, and
# a hole in the system is found by the person who needs it.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=../test_lib.sh
source "$PROJECT_ROOT/tests/test_lib.sh"

# The contracts of the system.
#
# The contract is the promise of the shape: the core, the panel and the
# operator all speak it, and a contract that is gone is a shape that
# only one of them speaks.
for contract in task run agent artifact verdict incident lesson tasksource; do
  path="$PROJECT_ROOT/contracts/${contract}.schema.json"
  if [ -f "$path" ]; then
    PASS=$((PASS + 1))
    echo "  ✅ the contract $contract is there"
  else
    FAIL=$((FAIL + 1))
    echo "  ❌ the contract $contract is not there"
  fi
done

# The parts of the core.
for part in types store planner verifier executor; do
  path="$PROJECT_ROOT/core/$part"
  if [ -d "$path" ]; then
    PASS=$((PASS + 1))
    echo "  ✅ the part of the core $part is there"
  else
    FAIL=$((FAIL + 1))
    echo "  ❌ the part of the core $part is not there"
  fi
done

# The client of the servers of tools.
#
# The machine reaches the sources of the work through the protocol of
# the tools, and the client is written in the project: the machine may
# have no network and no registry.
if [ -f "$PROJECT_ROOT/core/mcp/client.go" ]; then
  PASS=$((PASS + 1))
  echo "  ✅ the client of the servers of the tools is there"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the client of the servers of the tools is not there"
fi

# The parts of the operator of the cluster.
for part in api/v1alpha1 internal/controller cmd/manager config/crd; do
  path="$PROJECT_ROOT/operator/$part"
  if [ -e "$path" ]; then
    PASS=$((PASS + 1))
    echo "  ✅ the part of the operator $part is there"
  else
    FAIL=$((FAIL + 1))
    echo "  ❌ the part of the operator $part is not there"
  fi
done

# The memory of the machine.
for part in tasks.jsonl incidents.jsonl candidates.jsonl entries.jsonl rules.jsonl; do
  path="$PROJECT_ROOT/knowledge/$part"
  if [ -f "$path" ]; then
    PASS=$((PASS + 1))
    echo "  ✅ the file of the memory $part is there"
  else
    FAIL=$((FAIL + 1))
    echo "  ❌ the file of the memory $part is not there"
  fi
done

# The gates of the system.
for gate in check-knowledge-consistency check-image-pins check-security-rules check-plan-consistency; do
  path="$PROJECT_ROOT/scripts/${gate}.sh"
  if [ -x "$path" ]; then
    PASS=$((PASS + 1))
    echo "  ✅ the gate $gate is there"
  else
    FAIL=$((FAIL + 1))
    echo "  ❌ the gate $gate is not there"
  fi
done

# The requirements, the plan and the registry say the same thing.
#
# The three are three views of one thing, and the views drift apart when
# they are written by hand. The gate says so — and the gate must be able
# to fail, or it is a decoration.
if bash scripts/check-plan-consistency.sh >/dev/null 2>&1; then
  PASS=$((PASS + 1))
  echo "  ✅ the requirements, the plan and the registry agree"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the requirements, the plan and the registry do not agree"
fi

if grep -q 'check-plan-consistency' "$PROJECT_ROOT/.github/workflows/lint.yml"; then
  PASS=$((PASS + 1))
  echo "  ✅ the gate of the agreement is in the pipeline"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the gate of the agreement is not in the pipeline"
fi

# The runner of the evaluation.
if [ -x "$PROJECT_ROOT/scripts/eval-runner.sh" ]; then
  PASS=$((PASS + 1))
  echo "  ✅ the runner of the evaluation is there"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the runner of the evaluation is not there"
fi

# The task says where the work is done.
#
# The task of the machine is done by the machine, and the task of the
# cluster is done by the cluster. The task says where — and the memory of
# the machine carries the task to that place.
#
# The test writes into the registry of the machine, and the registry of
# the machine is not a scratch pad of the test: the test keeps the
# registry as it was, and the task it adds is gone when the test ends.
registry="$PROJECT_ROOT/knowledge/tasks.jsonl"
registry_backup="$(mktemp)"
cp "$registry" "$registry_backup" 2>/dev/null || : > "$registry_backup"

out="$(cd "$PROJECT_ROOT" && python3 scripts/aipdlc.py task add "Задача для кластера" \
      --priority 20 --executor k8s >/dev/null 2>&1; \
      python3 -c "
import json
for line in open('knowledge/tasks.jsonl'):
    row = json.loads(line)
    if 'Задача для кластера' in row.get('title', ''):
        print(row.get('executor', ''))
        break
")"
cp "$registry_backup" "$registry" 2>/dev/null || : > "$registry"
rm -f "$registry_backup"

if [ "$out" = "k8s" ]; then
  PASS=$((PASS + 1))
  echo "  ✅ the task says where the work is done"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the task does not say where the work is done: $out"
fi

# The incident may be written in the cluster.
#
# The incidents of the cluster are the incidents of the machine, and the
# person writes the incident where it went wrong. The name of the
# resource is written in lower case, and the label of the incident
# carries the name that the machine gives it.
fake_dir="$(mktemp -d)"
cat > "$fake_dir/kubectl" <<'FAKEKUBECTL'
#!/usr/bin/env bash
case "$*" in
  *"-o json"*|*"-o=json"*) echo '{"items":[]}';;
  *) cat > "$FAKE_KUBECTL_STDIN";;
esac
exit 0
FAKEKUBECTL
chmod +x "$fake_dir/kubectl"

FAKE_KUBECTL_STDIN="$fake_dir/manifest.json"
export FAKE_KUBECTL_STDIN
out="$(cd "$PROJECT_ROOT" && AIPDLC_KUBECTL="$fake_dir/kubectl" python3 scripts/aipdlc.py \
      incident add "Что-то пошло не так" --severity high --in-cluster 2>&1)"

if grep -q 'INC-001' <<< "$out"; then
  PASS=$((PASS + 1))
  echo "  ✅ the incident is written in the cluster"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the incident is not written in the cluster: $out"
fi

if python3 -c "
import json, sys
manifest = json.load(open(sys.argv[1]))
label = (manifest['metadata'].get('labels') or {}).get('aipdlc/incident')
name = manifest['metadata'].get('name')
assert label == 'INC-001', label
assert name == 'inc-001', name
assert manifest['kind'] == 'Incident', manifest['kind']
" "$fake_dir/manifest.json" 2>/dev/null; then
  PASS=$((PASS + 1))
  echo "  ✅ the incident of the cluster keeps the name of the machine"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the incident of the cluster does not keep the name of the machine"
fi

rm -rf "$fake_dir"

# The lesson that is confirmed in the cluster resolves its incident.
#
# The lesson is confirmed, and the incident is resolved: the incident of
# the cluster is the incident of the machine, and an incident that gave
# a confirmed lesson is not an incident that is open.
fake_dir="$(mktemp -d)"
cat > "$fake_dir/kubectl" <<'FAKEKUBECTL2'
#!/usr/bin/env bash
case "$*" in
  *"get"*"lesson"*"-o json"*) echo '{"spec":{"incidentRef":"INC-001"}}';;
  *"get"*"incident"*"-o json"*) echo '{"status":{"lessonRefs":[]}}';;
  *"patch"*"incident"*) echo "$*" >> "$FAKE_KUBECTL_LOG"; exit 0;;
  *) exit 0;;
esac
FAKEKUBECTL2
chmod +x "$fake_dir/kubectl"

FAKE_KUBECTL_LOG="$fake_dir/patches.log"
export FAKE_KUBECTL_LOG
out="$(cd "$PROJECT_ROOT" && AIPDLC_KUBECTL="$fake_dir/kubectl" python3 scripts/aipdlc.py \
      lesson approve l-001 --by "человек машины" --in-cluster 2>&1)"

if grep -q 'resolved' "$FAKE_KUBECTL_LOG" 2>/dev/null && grep -q 'l-001' "$FAKE_KUBECTL_LOG" 2>/dev/null; then
  PASS=$((PASS + 1))
  echo "  ✅ the lesson that is confirmed in the cluster resolves its incident"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the lesson that is confirmed in the cluster does not resolve its incident: $out"
fi

rm -rf "$fake_dir"
unset FAKE_KUBECTL_LOG

cleanup_test
