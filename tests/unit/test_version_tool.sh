#!/usr/bin/env bash
# test_version_tool.sh — the version of the project rises in every place.
#
# The list of the places that carry the version used to live twice: once
# in the gate that says that the places agree, and once in the script
# that raises the version. The script that raises the version changed
# two places out of thirteen, and the gate knew about ten — so a
# release left the project in a state that its own gate refused.
#
# The list is one file now, and the tests below read that file and the
# program that uses it.
set -uo pipefail

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
TOOL="$PROJECT_ROOT/scripts/version-tool.py"
REGISTRY="$PROJECT_ROOT/src/data/version-sources.json"

pass=0
fail=0
ok() { pass=$((pass + 1)); printf '  \033[32m✓\033[0m %s\n' "$1"; }
no() { fail=$((fail + 1)); printf '  \033[31m✗\033[0m %s\n' "$1"; }

[ -f "$TOOL" ] || { printf '  \033[31m✗\033[0m the program of the version is not there\n'; exit 1; }
[ -f "$REGISTRY" ] || { printf '  \033[31m✗\033[0m the registry of the places is not there\n'; exit 1; }

# ── The registry names every place that carries the version ───────────────
places="$(cd "$PROJECT_ROOT" && python3 scripts/version-tool.py places 2>/dev/null)"
for expected in .version package.json package-lock.json src/data/platform-manifest.json src/lib/00-core.sh pyproject.toml \
                apm.yml src/cli.sh setup.sh README.md README.ru.md \
                docs/index.en.md docs/index.ru.md CITATION.cff; do
  # The list is matched with a case and not with a pipeline: a pipeline
  # into "grep -q" ends the reader as soon as the reader has what it
  # wants, and the writer is killed by SIGPIPE for it — and with
  # "pipefail" that becomes the status of the whole command.
  case "
$places
" in
    *"
$expected
"*) : ;;
    *) no "the registry names $expected" ;;
  esac
done
if [ "$fail" -eq 0 ]; then
  ok "the registry names every place that carries the version"
fi

# ── The gate passes on the tree as it is ──────────────────────────────────
if (cd "$PROJECT_ROOT" && timeout 120 python3 scripts/version-tool.py check >/dev/null 2>&1); then
  ok "the places agree on the tree as it is"
else
  no "the places do not agree on the tree as it is"
fi

# ── The program raises the version in every place ─────────────────────────
#
# The check runs on a copy of the tree: the program writes files, and
# the tree of the project is not to be written by a test.
work="$(mktemp -d "${TMPDIR:-/tmp}/version-tool.XXXXXX")"
cleanup() { rm -rf "$work"; }
trap cleanup EXIT

mkdir -p "$work/project"
(
  cd "$PROJECT_ROOT" || exit 1
  tar -cf - --exclude='.git' --exclude='node_modules' --exclude='upstream' . 2>/dev/null
) | tar -xf - -C "$work/project" 2>/dev/null

if [ ! -f "$work/project/scripts/version-tool.py" ]; then
  no "the copy of the tree is not complete"
else
  out="$(cd "$work/project" && timeout 300 python3 scripts/version-tool.py write v99.99.99 2>&1)"
  if [ $? -eq 0 ]; then
    ok "the program raises the version"
  else
    no "the program does not raise the version"
    printf '%s\n' "$out" | head -5
  fi

  # Every place carries the new version.
  drift=0
  while IFS= read -r place; do
    [ -n "$place" ] || continue
    if [ -f "$work/project/$place" ]; then
      if ! grep -q '99\.99\.99' "$work/project/$place"; then
        drift=$((drift + 1))
      fi
    fi
  done <<< "$(cd "$work/project" && python3 scripts/version-tool.py places 2>/dev/null)"

  if [ "$drift" -eq 0 ]; then
    ok "every place carries the new version"
  else
    no "$drift place(s) do not carry the new version"
  fi

  # The gate agrees with the program afterwards.
  if (cd "$work/project" && timeout 120 python3 scripts/version-tool.py check >/dev/null 2>&1); then
    ok "the gate agrees with the program after the raise"
  else
    no "the gate refuses the version that the program wrote"
  fi

  # The version of the package is the one that the program wrote.
  shown="$(cd "$work/project" && python3 scripts/version-tool.py show 2>/dev/null)"
  if [ "$shown" = "99.99.99" ]; then
    ok "the program reports the version it wrote"
  else
    no "the program reports '$shown' instead of the version it wrote"
  fi
fi

# ── The raise of the version asks for a file of tests that is there ───────
#
# The hook asked for tests/unit/test_core.sh, and the file was renamed
# a while ago — so the hook of the release always ended with "No such
# file or directory", and the release was never made.
bump_source="$(cat "$PROJECT_ROOT/scripts/bump-version.sh" 2>/dev/null || true)"
case "$bump_source" in
  *"for candidate in"*) : ;;
  *) no "the raise of the version does not look for the file of tests" ;;
esac
if [ "$fail" -eq 0 ]; then
  ok "the raise of the version asks for a file of tests that is there"
fi

# ── The raise of the version writes the version in every place ────────────
#
# The raise is a commit like any other: it goes through the checks of
# the project. The program of the release used to make the commit of
# the version itself, and the branch of the project refused that commit
# — the branch asks for the checks of the project, and the checks of
# the commit that the program made had not run yet.
if grep -q 'version-tool.py write' "$PROJECT_ROOT/scripts/bump-version.sh" 2>/dev/null; then
  ok "the raise of the version writes the version in every place"
else
  no "the raise of the version does not write the version in every place"
fi

# ── The program of the release is not in the pipeline anymore ─────────────
#
# The program of the release made the commit of the version, and the
# branch of the project refused that commit. The release is made from
# the tag of the version now, and the tag is not a commit that the
# branch has to accept.
if [ -f "$PROJECT_ROOT/.releaserc.json" ]; then
  no "the program of the release is still in the tree"
else
  ok "the program of the release is not in the tree"
fi

printf '\n  Results: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
