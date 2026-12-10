#!/usr/bin/env bash
set -euo pipefail
# NOTE: Standalone script — intentionally uses raw curl (not _curl()) for portability.
# Does not source helpers.sh to avoid dependency on full setup environment.
RED="[0;31m"; GREEN="[0;32m"; YELLOW="[1;33m"; NC="[0m"
# The cost guard runs before the call that would spend the money.
#
# A budget that is only reported is not a limit - it is a measurement of a
# thing that already happened. The check has to be before the call, and the
# call has to be skipped when the budget is reached.
#
# The guard is asked about the provider by its registry name; a provider
# that has no budget is never stopped.
GUARD="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/cost-guard.py"

check() {
  local name="$1" url="$2" model="$3" key="$4" registry="${5:-}"
  printf "  %-20s " "$name"
  if [ -z "$key" ]; then echo -e "${YELLOW}SKIP${NC}"; return; fi
  # The budget is checked before the request, not after it.
  if [ -n "$registry" ] && [ -f "$GUARD" ] && command -v python3 >/dev/null 2>&1; then
    if ! python3 "$GUARD" --provider "$registry" --quiet >/dev/null 2>&1; then
      echo -e "${YELLOW}BUDGET${NC}"
      return
    fi
  fi
  local resp status
  resp=$(curl -s -w "
%{http_code}" --connect-timeout 8 --max-time 10 --connect-timeout 5 -X POST "$url" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer ${key}" \
    -d "{\"model\":\"${model}\",\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}],\"max_tokens\":3}" 2>&1)
  status=$(echo "$resp" | tail -1)
  case "$status" in
    200) echo -e "${GREEN}OK${NC}" ;;
    401|403) echo -e "${YELLOW}AUTH FAIL${NC}" ;;
    402) echo -e "${YELLOW}PAYMENT REQUIRED${NC}" ;;
    *) echo -e "${RED}FAIL (HTTP ${status})${NC}" ;;
  esac
}
echo "=== Provider Health Check ==="
check "DeepSeek"  "https://api.deepseek.com/v1/chat/completions" "deepseek-chat" "${DEEPSEEK_API_KEY:-}" "deepseek"
check "z.ai"      "https://api.z.ai/api/paas/v4/chat/completions" "glm-5.2" "${ZAI_API_KEY:-}"
check "MiniMax"   "https://api.minimax.io/v1/chat/completions" "MiniMax-M3" "${MINIMAX_API_KEY:-}"
check "xAI"       "https://api.x.ai/v1/chat/completions" "grok-4.3" "${XAI_API_KEY:-}"
check "OpenAI"    "https://api.openai.com/v1/chat/completions" "gpt-5.5" "${OPENAI_API_KEY:-}"
check "Groq"      "https://api.groq.com/openai/v1/chat/completions" "llama-4-maverick" "${GROQ_API_KEY:-}"
check "Ollama"    "http://localhost:11434/v1/chat/completions" "llama3.2" "ollama"
echo "Done."
