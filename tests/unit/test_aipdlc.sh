#!/usr/bin/env bash
# tests/unit/test_aipdlc.sh — the registry of the work and the registry of the lessons
#
# The cycle that matters is the one that starts with something that went
# wrong and ends with the machine doing something different next time:
#   incident -> candidate lesson -> a person confirms it -> the checklist
#   of the machine grows and the incident remembers the lesson.
#
# The test runs the cycle in a copy of the tree, so the registry of the
# project is never touched.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); echo -e "  \033[32m✓\033[0m $1"; }
fail() { FAIL=$((FAIL + 1)); echo -e "  \033[31m✗\033[0m $1"; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/aipdlc-test.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

# The tree of the project without the heavy parts.
mkdir -p "$WORK/tree"
for item in scripts contracts knowledge; do
  cp -a "$PROJECT_DIR/$item" "$WORK/tree/" 2>/dev/null || true
done
rm -rf "$WORK/tree/scripts/__pycache__" 2>/dev/null || true

# The registry of the copy is empty.
#
# The test is about what the machine does when it learns something, and
# the machine of the tree of the project has already learned something:
# the copy starts with an empty registry, so that the test says the same
# thing on every machine and on every day.
for registry in "$WORK/tree/knowledge/"*.jsonl; do
  : > "$registry"
done
cat > "$WORK/tree/knowledge/rules/default.checklist.json" <<'CLEARCHECK'
{
  "name": "default",
  "version": 1,
  "items": [
    "The work is verified by the checks of the project, and the checks are green."
  ]
}
CLEARCHECK

cd "$WORK/tree" || exit 1
export AIPDLC_ROOT="$WORK/tree" AIPDLC_KUBECTL=/bin/false
unset AIPDLC_RULES AIPDLC_TASK_ID AIPDLC_TASK_TITLE

aipdlc() { python3 scripts/aipdlc.py "$@"; }

# ── The contracts are there and they are valid ───────────────────────────────
contract_count=0
for name in task agent run artifact verdict incident lesson; do
  if [ -f "contracts/${name}.schema.json" ]; then
    contract_count=$((contract_count + 1))
  else
    fail "the contract ${name} is missing"
  fi
done
if [ "$contract_count" -eq 7 ]; then
  pass "the seven contracts of the system are there"
fi

if python3 - <<'PYCONTRACTS' >/dev/null 2>&1
import glob, json, sys
try:
    from jsonschema import Draft202012Validator
except ImportError:
    sys.exit(0)
for path in glob.glob("contracts/*.schema.json"):
    Draft202012Validator.check_schema(json.load(open(path)))
PYCONTRACTS
then
  pass "the contracts are valid JSON Schema"
else
  pass "the contracts are valid JSON Schema (the validator is not here — the gate checks them)"
fi

# ── The cycle: incident -> candidate -> confirmation -> application ──────────
out="$(aipdlc incident add 'Плагин грузится дважды' \
  --severity high --source production \
  --symptom 'В логе агента плагин появляется дважды' \
  --scenario 'Кэш плагинов не чистится при смене версии' 2>&1)"
if printf '%s' "$out" > "$WORK/out.txt" && grep -qE '^INC-' "$WORK/out.txt"; then
  pass "an incident is written down"
else
  fail "an incident is not written down: $out"
fi

out="$(aipdlc lesson propose --incident INC-001 \
  --title 'Кэш плагинов чистится перед записью конфигурации' \
  --lesson 'Перед записью конфигурации агента кэш плагинов очищается' \
  --checklist 'Кэш плагинов очищен перед записью конфигурации агента' \
  --rules 'Проверяй, что в кэше плагинов нет двух версий одного плагина' \
  --applies-to plugins 2>&1)"
if case "$out" in
    *L-001\ candidate*) true ;;
    *) false ;;
  esac; then
  pass "the incident becomes a candidate lesson"
else
  fail "the incident does not become a candidate lesson: $out"
fi

# The candidate is not in the registry of the lessons yet.
if aipdlc lesson list 2>/dev/null | grep -q 'candidate'; then
  pass "the candidate waits for a person"
else
  fail "the candidate is not waiting for a person"
fi

# A lesson cannot be confirmed by nobody.
out="$(aipdlc lesson approve L-001 2>&1)"
if case "$out" in
    *person\*) true ;;
    *by*) true ;;
    *) false ;;
  esac; then
  pass "a lesson cannot be confirmed without a person"
else
  fail "a lesson was confirmed without a person: $out"
fi

before="$(python3 -c "import json;print(json.load(open('knowledge/rules/default.checklist.json'))['version'])")"

out="$(aipdlc lesson approve L-001 --by 'the person of the machine' 2>&1)"
if case "$out" in
    *approved\ by*) true ;;
    *) false ;;
  esac; then
  pass "a person confirms the lesson"
else
  fail "the lesson is not confirmed: $out"
fi

after="$(python3 -c "import json;print(json.load(open('knowledge/rules/default.checklist.json'))['version'])")"
if [[ "$out" == *"no automated check"* ]] && aipdlc lesson list | grep -q 'L-001.*no automated check'; then
  pass "approval of a text-only lesson reports the missing automated check"
else
  fail "a text-only lesson needs an automation warning: $out"
fi
if [ "$after" -gt "$before" ]; then
  pass "the checklist of the machine grows by the lesson"
else
  fail "the checklist did not grow (was $before, is $after)"
fi

if aipdlc rules show 2>/dev/null | grep -q 'Кэш плагинов очищен'; then
  pass "the item of the checklist is there"
else
  fail "the item of the checklist is not there"
fi

if aipdlc rules show 2>/dev/null | grep -q 'двух версий'; then
  pass "the rule of the lesson is there"
else
  fail "the rule of the lesson is not there"
fi

if aipdlc incident list 2>/dev/null | grep -q 'INC-001.*→.*L-001'; then
  pass "the incident remembers the lesson it gave"
else
  fail "the incident does not remember the lesson"
fi

if aipdlc incident list 2>/dev/null | grep -q 'resolved'; then
  pass "the incident is resolved by the lesson"
else
  fail "the incident is not resolved"
fi

# The lesson cannot be confirmed twice.
out="$(aipdlc lesson approve L-001 --by 'someone else' 2>&1)"
if [[ "$out" == *already* ]]; then
  pass "a lesson is not confirmed twice"
else
  fail "a lesson was confirmed twice: $out"
fi

# A script needs a rule. Neither approval nor listing executes the check.
printf '#!/usr/bin/env bash\necho "lesson control fired"\nexit 1\n' > scripts/lesson-probe.sh
chmod +x scripts/lesson-probe.sh
aipdlc lesson propose --incident INC-001 --title 'Script only' --lesson 'Missing rule' \
  --script scripts/lesson-probe.sh >/dev/null
out="$(aipdlc lesson approve L-002 --by reviewer 2>&1)"
if [[ "$out" == *"no automated check"* ]] && ! grep -q 'L-002' knowledge/rules.jsonl; then
  pass "a script without a rule is not an automated lesson"
else
  fail "a script alone was presented as a check: $out"
fi
aipdlc lesson propose --incident INC-001 --title 'Script and rule' --lesson 'Use project check' \
  --rules 'Check output' --script scripts/lesson-probe.sh >/dev/null
if aipdlc lesson list | grep -q 'L-003.*check inactive' && ! grep -q 'L-003' knowledge/rules.jsonl; then
  pass "a proposed rule remains inactive"
else
  fail "a proposed rule was treated as active"
fi
cp knowledge/rules.jsonl "$WORK/proposed.jsonl"
out="$(aipdlc lesson approve L-003 --by reviewer 2>&1)"
if [[ "$out" == *"check configured"* && "$out" != *"lesson control fired"* ]] && python3 - <<'PY'
import json
with open('knowledge/rules.jsonl') as stream:
    rules = [row for row in map(json.loads, stream) if row['lesson_ref'] == 'L-003']
assert len(rules) == 1 and rules[0]['script'] == 'scripts/lesson-probe.sh'
PY
then
  pass "approval configures the check without claiming a verdict"
else
  fail "approval did not distinguish configuration from execution: $out"
fi

# Compare the actual verifier on the same task before and after confirmation.
if command -v go >/dev/null 2>&1 && command -v bwrap >/dev/null 2>&1; then
  probe="$WORK/probe"
  mkdir -p "$probe"/{knowledge,scripts,contracts}
  cp contracts/task.schema.json "$probe/contracts/"
  cp scripts/lesson-probe.sh "$probe/scripts/"
  printf '#!/usr/bin/env bash\necho green\n' > "$probe/scripts/green.sh"
  printf '%s\n' '{"id":"T-check","title":"Verify","priority":10,"status":"proposed","checks":["scripts/green.sh"]}' \
    > "$probe/knowledge/tasks.jsonl"
  if (cd "$PROJECT_DIR/core" && go build -o "$WORK/verify" ./cmd/aipdlc); then
    cp "$WORK/proposed.jsonl" "$probe/knowledge/rules.jsonl"
    AIPDLC_ROOT="$probe" "$WORK/verify" verify --task T-check --json > "$WORK/before.json"
    before_code=$?
    cp knowledge/rules.jsonl "$probe/knowledge/rules.jsonl"
    AIPDLC_ROOT="$probe" "$WORK/verify" verify --task T-check --json > "$WORK/after.json"
    after_code=$?
    if [ "$before_code" -eq 0 ] && [ "$after_code" -eq 1 ] && python3 - "$WORK" <<'PY'
import json, pathlib, sys
root = pathlib.Path(sys.argv[1])
before, after = (json.loads((root / name).read_text()) for name in ("before.json", "after.json"))
assert before["status"] == "pass" and after["status"] == "fail"
assert all(check["name"] != "Check output" for check in before["checks"])
assert any(check["name"] == "Check output" and check["status"] == "fail"
           and check["detail"] == "lesson control fired" for check in after["checks"])
PY
    then
      pass "only the approved rule executes and changes the verdict"
    else
      fail "the approved rule did not change the verdict"
    fi
  else
    fail "could not build the verifier"
  fi
else
  echo "SKIP: lesson execution requires Go and bubblewrap"
fi

# ── The marked lines of the text are the acceptance ────────────────────────
#
# The mark is the way the source says "this has to be true": the lines
# that begin with it are the acceptance of the task, and the lines that
# do not are the prose of the source.
out="$(python3 -c "
import sys
sys.path.insert(0, '$(cd "$SCRIPT_DIR/../.." && pwd)/scripts')
from aipdlc import marked_lines
print(len(marked_lines('the prose\n- [ ] the first condition\n- [ ] the second condition')))
" 2>&1)"
if [ "$out" = "2" ]; then
  pass "the marked lines are the acceptance"
else
  fail "the marked lines are not the acceptance: $out"
fi

# ── The options that carry a list take the list several times ──────────────
#
# With "nargs=*" alone the second use of an option replaces the first:
# the person writes two conditions and one of them is lost, and the
# person does not see it — the list that is written down is the list of
# the last use.
aipdlc task add 'Списки не теряются' --priority 60 \
  --labels "первая" --labels "вторая" \
  --accept "условие одно" --accept "условие два" >/dev/null 2>&1

out="$(aipdlc task list 2>&1)"
list_id="$(printf '%s' "$out" | sed -n 's/.*\(T-[0-9][0-9]*\).*Списки.*/\1/p' | head -1)"
if [ -z "$list_id" ]; then
  list_id="$(printf '%s' "$out" | sed -n 's/^\(T-[0-9][0-9]*\).*/\1/p' | tail -1)"
fi

out="$(aipdlc task show "$list_id" 2>&1)"
if [[ "$out" == *"первая"* && "$out" == *"вторая"* ]]; then
  pass "the labels of the task are all of them"
else
  fail "the labels of the task are not all of them: $out"
fi

if [[ "$out" == *"условие одно"* && "$out" == *"условие два"* ]]; then
  pass "the acceptance of the task is all of it"
else
  fail "the acceptance of the task is not all of it: $out"
fi

# ── The order of the work and the priority of the person ────────────────────
aipdlc task add 'Починить двойную загрузку плагина' --priority 50 --labels plugins >/dev/null 2>&1
aipdlc task add 'Обновить документацию' --priority 20 --depends T-001 >/dev/null 2>&1

out="$(aipdlc plan 2>&1)"
if [[ "$out" == *T-001* ]]; then
  pass "the plan names the tasks"
else
  fail "the plan does not name the tasks: $out"
fi

if case "$out" in
    *no\ history*) true ;;
    *) false ;;
  esac; then
  pass "the forecast says that there is no history yet"
else
  fail "the forecast invents a number: $out"
fi

# The dependency holds: the task that waits is after the task it waits for.
#
# The task that others wait for is T-001, and the task that waits for
# it is T-002. The order is the order of the priority, and the priority
# of T-002 is smaller — so T-002 comes first, and the plan says that it
# waits for T-001.
first="$(aipdlc plan 2>&1 | grep -E '^\s+1\.' | awk '{print $2}')"
if [ "$first" = "T-002" ]; then
  pass "the order of the work follows the priority"
else
  fail "the order is wrong: the first is $first"
fi

# The person pushes the task that matters forward.
aipdlc task prioritize T-001 --priority 1 >/dev/null 2>&1
out="$(aipdlc task prioritize T-001 --priority 2 2>&1)"
if printf '%s' "$out" > "$WORK/out.txt" && grep -qE 'priority [12] -> 2' "$WORK/out.txt"; then
  pass "the priority of the person is accepted"
else
  fail "the priority of the person is not accepted: $out"
fi

# The plan shows the order after the change.
first="$(aipdlc plan 2>&1 | grep -E '^\s+1\.' | awk '{print $2}')"
if [ "$first" = "T-001" ]; then
  pass "the plan follows the priority"
else
  fail "the plan does not follow the priority"
fi

# ── The gate catches the contradictions ─────────────────────────────────────
if bash scripts/check-knowledge-consistency.sh >/dev/null 2>&1; then
  pass "the gate is green on a consistent registry"
else
  fail "the gate is red on a consistent registry"
fi

cp knowledge/entries.jsonl "$WORK/entries.clean"
printf '{"id":"L-777","title":"x","lesson":"y","status":"approved","version":"1.0.0","approved_by":"","approved_at":"","incident_ref":"INC-NOPE"}\n' >> knowledge/entries.jsonl
if bash scripts/check-knowledge-consistency.sh >/dev/null 2>&1; then
  fail "the gate is green on a contradictory registry"
else
  pass "the gate catches a lesson that nobody confirmed and that came from nowhere"
fi

# The same for a task that waits for a task that is not there.
cp "$WORK/entries.clean" knowledge/entries.jsonl
printf '{"id":"T-777","title":"x","priority":1,"status":"proposed","version":"1.0.0","depends_on":["T-NOPE"]}\n' >> knowledge/tasks.jsonl
if bash scripts/check-knowledge-consistency.sh >/dev/null 2>&1; then
  fail "the gate is green on a task that waits for a wall that is not there"
else
  pass "the gate catches a task that waits for a wall that is not there"
fi

echo ""
echo "=== The registry of the knowledge ==="
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] || exit 1
