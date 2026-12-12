#!/usr/bin/env bash
# A budget that is only reported is not a limit.
#
# It is a measurement of a thing that already happened. The limit has
# to be checked before the call that would spend the money, and it has
# to stop the work when it is reached.
#
# There is no hook before the call of a model, so the policy of the
# provider is the only place where the call can be stopped - and the
# policy of the global configuration outranks the policy of a project.
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); echo "  ok   $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL $1"; }

WORK="$(mktemp -d /tmp/cost-breaker.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT

# ── A record that spends more than the budget ──────────────────────────────
NOW="$(python3 -c 'import time; print(int(time.time()*1000))')"
python3 -c "
import json, os
now = '''$NOW'''
record = {
    'type': 'tokens', 'role': 'assistant',
    'provider': 'deepseek', 'model': 'deepseek-flash',
    '_ts': int(now), 'cost': 12.5,
}
with open(os.path.join('''$WORK''', 'events.jsonl'), 'w') as handle:
    handle.write(json.dumps(record) + '\n')
"

# ── The call is not allowed ─────────────────────────────────────────────────
verdict="$(python3 "$PROJECT_DIR/scripts/cost-guard.py" \
  --provider deepseek \
  --events "$WORK/events.jsonl" \
  --json 2>/dev/null)"

case "$verdict" in
  *'"allowed": false'*) pass "the call is not allowed when the budget is reached" ;;
  *) fail "the call is not allowed when the budget is reached" ;;
esac

# ── The limit is written into the configuration ─────────────────────────────
cat > "$WORK/opencode.json" <<'JSON'
{
  "policies": [
    {"action": "provider.use", "resource": "*", "effect": "deny"},
    {"action": "provider.use", "resource": "deepseek", "effect": "allow"}
  ]
}
JSON

python3 "$PROJECT_DIR/scripts/cost-guard.py" \
  --provider deepseek \
  --events "$WORK/events.jsonl" \
  --config "$WORK/opencode.json" \
  --apply >/dev/null 2>&1

limit_count="$(python3 -c "
import json
data = json.load(open('$WORK/opencode.json'))
policies = data.get('policies') or []
print(len([p for p in policies
           if isinstance(p, dict) and 'cost-guard' in str(p.get('\$comment', ''))]))
")"

if [ "$limit_count" = "1" ]; then
  pass "the limit is written into the configuration"
else
  fail "the limit is written into the configuration (found $limit_count)"
fi

# ── The denial comes after the allowance ───────────────────────────────────
# The last matching statement wins, so the denial has to be last.
order="$(python3 -c "
import json
data = json.load(open('$WORK/opencode.json'))
policies = data.get('policies') or []
last = policies[-1] if policies else {}
print(last.get('effect', '?'), last.get('resource', '?'))
")"

case "$order" in
  "deny deepseek") pass "the denial comes after the allowance" ;;
  *) fail "the denial comes after the allowance (last: $order)" ;;
esac

# ── The limit is taken away when the budget is not reached anymore ─────────
python3 "$PROJECT_DIR/scripts/cost-guard.py" \
  --provider deepseek \
  --config "$WORK/opencode.json" \
  --apply >/dev/null 2>&1

limit_count="$(python3 -c "
import json
data = json.load(open('$WORK/opencode.json'))
policies = data.get('policies') or []
print(len([p for p in policies
           if isinstance(p, dict) and 'cost-guard' in str(p.get('\$comment', ''))]))
")"

if [ "$limit_count" = "0" ]; then
  pass "the limit is taken away when the budget is not reached"
else
  fail "the limit is taken away when the budget is not reached (found $limit_count)"
fi

# ── The generator applies the limit ────────────────────────────────────────
if grep -q '_cost_guard_apply' "$PROJECT_DIR/src/lib/18-opencode-json.sh"; then
  pass "the generator applies the limit"
else
  fail "the generator applies the limit"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ]
