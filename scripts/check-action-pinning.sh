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

# The mirror of the project is asked once.
#
# The gate checks that every action is pinned to a commit, and it checks
# that the commit is there by asking the mirror of the project. The
# mirror is asked once, and the answer decides whether the rest is asked
# at all: a network that is not there must not turn the gate into a
# hang, and the form of the reference is checked without it.
ONLINE="no"
if timeout 15 gh api rate_limit --jq '.rate.limit' >/dev/null 2>&1; then
  ONLINE="yes"
fi

if [ ! -d "$WORKFLOW_DIR" ]; then
  echo "action-pinning: OK (no workflows to check)"
  exit 0
fi

if [ "$ONLINE" != yes ]; then
  echo "action-pinning: GitHub unavailable, checking immutable references offline" >&2
  if [ -n "${GH_TOKEN:-}${GITHUB_TOKEN:-}" ]; then
    echo "action-pinning: authenticated verification unavailable" >&2
    exit 1
  fi
fi
for workflow in "$WORKFLOW_DIR"/*.yml "$WORKFLOW_DIR"/*.yaml "$WORKFLOW_DIR"/../actions/*/action.yml; do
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
      continue
    fi

    [ "$ONLINE" = yes ] || continue

    # The commit has to exist.
    #
    # Forty characters of hexadecimal are not a commit: a commit that
    # was written by hand is forty characters of hexadecimal that name
    # nothing, and the pipeline of the project fails on it — after the
    # release of the project was prepared and the tag was pushed.
    #
    # The check asks the mirror of the project, and it asks once per
    # commit: the answer is kept, because the check runs on every
    # commit of the project and the answer does not change.
    sha="${reference##*@}"
    # The repository of the action is everything before the name of the
    # action, and the name of the action is the last part of the path.
    #
    # The cut was made at the last "@", and the path of the action was
    # left in it — so the mirror of the project was asked about a
    # repository called "owner/action", and the answer was always that
    # the commit is not there.
    # The repository of the action is everything before the last slash
    # of the path of the action: "owner/action" and "owner/repository/
    # action" are both of them.
    # The repository of the action is the path of the action without its
    # last part — but only when the path has a repository of its own.
    #
    # The path of an action is "owner/repository/action" or
    # "owner/action": the first has a repository, the second does not.
    _action_path="${reference%@*}"
    _slashes="$(printf '%s' "$_action_path" | tr -cd '/' | wc -c | tr -d ' ')"
    if [ "${_slashes:-0}" -ge 2 ]; then
      owner_repo="${_action_path%/*}"
    else
      owner_repo="$_action_path"
    fi
    # The answer of the network has a bound.
    #
    # The mirror of the project asks GitHub about the commit of every
    # action, and a network that is not there must not hang the gate:
    # a gate that hangs is a gate that says nothing.
    answer="$(timeout 20 gh api "repos/${owner_repo}/commits/${sha}" --jq '.sha' 2>/dev/null || true)"

    if [ -z "$answer" ]; then
      # The mirror of the project cannot be asked (no network, no
      # rights). The form of the reference is checked above, and the
      # existence of the commit is not checked here.
      if [ -n "${GH_TOKEN:-}${GITHUB_TOKEN:-}" ]; then
        echo "  VIOLATION: $name pins the action '$reference' to a commit that does not exist." >&2
        fail_count=$((fail_count + 1))
      fi
      continue
    fi

    if [ "$answer" != "$sha" ]; then
      echo "  VIOLATION: $name pins the action '$reference' to a commit that is not there." >&2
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
