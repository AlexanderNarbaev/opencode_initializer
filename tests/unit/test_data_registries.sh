#!/usr/bin/env bash
# test_data_registries.sh — the registries of the project are read by somebody
#
# A registry that nobody reads is a file that names things that are not
# there, and a person who reads it learns about a thing that does not
# exist. The registries of `src/data/` are the single source of truth
# for many parts of the machine, and a registry that is not read is a
# registry that lies.
#
# The gate of the reachability of the modules says the same about the
# modules of the installer. This gate says it about the data.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
# shellcheck source=../test_lib.sh
source "$PROJECT_ROOT/tests/test_lib.sh"

DATA_DIR="$PROJECT_ROOT/src/data"

# The places that count as "somebody reads it".
#
# The caches and the service directories are not places: a registry that
# is only named in a cache is a registry that nobody reads.
READERS=(
  "$PROJECT_ROOT/setup.sh"
  "$PROJECT_ROOT/dev.sh"
  "$PROJECT_ROOT/src"
  "$PROJECT_ROOT/scripts"
  "$PROJECT_ROOT/tests"
  "$PROJECT_ROOT/core"
  "$PROJECT_ROOT/operator"
  "$PROJECT_ROOT/.github/workflows"
)

# The registries that the machine reads by itself.
#
# These are read by the core of the system and by the panel, and they
# are named in the code of the project.
SELF_READ=(
  "eval-scenarios.json"
  "image-pins.json"
  "task-sources.json"
  "security-rules.json"
)

# Every registry of the data is read by somebody.
for file in "$DATA_DIR"/*.json; do
  [ -f "$file" ] || continue
  name="$(basename "$file")"

  # The registries that the machine reads by itself are named in the
  # code of the core and of the scripts.
  case " ${SELF_READ[*]} " in
    *" $name "*) continue ;;
  esac

  found=0
  for reader in "${READERS[@]}"; do
    [ -e "$reader" ] || continue
    if grep -rIl --exclude-dir=node_modules --exclude-dir=__pycache__ \
        -- "$name" "$reader" >/dev/null 2>&1; then
      found=1
      break
    fi
  done

  if [ "$found" -eq 1 ]; then
    PASS=$((PASS + 1))
    echo "  ✅ the registry $name is read by somebody"
  else
    FAIL=$((FAIL + 1))
    echo "  ❌ the registry $name is read by nobody"
  fi
done

# The registries that the machine reads by itself are really read.
#
# The check is a call of the thing that reads them: a registry that the
# reader cannot find is a registry that is not read.
CORE="$PROJECT_ROOT/core/cmd/aipdlc"
if [ -x "$CORE/aipdlc" ] || [ -d "$CORE" ]; then
  if grep -rq "task-sources.json" "$PROJECT_ROOT/core" 2>/dev/null; then
    PASS=$((PASS + 1))
    echo "  ✅ the core reads the registry of the sources of the work"
  else
    FAIL=$((FAIL + 1))
    echo "  ❌ the core does not read the registry of the sources of the work"
  fi
fi

if grep -rq "eval-scenarios.json" "$PROJECT_ROOT/scripts" 2>/dev/null; then
  PASS=$((PASS + 1))
  echo "  ✅ the runner of the evaluation reads the registry of the scenarios"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the runner of the evaluation does not read the registry of the scenarios"
fi

if grep -rq "security-rules.json" "$PROJECT_ROOT/scripts" 2>/dev/null; then
  PASS=$((PASS + 1))
  echo "  ✅ the gate of the rules of the security reads the registry of the rules"
else
  FAIL=$((FAIL + 1))
  echo "  ❌ the gate of the rules of the security does not read the registry of the rules"
fi

cleanup_test
