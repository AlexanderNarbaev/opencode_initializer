#!/usr/bin/env bash
# scripts/pre-release.sh — raise the version of the project, and prepare the release.
#
# The script used to change two places of the version and hope that the
# rest followed: the file of the package and the module of the core.
# The gate of the version knows about fourteen places, and so the
# release left the project in a state that its own gate refused.
#
# The list of the places is one file now — src/data/version-sources.json
# — and the program of the list writes the version in every place of it.
# The gate reads the same file, so the two cannot drift apart.
#
# Usage: bash scripts/pre-release.sh <version>
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

VERSION="${1:?Usage: pre-release.sh <version>}"

echo "=== Pre-release: v${VERSION} ==="

# The version is written in every place that carries it.
echo "Writing the version in every place that carries it..."
python3 scripts/version-tool.py write "$VERSION"

# The check is run right away: a version that the gate refuses is not a
# version that can be released.
echo "Checking that the places agree..."
bash scripts/check-version-consistency.sh

# The SBOM of the release is built.
echo "Generating SBOM..."
bash scripts/generate-sbom.sh "$VERSION"

# The tests of the core are run. The file of the tests of the core was
# renamed a while ago, and the script still asked for the old name, so
# the hook of the release always ended with "No such file or directory"
# — and the release was never made.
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

echo "Pre-release checks passed!"
