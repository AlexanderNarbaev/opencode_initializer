#!/usr/bin/env bash
# The shell of a machine of Apple is the shell of the third version.
#
# The project is written for the shell of the fourth and later, and a
# machine of Apple runs the shell of the third: the constructs of the
# fourth are not read there, and the install fails in the middle of the
# run with a message about a bad substitution.
#
# The constructs of the fourth that the third does not know are few,
# and they are named here.
set -uo pipefail

# The directory that is checked is the directory of the project, and it
# may be another one: a gate that is checked is broken on purpose, and
# the broken file is not in the project.
ROOT="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
cd "$ROOT" || exit 1

FAIL=0

# ── The patterns that the third version of the shell does not know ─────────
#
# A file is excluded when the pattern is in a comment: the comment
# speaks about the construct, it does not use it.
check() {
  local name="$1" pattern="$2" why="$3"
  local hits
  # The tests of the gates look for the constructs themselves, and a
  # gate that finds its own pattern is a gate that finds nothing.
  hits="$(grep -rnE "$pattern" \
    --include='*.sh' \
    src/ scripts/ migrations/ \
    setup.sh dev.sh 2>/dev/null \
    | grep -v ':[[:space:]]*#' \
    | grep -vE ':[[:space:]]*(#|//)' \
    | head -5)"

  if [ -n "$hits" ]; then
    echo "FAIL  $name — $why"
    printf '%s\n' "$hits" | sed 's/^/        /'
    FAIL=$((FAIL + 1))
  else
    echo "ok    $name"
  fi
}

# An associative array: the third version of the shell has no such thing,
# and the code that uses it stops at the line that declares it.
check "no associative array" \
  '(^|[^_[:alnum:]])declare[[:space:]]+-A' \
  'the third version of the shell has no associative array'

# A case conversion in the shell: "${var^^}" and "${var,,}" are of the
# fourth version.
check "no case conversion in the shell" \
  '\$\{[A-Za-z_][A-Za-z0-9_]*(\^\^|,,)' \
  'the third version of the shell does not convert the case of a name'

# A negative index of an array: "${arr[-1]}" is of the fourth version.
check "no negative index of an array" \
  '\$\{[A-Za-z_][A-Za-z0-9_]*\[[^]]*-[0-9]' \
  'the third version of the shell does not count an array backwards'

# The reading of an array into a variable: "mapfile" and "readarray" are
# of the fourth version.
check "no reading of an array into a variable" \
  '(^|[^_[:alnum:]])(mapfile|readarray)[[:space:]]' \
  'the third version of the shell does not read an array into a variable'

# The extension of a string: the third version of the shell takes a
# part of a string with "${var:offset:length}", and the fourth version
# extends a string with "${var:offset:length:what}" - a third field
# that the third version does not read.
check "no extension of a string" \
  '\$\{[A-Za-z_][A-Za-z0-9_]*:[0-9]+:[0-9]+:[^}]*\}' \
  'the third version of the shell does not extend a string'

# The coprocess: "coproc" is of the fourth version.
check "no coprocess" \
  '(^|[^_[:alnum:]])coproc[[:space:]]' \
  'the third version of the shell has no coprocess'

# ── The files are read by the shell of the third version ───────────────────
#
# The patterns above name the constructs that the shell of the third
# version does not know, and there are constructs that no pattern
# names: the shell of a machine of Apple stops at them, and the file
# that holds them is a file that does not run there.
#
# The shell of the third version is checked when it is there. A file
# that holds a construct that the shell does not read is a file that
# does not run on a machine of Apple.
BASH32="${BASH32:-/opt/bash32/bin/bash}"
if [ -x "$BASH32" ]; then
  syntax_bad=0
  while IFS= read -r file; do
    [ -n "$file" ] || continue
    if ! out="$("$BASH32" -n "$file" 2>&1)"; then
      echo "FAIL  $file — the shell of the third version does not read it"
      printf '%s\n' "$out" | head -2 | sed 's/^/        /'
      syntax_bad=$((syntax_bad + 1))
    fi
  done < <(find src scripts migrations -name '*.sh' 2>/dev/null; echo setup.sh; echo dev.sh; echo scripts/har)
  if [ "$syntax_bad" -gt 0 ]; then
    FAIL=$((FAIL + syntax_bad))
  else
    echo "ok    the shell of the third version reads every file"
  fi
fi

if [ "$FAIL" -gt 0 ]; then
  echo ""
  echo "bash-compat: $FAIL construct(s) that the shell of a machine of Apple does not know"
  exit 1
fi

echo "bash-compat: OK (the shell of a machine of Apple reads every file)"
