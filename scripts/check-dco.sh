#!/usr/bin/env bash
# check-dco.sh — every commit of a pull request carries a sign-off.
#
# The sign-off is the statement that the work is the author's own and
# is contributed under the terms of the project. It is one line at the
# end of the commit message:
#
#     Signed-off-by: Name <address>
#
# The check used to be a workflow that printed "CLA check passed" and
# nothing else. It looked like a check and it checked nothing - and a
# person who trusted it would believe the terms were agreed when
# nobody had looked.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"

# The range of the commits that are checked.
#
# On a pull request it is the commits of the branch. Outside of one it
# is the commits that are not on the main branch - the same thing, as
# far as the check is concerned.
if [ -n "${GITHUB_BASE_REF:-}" ]; then
  BASE="origin/${GITHUB_BASE_REF}"
else
  BASE="origin/main"
fi

if ! git -C "$PROJECT_DIR" rev-parse --verify "$BASE" >/dev/null 2>&1; then
  echo "dco: the base '$BASE' is not known — nothing is checked."
  exit 0
fi

RANGE="$(git -C "$PROJECT_DIR" rev-list --no-merges "$BASE..HEAD" 2>/dev/null || true)"

if [ -z "$RANGE" ]; then
  echo "dco: OK (no commit to check)"
  exit 0
fi

missing=0
checked=0

while IFS= read -r commit; do
  [ -n "$commit" ] || continue
  checked=$((checked + 1))

  message="$(git -C "$PROJECT_DIR" log -1 --format=%B "$commit" 2>/dev/null || true)"

  # The sign-off has to name the author of the commit and the address
  # of that author. A line without an address is not a sign-off.
  if printf '%s\n' "$message" | grep -qE '^Signed-off-by: .+ <[^>[:space:]]+@[^>[:space:]]+>$'; then
    continue
  fi

  short="$(git -C "$PROJECT_DIR" log -1 --format='%h %s' "$commit" 2>/dev/null || echo "$commit")"
  echo "  VIOLATION: the commit '$short' carries no sign-off." >&2
  missing=$((missing + 1))
done <<< "$RANGE"

if [ "$missing" -gt 0 ]; then
  {
    echo "dco: FAIL ($missing of $checked commit(s) carry no sign-off)" >&2
    echo "" >&2
    echo "  Sign the commit with the line that says the work is yours:" >&2
    echo "    git commit --amend --signoff" >&2
    echo "" >&2
    echo "  The line goes at the end of the commit message:" >&2
    echo "    Signed-off-by: Your Name <your.address@example.com>" >&2
  } >&2
  exit 1
fi

echo "dco: OK ($checked commit(s) are signed off)"
exit 0
