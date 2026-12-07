#!/usr/bin/env bash
# credential-check.sh — verify that every configured provider key really works.
#
# Why this exists: OpenCode v2 stores credentials in an SQLite table
# (~/.local/share/opencode/opencode.db, table "credential"), while the legacy
# ~/.local/share/opencode/auth.json can still hold an older key. When the two
# disagree, the legacy file wins for some routes and a pay-as-you-go key can
# silently replace a prepaid token-plan key. The visible symptom is a
# successful call in one client and HTTP 402 "insufficient balance" from the
# same key in a direct API call.
#
# This script:
#   1. Lists every credential store on the machine with a fingerprint (never
#      prints a key).
#   2. Sends one real request per provider endpoint and reports the status.
#   3. Flags a mismatch between the stores and a token-plan key that is
#      rejected by the API.
#
# Secrets are never printed: only a SHA-256 prefix and the length.
set -uo pipefail

RED=""; GREEN=""; YELLOW=""; NC=""
if [ -t 1 ]; then
  RED="$(printf '\033[0;31m')"; GREEN="$(printf '\033[0;32m')"
  YELLOW="$(printf '\033[1;33m')"; NC="$(printf '\033[0m')"
fi

FINDINGS=0
ok()   { printf "  %sOK%s    %s\n" "$GREEN" "$NC" "$1"; }
warn() { printf "  %sWARN%s  %s\n" "$YELLOW" "$NC" "$1"; FINDINGS=$((FINDINGS + 1)); }
bad()  { printf "  %sFAIL%s  %s\n" "$RED" "$NC" "$1"; FINDINGS=$((FINDINGS + 1)); }
info() { printf "        %s\n" "$1"; }
head1() { printf "\n=== %s ===\n" "$1"; }

have() { command -v "$1" >/dev/null 2>&1; }
fingerprint() {
  # 12 hex chars of SHA-256 plus the length; never the key itself.
  printf '%s' "$1" | sha256sum | cut -c1-12
}

opencode_db="${OPENCODE_DB:-$HOME/.local/share/opencode/opencode.db}"
opencode_auth="$HOME/.local/share/opencode/auth.json"
dsh_creds="${DSH_CREDENTIALS:-$HOME/.dsh/.credentials.yaml}"

# Reads a scalar value out of a flat YAML without a YAML parser.
yaml_value() {
  sed -n "s/^[[:space:]]*$1:[[:space:]]*//p" "$2" 2>/dev/null | head -1
}

# ── Credential stores ─────────────────────────────────────────────────────
head1 "Credential stores"

mm_dsh=""; xm_dsh=""; ds_dsh=""
if [ -f "$dsh_creds" ]; then
  ok "DSH credentials: $dsh_creds"
  mm_dsh="$(yaml_value MINIMAX_API_KEY "$dsh_creds")"
  xm_dsh="$(yaml_value XIAOMI_TOKEN_PLAN_SGP_API_KEY "$dsh_creds")"
  ds_dsh="$(yaml_value DEEPSEEK_API_KEY "$dsh_creds")"
  [ -n "$mm_dsh" ] && info "DSH MINIMAX_API_KEY           sha=$(fingerprint "$mm_dsh") len=${#mm_dsh}"
  [ -n "$xm_dsh" ] && info "DSH XIAOMI_TOKEN_PLAN_SGP_KEY  sha=$(fingerprint "$xm_dsh") len=${#xm_dsh}"
  [ -n "$ds_dsh" ] && info "DSH DEEPSEEK_API_KEY           sha=$(fingerprint "$ds_dsh") len=${#ds_dsh}"
else
  warn "no DSH credential file at $dsh_creds"
fi

# OpenCode v2 keeps credentials in the "credential" table. The value is a JSON
# blob like {"type":"key","key":"..."} - only the key field is the secret.
mm_db=""; xm_db=""
if [ -f "$opencode_db" ] && have python3; then
  ok "OpenCode v2 credential table: $opencode_db"
  credential_rows() {
    python3 - "$opencode_db" <<'PYSQL' 2>/dev/null
import json, sqlite3, sys
try:
    con = sqlite3.connect(f"file:{sys.argv[1]}?mode=ro", uri=True)
    for integ, val in con.execute("select integration_id, value from credential;"):
        if isinstance(val, bytes):
            val = val.decode("utf8", "ignore")
        try:
            obj = json.loads(val)
            key = obj.get("key", "") if isinstance(obj, dict) else ""
        except Exception:
            key = val
        if key:
            print(f"{integ}|{key}")
except Exception:
    pass
PYSQL
  }
  while IFS='|' read -r integ val; do
    [ -z "$integ" ] && continue
    case "$integ" in
      minimax-coding-plan) mm_db="$val" ;;
      xiaomi-token-plan-sgp) xm_db="$val" ;;
    esac
    info "$(printf '%-26s sha=%s len=%s' "$integ" "$(fingerprint "$val")" "${#val}")"
  done <<EOF
$(credential_rows)
EOF
elif [ -f "$opencode_db" ]; then
  warn "python3 is not installed - cannot read the OpenCode credential table"
else
  warn "no OpenCode credential database at $opencode_db"
fi

mm_auth=""; xm_auth=""
if [ -f "$opencode_auth" ] && have python3; then
  ok "legacy auth.json: $opencode_auth"
  auth_keys() {
    python3 - "$opencode_auth" <<'PYAUTH' 2>/dev/null
import json, sys
try:
    data = json.load(open(sys.argv[1]))
except Exception:
    sys.exit(0)
for name, entry in data.items():
    if isinstance(entry, dict) and entry.get("key"):
        print(f"{name}|{entry['key']}")
PYAUTH
  }
  while IFS='|' read -r name val; do
    [ -z "$name" ] && continue
    case "$name" in
      minimax-coding-plan) mm_auth="$val" ;;
      xiaomi-token-plan-sgp) xm_auth="$val" ;;
    esac
    info "$(printf '%-26s sha=%s len=%s' "$name" "$(fingerprint "$val")" "${#val}")"
  done <<EOF
$(auth_keys)
EOF
else
  info "no legacy auth.json (fine on a clean v2 install)"
fi

# ── Mismatch between the stores ───────────────────────────────────────────
head1 "Store consistency"
before="$FINDINGS"
if [ -n "$mm_db" ] && [ -n "$mm_auth" ] && [ "$mm_db" != "$mm_auth" ]; then
  bad "minimax-coding-plan differs between the v2 database and auth.json"
  info "db   sha=$(fingerprint "$mm_db") len=${#mm_db}"
  info "json sha=$(fingerprint "$mm_auth") len=${#mm_auth}"
  info "the v2 database is the source of truth; the legacy file is stale"
fi
if [ -n "$mm_db" ] && [ -n "$mm_dsh" ] && [ "$mm_db" != "$mm_dsh" ]; then
  warn "minimax-coding-plan differs between OpenCode and DSH"
  info "opencode sha=$(fingerprint "$mm_db") | dsh sha=$(fingerprint "$mm_dsh")"
fi
[ "$FINDINGS" -eq "$before" ] && ok "all stores agree on the configured keys"

# ── Live API probe ───────────────────────────────────────────────────────
head1 "Live API probe"

probe() {
  # probe <label> <url> <auth-header> <key> <body>
  # <auth-header> is either "x-api-key" or "Authorization"; the latter gets
  # the Bearer prefix, which is mandatory for the OpenAI-compatible routes.
  local label="$1" url="$2" header="$3" key="$4" body="$5" code
  local value="$key"
  [ "$header" = "Authorization" ] && value="Bearer $key"
  code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 20 -X POST "$url" \
    -H 'Content-Type: application/json' -H "$header: $value" -d "$body" 2>/dev/null)"
  case "$code" in
    200) ok "$label -> HTTP 200" ;;
    401|403) bad "$label -> HTTP $code (key rejected or wrong endpoint)" ;;
    402) bad "$label -> HTTP 402 (pay-as-you-go balance exhausted; a token-plan key is needed)" ;;
    404) warn "$label -> HTTP 404 (endpoint not found for this key type)" ;;
    000) warn "$label -> no answer (network)" ;;
    *) warn "$label -> HTTP $code" ;;
  esac
}

mm_key="${mm_db:-$mm_dsh}"
xm_key="${xm_db:-$xm_dsh}"

if [ -n "$mm_key" ]; then
  probe "MiniMax token plan (anthropic)" "https://api.minimax.io/anthropic/v1/messages" \
    "x-api-key" "$mm_key" \
    '{"model":"MiniMax-M3.1-Flash","max_tokens":8,"messages":[{"role":"user","content":"hi"}]}'
else
  warn "no MiniMax key found in any store"
fi

if [ -n "$xm_key" ]; then
  probe "Xiaomi token plan (sgp)" "https://token-plan-sgp.xiaomimimo.com/v1/chat/completions" \
    "Authorization" "$xm_key" \
    '{"model":"mimo-v2.6-flash","messages":[{"role":"user","content":"hi"}],"max_tokens":8}'
else
  warn "no Xiaomi key found in any store"
fi

ds_key="${ds_dsh:-$(yaml_value DEEPSEEK_API_KEY "$dsh_creds")}"
if [ -n "$ds_key" ]; then
  probe "DeepSeek (pay as you go)" "https://api.deepseek.com/v1/chat/completions" \
    "Authorization" "$ds_key" \
    '{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"max_tokens":8}'
fi

printf "\n"
if [ "$FINDINGS" -gt 0 ]; then
  printf "%s%d finding(s)%s\n" "$YELLOW" "$FINDINGS" "$NC"
else
  printf "%sAll credentials verified.%s\n" "$GREEN" "$NC"
fi
exit 0
