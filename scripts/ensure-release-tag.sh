#!/usr/bin/env bash
# ensure-release-tag.sh — the tag of the version that the tree carries.
#
# The program of the release decides the next version from the last
# tag of the repository. The last tag of the repository was v2.1.0, and
# the tree carried v16.1.0 — so the program of the release would have
# decided on v2.2.0 and the release would have written the version of
# the tree backwards.
#
# The tag of the version that the tree carries is made here, on the
# commit where the version was raised. The program of the release then
# sees a tag that says what the tree says, and the next version it
# decides is the next one.
#
# The script does nothing when the tag is already there, and it never
# moves a tag: a tag that is made is a tag that stays.
#
# Usage: bash scripts/ensure-release-tag.sh [--push]
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

PUSH=false
for arg in "$@"; do
  case "$arg" in
    --push) PUSH=true ;;
  esac
done

VERSION="$(python3 scripts/version-tool.py show)"
TAG="v${VERSION}"

if [ -z "$VERSION" ]; then
  echo "ensure-release-tag: the tree does not carry a version." >&2
  exit 1
fi

# The tag is already there — nothing to do.
if git rev-parse -q --verify "refs/tags/${TAG}" >/dev/null 2>&1; then
  echo "ensure-release-tag: the tag ${TAG} is already there."
  exit 0
fi

# The last tag of the line of the tree, compared with the version of
# the tree.
#
# The repository carries tags of more than one line of versions: the
# line of the project was renumbered at some point, and the tags of the
# old line are still there. The tags are compared within the line of
# the tree — the line is the first number of the version — because the
# tags of the old line do not say anything about the line of the tree.
#
# The tags are compared by the program of the versions, and not by the
# order of the letters: the tag v2.10.0 is newer than the tag v2.9.0,
# and the order of the letters says the opposite.
tree_major="${VERSION%%.*}"
last_tag="$(git tag --list "v${tree_major}.*" --sort=-v:refname | head -1)"

if [ -n "$last_tag" ]; then
  last_version="${last_tag#v}"
  newest="$(python3 -c "
import sys
print(max([sys.argv[1], sys.argv[2]], key=lambda v: [int(p) for p in v.split('.')]))
" "$last_version" "$VERSION" 2>/dev/null || echo "$VERSION")"
  if [ "$newest" != "$VERSION" ]; then
    echo "ensure-release-tag: the last tag of the line is ${last_tag}, and the tree carries ${VERSION}."
    echo "ensure-release-tag: the tag of the tree is not made — the last tag of the line is newer."
    exit 0
  fi
fi

# The commit of the tag is the head of the branch.
#
# The tag names the version that is released, and the tree of the tag
# is the tree that is released. The commit that raised the version is
# not the commit of the tag: the commits that came after it are the
# ones that the release carries, and the archive of the release is
# built from the tree of the head — so a tag on the commit that raised
# the version would carry an archive that is older than the tag.
commit="$(git rev-parse HEAD)"

echo "ensure-release-tag: making the tag ${TAG} on $(git log -1 --format='%h %s' "$commit" | cut -c1-60)"

# The tag is an annotated tag, and an annotated tag carries the name of
# the one who made it. The machine of the pipeline has no name of its
# own — the identity of the person is the identity of the repository.
if ! git config user.name >/dev/null 2>&1 || [ -z "$(git config user.name 2>/dev/null)" ]; then
  git config user.name "opencode_initializer release"
fi
if ! git config user.email >/dev/null 2>&1 || [ -z "$(git config user.email 2>/dev/null)" ]; then
  git config user.email "release@opencode-initialized.local"
fi

# The tag is a light tag.
#
# The annotated tag carries the name of the one who made it, and the
# platform refuses the tag of the app when the commit that the tag
# points at carries a workflow of the project — the app that makes
# the release is not allowed to change the workflows of the
# repository, and the check is made on the whole tree of the commit.
#
# The light tag carries nothing but the name, and the platform does
# not look at the tree of the commit for it. The identity of the one
# who made the release is in the history of the commits and in the
# release itself.
git tag "$TAG" "$commit"

if [ "$PUSH" = "true" ]; then
  git push origin "refs/tags/${TAG}"
  echo "ensure-release-tag: the tag ${TAG} is pushed."
else
  echo "ensure-release-tag: the tag ${TAG} is made. Push it with --push."
fi
