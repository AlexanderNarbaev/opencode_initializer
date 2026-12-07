#!/usr/bin/env bash
# scan-secrets.sh — fail when a real provider key or token is committed.
#
# The previous inline hook used the pattern "[a-zA-Z0-9_-]{32,}", which matches
# every base64 integrity hash in package-lock.json (301 matches) and therefore
# blocked every commit that touched the lock file. This script matches only
# the shapes a real credential has:
#
#   sk-...          provider API keys (OpenAI, MiniMax, Anthropic, ...)
#   sk-cp-...       prepaid token-plan keys
#   tp-...          token-plan keys
#   ghp_/gho_/ghu_/ghs_/ghr_  GitHub tokens
#   glpat-          GitLab tokens
#   xox[baprs]-     Slack tokens
#   AKIA[0-9A-Z]{16}          AWS access key ids
#   AIza[0-9A-Za-z_-]{35}     Google API keys
#
# A key is reported with its file and line but never printed in full: only the
# first 6 and the last 4 characters are shown.
set -uo pipefail

PATTERNS='sk-cp-[A-Za-z0-9_-]{16,}|sk-api-[A-Za-z0-9_-]{16,}|sk-[A-Za-z0-9_-]{24,}|tp-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|gho_[A-Za-z0-9]{20,}|ghu_[A-Za-z0-9]{20,}|ghs_[A-Za-z0-9]{20,}|ghr_[A-Za-z0-9]{20,}|glpat-[A-Za-z0-9_-]{16,}|xox[baprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}'

# Files that legitimately contain example or placeholder values.
# The tests directory is NOT excluded wholesale: a test fixture that needs a
# secret-shaped string must opt out with the marker comment
# "secret-scan: fixture" on the line itself.
EXCLUDE_RE='(\.pre-commit-config\.yaml|\.env\.example|/docs/|/site/|package-lock\.json|/upstream/|\.gitignore|\.md$)'

FOUND=0
RED=""; NC=""
if [ -t 1 ]; then
  RED="$(printf '\033[0;31m')"; NC="$(printf '\033[0m')"
fi

for file in "$@"; do
  [ -f "$file" ] || continue
  case "$file" in
    *"/.git/"*) continue ;;
  esac
  # Skip the excluded trees.
  printf '%s' "$file" | grep -qE "$EXCLUDE_RE" && continue

  # A match is only a secret when it is not obviously a placeholder.
  while IFS= read -r hit; do
    [ -z "$hit" ] && continue
    line="${hit%%:*}"
    text="${hit#*:}"
    case "$text" in
      *'REDACTED'*|*'redacted'*|*'YOUR_'*|*'your_'*|*'xxxxx'*|*'XXXXX'*|*'placeholder'*|*'PLACEHOLDER'*|*'<your'*|*'${'*|*'$('*)
        continue
        ;;
    esac
    # An explicit opt-out marker on the same line.
    if sed -n "${line}p" "$file" 2>/dev/null | grep -q 'secret-scan:[[:space:]]*fixture'; then
      continue
    fi
    # A 40-char hex string is a git SHA, not a key.
    if printf '%s' "$text" | grep -qE '^[0-9a-f]{40}$'; then
      continue
    fi
    printf '%sSECRET%s %s:%s  %s…%s\n' \
      "$RED" "$NC" "$file" "$line" "$(printf '%s' "$text" | cut -c1-6)" \
      "$(printf '%s' "$text" | rev | cut -c1-4 | rev)"
    FOUND=$((FOUND + 1))
  done <<EOF
$(grep -nEo "$PATTERNS" "$file" 2>/dev/null)
EOF
done

if [ "$FOUND" -gt 0 ]; then
  echo "secret-scan: FAIL ($FOUND potential secret(s))" >&2
  exit 1
fi
exit 0
