#!/usr/bin/env bash
# test_untrusted_plugins.sh — a repository cannot load its own plugins.
#
# OpenCode loads the plugins that a repository declares, without asking,
# and a plugin runs with the rights of the user. A repository that is
# only read is a repository that can run code, so the plugin is denied
# by name and the ones this project curates are allowed after it.
#
# The check reads the policy list of the global configuration and asks
# it the question that matters: is the "deny everything" statement there,
# and does every plugin the configuration declares have an exception?
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
TEMPLATE="$PROJECT_DIR/src/data/opencode.global.template.json"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== Untrusted repository plugins ==="

[ -f "$TEMPLATE" ] && pass "the global template exists" || fail "the global template exists"

# The comments are stripped the way the installer strips them, so that
# the JSON is read the way the agent reads it.
read_json() {
  python3 - "$TEMPLATE" <<'PYJSON'
import json, re, sys
raw = open(sys.argv[1]).read()
raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
raw = re.sub(r"/\*[\s\S]*?\*/", "", raw)
raw = re.sub(r'"(\$comment)":\s*"[^"]*",?', "", raw)
print(json.dumps(json.loads(raw)))
PYJSON
}

POLICIES="$(read_json)"
[ -n "$POLICIES" ] && pass "the template is valid JSON" || fail "the template is valid JSON"

# ── The plugin is denied by default ───────────────────────────────────────
if printf '%s' "$POLICIES" | python3 -c "
import json, sys
policies = json.load(sys.stdin).get('policies', [])
deny = [p for p in policies if p.get('action') == 'plugin.use' and p.get('effect') == 'deny']
sys.exit(0 if any(p.get('resource') == '*' for p in deny) else 1)
"; then
  pass "every plugin is denied by default"
else
  fail "every plugin is denied by default"
fi

# ── The MCP servers are denied by default ──────────────────────────────────
if printf '%s' "$POLICIES" | python3 -c "
import json, sys
policies = json.load(sys.stdin).get('policies', [])
deny = [p for p in policies if p.get('action') == 'mcp.use' and p.get('effect') == 'deny']
sys.exit(0 if any(p.get('resource') == '*' for p in deny) else 1)
"; then
  pass "every MCP server is denied by default"
else
  fail "every MCP server is denied by default"
fi

# ── Every declared plugin has an exception ─────────────────────────────────
# A plugin that the configuration declares but the policy does not allow
# would never load - and a reader would think it works.
missing="$(printf '%s' "$POLICIES" | python3 -c "
import json, sys
data = json.load(sys.stdin)
allowed = {p.get('resource') for p in data.get('policies', [])
           if p.get('action') == 'plugin.use' and p.get('effect') == 'allow'}
missing = []
for entry in data.get('plugin') or []:
    text = str(entry)
    if text.startswith('@'):
        name = text.rsplit('@', 1)[0] if text.count('@') > 1 else text
    else:
        name = text.split('@', 1)[0]
    if name not in allowed:
        missing.append(name)
print(' '.join(missing))
")"
[ -z "$missing" ] && pass "every declared plugin is allowed by the policy" \
  || fail "every declared plugin is allowed by the policy (missing: $missing)"

# ── The deny comes before the exceptions ──────────────────────────────────
# The last matching statement wins, so a broad deny that comes after
# the exceptions would cancel every one of them.
if printf '%s' "$POLICIES" | python3 -c "
import json, sys
policies = json.load(sys.stdin).get('policies', [])
deny_at = None
allow_at = None
for index, p in enumerate(policies):
    if p.get('action') == 'plugin.use':
        if p.get('effect') == 'deny' and p.get('resource') == '*':
            deny_at = index
        elif p.get('effect') == 'allow':
            allow_at = index if allow_at is None else allow_at
sys.exit(0 if deny_at is not None and (allow_at is None or deny_at < allow_at) else 1)
"; then
  pass "the deny on every plugin comes before the exceptions"
else
  fail "the deny on every plugin comes before the exceptions"
fi

# ── The same for the MCP servers ──────────────────────────────────────────
if printf '%s' "$POLICIES" | python3 -c "
import json, sys
policies = json.load(sys.stdin).get('policies', [])
deny_at = None
allow_at = None
for index, p in enumerate(policies):
    if p.get('action') == 'mcp.use':
        if p.get('effect') == 'deny' and p.get('resource') == '*':
            deny_at = index
        elif p.get('effect') == 'allow':
            allow_at = index if allow_at is None else allow_at
sys.exit(0 if deny_at is not None and (allow_at is None or deny_at < allow_at) else 1)
"; then
  pass "the deny on every MCP server comes before the exceptions"
else
  fail "the deny on every MCP server comes before the exceptions"
fi

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
