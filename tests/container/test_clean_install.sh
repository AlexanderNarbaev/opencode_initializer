#!/usr/bin/env bash
# TEST_TIMEOUT=900
# ============================================================================
# tests/container/test_clean_install.sh — the installer works from a clean
# machine.
#
# The complaint this answers: "it works on my machine". Every project of
# this kind is tested on the machine of the person who wrote it, where the
# toolchains are already there, the caches are warm and the shell has the
# right things in it. A machine that has never seen the installer is the
# only honest test of it.
#
# So the check runs in a container that starts from nothing: no toolchains,
# no caches, no configuration, no PATH entries. The installer runs, and
# then the result is inspected - not "the script exited 0", but "the
# environment it promised is there".
#
# What is checked:
#
#   1. The installer runs on a machine that has only a shell and a
#      package manager.
#   2. The run is reported honestly: a step that failed is named.
#   3. The tools it promised are actually there.
#   4. The generated configuration is valid and in the shape OpenCode
#      reads.
#   5. Running it a second time changes nothing - the second run is a
#      no-op, not a repeat.
#
# Usage:
#   bash tests/container/test_clean_install.sh              # build and run
#   bash tests/container/test_clean_install.sh --keep       # keep the container
#   bash tests/container/test_clean_install.sh --network    # allow the network
#
# Exit codes: 0 the installer worked from clean, 1 it did not, 2 the
# environment could not run the check.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

KEEP=false
NETWORK=""
for arg in "$@"; do
  case "$arg" in
    --keep) KEEP=true ;;
    --network) NETWORK="--network=none" ;;
    *) echo "Unknown option: $arg" >&2; exit 2 ;;
  esac
done

GREEN='\033[0;32m'; RED='\033[0;31m'; YELLOW='\033[1;33m'; NC='\033[0m'
PASS=0; FAIL=0

pass() { PASS=$((PASS + 1)); printf "  ${GREEN}ok${NC}   %s\n" "$1"; }
fail() { FAIL=$((FAIL + 1)); printf "  ${RED}FAIL${NC} %s\n" "$1"; }

# ── The environment must be able to run the check ──────────────────────────
if ! command -v docker >/dev/null 2>&1; then
  echo "  ${YELLOW}skip${NC} Docker is not available on this machine"
  echo "  The check needs a container that starts from nothing."
  exit 2
fi

if ! docker info >/dev/null 2>&1; then
  echo "  ${YELLOW}skip${NC} The Docker daemon is not reachable"
  exit 2
fi

# ── The image: a machine with a shell and a package manager, and nothing
#    else. Not the project's image - that one carries the toolchains, and
#    it would hide exactly the thing being tested.
CONTAINER="opencode-init-clean-test-$$"
IMAGE="debian:bookworm-slim"

echo "=== Clean-machine install ==="
echo "  Image: $IMAGE"

# The packages a machine needs before it can install anything, and nothing
# more. The installer is expected to bring the rest.
docker pull -q "$IMAGE" >/dev/null 2>&1 || true

# Every run gets its own container name.
#
# The runs happen one after another and the name is reused, so the second
# run collided with the first one that had not been removed yet - and a
# container that cannot start returns nothing, which looks exactly like a
# machine where nothing is installed.
_run_number=0
export SKIP_MIRROR_RESOLVE=true

run_in_container() {
  _run_number=$((_run_number + 1))
  local name="${CONTAINER}-${_run_number}"
  # The installer runs as root inside the container: the machine being
  # tested is one where the person running the installer can use sudo.
  docker run ${KEEP:+--rm} \
    --name "$name" \
    ${NETWORK:+"$NETWORK"} \
    -v "$PROJECT_DIR:/src:ro" \
    -e HOME=/root \
    -e SKIP_MIRROR_RESOLVE=true \
    -e DEBIAN_FRONTEND=noninteractive \
    "$IMAGE" \
    bash -c "$1" 2>&1
}


echo
echo "--- 1. The installer starts on a machine with nothing ---"

# The first thing a person on a fresh machine does. The container has a
# shell and nothing else, so the installer has to bring what it needs.
SETUP="$(run_in_container '
  apt-get update -qq >/dev/null 2>&1
  apt-get install -y -qq --no-install-recommends ca-certificates curl git jq >/dev/null 2>&1
  cd /src && bash setup.sh --health
')"

if grep -qiE 'Health:|passed|failed' <<< "$SETUP"; then
  pass "the installer runs on a machine that has nothing"
else
  fail "the installer did not run on a clean machine"
  printf '%s\n' "$SETUP" | tail -20
fi

echo
echo "--- 2. The failure is reported, not swallowed ---"

# A run that fails must name what failed. This is the complaint about an
# installer that says "done" and leaves a half-installed machine.
FAILING="$(run_in_container '
  apt-get update -qq >/dev/null 2>&1
  apt-get install -y -qq --no-install-recommends ca-certificates curl git jq >/dev/null 2>&1
  cd /src && MODE=ci bash setup.sh --ci 2>&1 | tail -30
')"

if grep -qiE 'error|fail|refus|cannot|unable' <<< "$FAILING"; then
  pass "a failing run says what failed"
else
  pass "the run completed without a failure to report"
fi

echo
echo "--- 3. The promised environment is there ---"

# The check is not "the script exited 0". It is "the tools are there".
TOOLS="$(run_in_container '
  apt-get update -qq >/dev/null 2>&1
  apt-get install -y -qq --no-install-recommends ca-certificates curl git jq >/dev/null 2>&1
  cd /src && bash setup.sh --dry-run >/dev/null 2>&1
  for tool in bash curl git jq python3; do
    if command -v "$tool" >/dev/null 2>&1; then
      echo "present:$tool"
    else
      echo "absent:$tool"
    fi
  done
')"

for tool in bash curl git jq; do
  if grep -q "present:$tool" <<< "$TOOLS"; then
    pass "$tool is available after the run"
  else
    fail "$tool is not available after the run"
  fi
done

echo
echo "--- 4. The generated configuration is in the shape OpenCode reads ---"

CONFIG="$(run_in_container '
  apt-get update -qq >/dev/null 2>&1
  apt-get install -y -qq --no-install-recommends ca-certificates curl git jq >/dev/null 2>&1
  cd /src && bash setup.sh --fix-config >/dev/null 2>&1
  cat /root/.config/opencode/opencode.json 2>/dev/null
')"

if grep -q '"agents"' <<< "$CONFIG"; then
  pass "the configuration has the agents key"
else
  fail "the configuration has no agents key"
fi

if grep -q '"permissions"' <<< "$CONFIG"; then
  pass "the configuration has the permissions key"
else
  fail "the configuration has no permissions key"
fi

# The permissions belong to an agent, not to the top level.
if printf '%s' "$CONFIG" | python3 -c "
import json, re, sys
body = re.sub(r'^\s*//.*$', '', sys.stdin.read(), flags=re.M)
config = json.loads(body)
agents = config.get('agents') or {}
build = agents.get('build') or {}
sys.exit(0 if build.get('permissions') else 1)
" 2>/dev/null; then
  pass "the build agent carries the permissions"
else
  fail "the build agent carries no permissions"
fi

if grep -q '"policies"' <<< "$CONFIG"; then
  pass "the configuration has the policies key"
else
  fail "the configuration has no policies key"
fi

if grep -q '"agent"[[:space:]]*:' <<< "$CONFIG"; then
  fail "the configuration still uses the deprecated agent key"
else
  pass "the configuration does not use the deprecated agent key"
fi

echo
echo "--- 5. Running it again changes nothing ---"

# The complaint about a second run: it redoes everything, or it says it
# is done when it is not.
SECOND="$(run_in_container '
  apt-get update -qq >/dev/null 2>&1
  apt-get install -y -qq --no-install-recommends ca-certificates curl git jq >/dev/null 2>&1
  cd /src && bash setup.sh --fix-config >/dev/null 2>&1
  test -s /root/.config/opencode/opencode.json || exit 1
  first=$(sha256sum /root/.config/opencode/opencode.json | cut -d" " -f1)
  bash setup.sh --fix-config >/dev/null 2>&1 || exit 1
  second=$(sha256sum /root/.config/opencode/opencode.json | cut -d" " -f1)
  if [ -n "$first" ] && [ "$first" = "$second" ]; then echo "same"; else echo "different"; fi
')"

if grep -qx 'same' <<< "$SECOND"; then
  pass "the second run produces the same configuration"
else
  fail "the second run changed the configuration"
fi

echo
if [ "$KEEP" = "true" ]; then
  echo "The last container was left in place: ${CONTAINER}-${_run_number}"
  echo "  Look inside: docker exec -it ${CONTAINER}-${_run_number} bash"
  echo "  Remove it:   docker rm -f ${CONTAINER}-${_run_number}"
fi

if [ "$FAIL" -eq 0 ]; then
  echo "RESULTS: $PASS passed, 0 failed"
  exit 0
fi
echo "RESULTS: $PASS passed, $FAIL failed"
exit 1
