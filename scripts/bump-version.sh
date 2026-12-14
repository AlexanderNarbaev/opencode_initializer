#!/usr/bin/env bash
# scripts/bump-version.sh — raise the version of the project.
#
# The version of the project lives in many places, and the list of the
# places is one file: src/data/version-sources.json. The program of the
# list writes the version in every place of it, and the gate that says
# that the places agree reads the same file — so neither of them can
# forget a place.
#
# The raise of the version is a commit like any other: it goes through
# the checks of the project, and it is merged like any other. The
# release of the project is made afterwards, from the commit that
# carries the version.
#
# The order of the two matters. The program of the release of the
# project used to make the commit of the version itself, and the branch
# of the project refused the commit — the branch asks for the checks of
# the project, and the checks of the commit that the program made had
# not run yet.
#
# Usage: bash scripts/bump-version.sh <version> [--commit]
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

VERSION="${1:-}"
COMMIT=false
shift || true
for arg in "$@"; do
  case "$arg" in
    --commit) COMMIT=true ;;
  esac
done

if [ -z "$VERSION" ]; then
  echo "bump-version: the version is missing." >&2
  echo "Usage: bash scripts/bump-version.sh <version> [--commit]" >&2
  exit 2
fi

VERSION="${VERSION#v}"

if ! printf '%s' "$VERSION" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$'; then
  echo "bump-version: '$VERSION' is not a version." >&2
  exit 2
fi

current="$(python3 scripts/version-tool.py show 2>/dev/null || echo '')"
if [ "$current" = "$VERSION" ]; then
  echo "bump-version: the tree already carries $VERSION."
  exit 0
fi

echo "=== The version of the project: ${current} -> ${VERSION} ==="

# The version is written in every place that carries it.
python3 scripts/version-tool.py write "$VERSION"

# The places must agree afterwards. A version that the gate refuses is
# not a version that can be released.
bash scripts/check-version-consistency.sh

# The SBOM of the release is built. The name of the file carries the
# version, and not the day: the day is the day the file was made, and
# two releases of the same day are two different files.
bash scripts/generate-sbom.sh "$VERSION" "sbom-${VERSION}.spdx.json"

# The tests of the core are run.
echo "Running the tests of the core..."
CORE_TEST=""
for candidate in tests/unit/test_core.sh tests/unit/test_00_core.sh \
                  tests/unit/test_version_consistency.sh; do
  if [ -f "$candidate" ]; then
    CORE_TEST="$candidate"
    break
  fi
done

if [ -n "$CORE_TEST" ]; then
  bash "$CORE_TEST"
else
  echo "The tests of the core are not there under a name that is known — skipped."
fi

if [ "$COMMIT" = "true" ]; then
  git add -A
  git commit -m "chore(release): ${VERSION}" -m "The version of the project is raised in every place that carries it."
  echo "The version is raised and committed. The release is made by the pipeline of the project."
else
  echo "The version is raised in the tree. Commit it, or run the command with --commit."
fi
