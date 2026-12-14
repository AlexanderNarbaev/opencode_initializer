#!/usr/bin/env bash
# build-release-archive.sh — the archive that a person installs.
#
# The release of the project was made of the notes of the commits, and
# the archive — the thing a person actually installs on a machine — was
# never in the release. The archive is built here.
#
# The archive carries the installer, the modules, the registries of the
# tools and the agents, and the documentation. It does not carry the
# history of the project, the caches, or the vendored copies of other
# projects.
#
# The list of the files of the archive is written next to it: a person
# can check what is inside before they run it.
#
# Usage: bash scripts/build-release-archive.sh [version]
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

VERSION="${1:-$(python3 scripts/version-tool.py show)}"
VERSION="${VERSION#v}"
ARCHIVE="opencode_initializer-${VERSION}.tar.gz"

echo "Building the archive of the release: ${ARCHIVE}"

# The archive is built from a list of paths, and not from the whole
# tree: the tree holds the history, the caches, the vendored copies of
# other projects and the secrets of the machine that built it.
#
# The list is here and not in the file of the ignore, because the file
# of the ignore says what is not in the repository, and this list says
# what is in the release.
STAGE="$(mktemp -d "${TMPDIR:-/tmp}/release-archive.XXXXXX")"
cleanup() { rm -rf "$STAGE"; }
trap cleanup EXIT

# The directory of the archive carries the version.
#
# The person who unpacks the archive sees a directory, and the name of
# it says what is inside: "opencode_initializer-16.2.0" says the
# version of the project and "opencode_initializer" does not.
ARCHIVE_DIR="opencode_initializer-${VERSION}"
mkdir -p "$STAGE/${ARCHIVE_DIR}"

# The paths of the release.
#
# The installer and the modules are the program. The registries of the
# tools and of the plugins are the data that the program reads. The
# documentation is what a person reads before they run it.
RELEASE_PATHS=(
  setup.sh
  dev.sh
  src/
  scripts/
  migrations/
  docs/
  tests/
  deploy/
  opencode.json
  package.json
  package-lock.json
  pyproject.toml
  apm.yml
  requirements.txt
  mkdocs.yml
  README.md
  README.ru.md
  CHANGELOG.md
  LICENSE
  CITATION.cff
  .version
  .editorconfig
  .gitattributes
  .gitignore
  AGENTS.md
)

missing=0
for path in "${RELEASE_PATHS[@]}"; do
  if [ ! -e "$path" ]; then
    continue
  fi
  # The caches and the secrets never go into a release.
  case "$path" in
    src/*|scripts/*|tests/*|docs/*|migrations/*|deploy/*)
      # The files of the program are copied, and the files that are
      # private are not.
      if [ -d "$path" ]; then
        (cd "$SCRIPT_DIR" && tar \
          --exclude='__pycache__' \
          --exclude='*.pyc' \
          --exclude='node_modules' \
          --exclude='.venv' \
          --exclude='.env' \
          --exclude='*.key' \
          --exclude='*.pem' \
          --exclude='secrets.env' \
          --exclude='.git' \
          --exclude='dist' \
          --exclude='opencode-cockpit' \
          -cf - "$path" \
        ) | tar -xf - -C "$STAGE/${ARCHIVE_DIR}"
      else
        cp "$path" "$STAGE/${ARCHIVE_DIR}/$path"
      fi
      ;;
    *)
      cp "$path" "$STAGE/${ARCHIVE_DIR}/$path"
      ;;
  esac
done

# The archive is worthless without the installer.
if [ ! -f "$STAGE/${ARCHIVE_DIR}/setup.sh" ]; then
  echo "build-release-archive: the archive does not carry the installer." >&2
  exit 1
fi

# The list of the files of the archive, and the sum of them.
(
  cd "$STAGE/${ARCHIVE_DIR}"
  find . -type f | LC_ALL=C sort > "$STAGE/manifest.txt"
)

rm -f "$ARCHIVE"
tar -czf "$ARCHIVE" \
  --owner=0 --group=0 --numeric-owner \
  -C "$STAGE" "${ARCHIVE_DIR}"

# The sum of the archive, next to the archive.
sha256sum "$ARCHIVE" > "${ARCHIVE}.sha256"

files="$(wc -l < "$STAGE/manifest.txt" | tr -d ' ')"
size="$(wc -c < "$ARCHIVE" | tr -d ' ')"
echo "The archive is built: ${ARCHIVE} (${files} files, ${size} bytes)"
echo "The sum of the archive: $(cut -d' ' -f1 "${ARCHIVE}.sha256")"
