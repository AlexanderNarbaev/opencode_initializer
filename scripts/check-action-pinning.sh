#!/usr/bin/env bash
# check-action-pinning.sh — every action is pinned to a commit.
#
# A tag is a name that can be moved. A commit is not. The workflows of
# this project run with the permissions of the repository, so the
# thing that runs there is the thing that has to be known.
#
# The check reads the workflows and fails when one of them names a
# tag, a branch, or nothing at all.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
WORKFLOW_DIR="$PROJECT_DIR/.github/workflows"

fail_count=0
checked=0

if [ ! -d "$WORKFLOW_DIR" ]; then
  echo "action-pinning: OK (no workflows to check)"
  exit 0
fi

for workflow in "$WORKFLOW_DIR"/*.yml "$WORKFLOW_DIR"/*.yaml; do
  [ -f "$workflow" ] || continue
  name="$(basename "$workflow")"

  while IFS= read -r line; do
    case "$line" in
      *uses:*) ;;
      *) continue ;;
    esac

    # A local action is part of this repository: it is pinned by being
    # in it.
    case "$line" in
      *'uses: ./'*) continue ;;
      *'uses: docker://'*) continue ;;
    esac

    reference="$(printf '%s' "$line" | sed 's/.*uses:[[:space:]]*//' | sed 's/[[:space:]]*#.*$//' | tr -d '"'"'"' ')"
    [ -n "$reference" ] || continue
    checked=$((checked + 1))

    # The reference is pinned when what follows the "@" is a commit
    # hash: forty characters of hexadecimal.
    if ! printf '%s' "$reference" | grep -qE '@[a-f0-9]{40}$'; then
      echo "  VIOLATION: $name names the action '$reference' by a tag or a branch." >&2
      echo "  Pin it to the commit it stands for, with the version in a comment:" >&2
      echo "    uses: owner/action@<sha> # v1" >&2
      fail_count=$((fail_count + 1))
    fi
  done < "$workflow"
done

if [ "$fail_count" -gt 0 ]; then
  echo "action-pinning: FAIL ($fail_count action(s) are not pinned to a commit)" >&2
  exit 1
fi

echo "action-pinning: OK ($checked actions are pinned to a commit)"
exit 0
