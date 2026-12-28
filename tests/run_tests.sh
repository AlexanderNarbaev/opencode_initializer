#!/usr/bin/env bash
# ============================================================================
# Master Test Runner — runs all test suites for opencode_initializer
#
# Safety model (see tests/test_sandbox.sh for the rationale):
#   * By default the runner prepends shims for privilege-escalating binaries
#     to PATH, so a test that sources a real module cannot install anything,
#     prompt for a password, or hang the terminal on an interactive box.
#   * RUN_PRIVILEGED=1 (or --privileged) turns the sandbox OFF.
#   * RUN_E2E=1 (or --e2e) additionally runs the heavy end-to-end suite.
#   * RUN_CONTAINER=1 (or --container) additionally runs the clean-machine check.
#   * Every test is wrapped in a timeout so a TTY-owning child cannot wedge
#     the run again.
#
# Usage: bash tests/run_tests.sh [--e2e] [--container] [--privileged] [--timeout N] [-h]
# ============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
# The mirrors are not resolved in a test.
#
# The resolution asks the network eight times, and a machine whose
# network answers slowly makes every test that loads the installer wait
# for it. A test that waits for the network is a test that fails for a
# reason that has nothing to do with the code.
export SKIP_MIRROR_RESOLVE=true

RUN_E2E="${RUN_E2E:-0}"
RUN_CONTAINER="${RUN_CONTAINER:-0}"
RUN_PRIVILEGED="${RUN_PRIVILEGED:-0}"
TEST_TIMEOUT="${TEST_TIMEOUT:-300}"
ONLY_SECTION=""
REQUIRE_ALL=0

usage() {
  cat <<'USAGE'
Master test runner for opencode_initializer.

Usage: bash tests/run_tests.sh [options]

Options:
  --e2e               also run tests/e2e/ (heavy; same as RUN_E2E=1)
  --container         also run tests/container/ (needs Docker; same as RUN_CONTAINER=1)
  --privileged        disable the privilege sandbox (same as RUN_PRIVILEGED=1)
                      WARNING: tests may install packages and change the host
  --timeout N         per-test timeout in seconds (default: 300)
  --section NAME      run only one section: syntax|unit|integration|e2e|container
  --require-all       fail on skipped cases, missing required files or an empty run
  -h, --help          show this help

Environment: RUN_E2E, RUN_CONTAINER, RUN_PRIVILEGED, TEST_TIMEOUT are honoured as defaults.

Exit code: 0 when every executed test passed, 1 otherwise.
USAGE
}

while [ $# -gt 0 ]; do
  case "$1" in
    --e2e)          RUN_E2E=1 ;;
    --container)    RUN_CONTAINER=1 ;;
    --privileged)   RUN_PRIVILEGED=1 ;;
    --require-all)  REQUIRE_ALL=1 ;;
    --timeout)      shift; TEST_TIMEOUT="${1:?--timeout needs a value}" ;;
    --timeout=*)    TEST_TIMEOUT="${1#*=}" ;;
    --section)      shift; ONLY_SECTION="${1:?--section needs a value}" ;;
    --section=*)    ONLY_SECTION="${1#*=}" ;;
    -h|--help)      usage; exit 0 ;;
    *)              echo "Unknown option: $1 (try --help)" >&2; exit 2 ;;
  esac
  shift
done

case "$ONLY_SECTION" in
  ''|syntax|unit|integration|e2e|container) ;;
  *) echo "Unknown section: $ONLY_SECTION" >&2; exit 2 ;;
esac

export RUN_E2E RUN_PRIVILEGED TEST_TIMEOUT

# shellcheck source=tests/test_sandbox.sh
. "$SCRIPT_DIR/test_sandbox.sh"
sandbox_init
sandbox_activate
trap sandbox_cleanup EXIT

# A shim prevents elevation, but user-level installers also write to HOME.
if [ "$RUN_PRIVILEGED" != 1 ]; then
  if command -v go >/dev/null 2>&1; then
    GOMODCACHE="$(go env GOMODCACHE)"
    GOCACHE="$(go env GOCACHE)"
    export GOMODCACHE GOCACHE
  fi
  test_home="$(mktemp -d "${TMPDIR:-/tmp}/oc-tests-home.XXXXXXXX")"
  trap 'sandbox_cleanup; rm -rf "$test_home"' EXIT
  export HOME="$test_home"
  # npm 9 may default to project-level writes even with a temporary HOME.
  unset npm_config_location npm_config_userconfig NPM_CONFIG_USERCONFIG
  export NPM_CONFIG_LOCATION=user
  unset XDG_CONFIG_HOME XDG_DATA_HOME XDG_CACHE_HOME XDG_STATE_HOME
  unset SECRETS_FILE SETUP_CONF AIPDLC_ROOT AIPDLC_HARNESS AIPDLC_EXECUTION_POLICY
fi

# timeout(1) is coreutils; macOS ships gtimeout. Fall back to no timeout.
TIMEOUT_BIN=""
for _candidate in timeout gtimeout; do
  if command -v "$_candidate" >/dev/null 2>&1; then TIMEOUT_BIN="$_candidate"; break; fi
done
if [ -z "$TIMEOUT_BIN" ]; then
  echo "  ⚠ no timeout(1) found — a hanging test will hang the suite" >&2
fi

run_with_timeout() {
  local timeout="${1:-$TEST_TIMEOUT}"
  shift
  if [ -n "$TIMEOUT_BIN" ]; then
    "$TIMEOUT_BIN" "$timeout" "$@"
  else
    "$@"
  fi
}

PASS=0; FAIL=0; SKIP=0; TOTAL=0

# Print whatever the sandbox intercepted while a test was running.
report_intercepts() {
  local since="$1"
  local new
  new="$(sandbox_log_since "$since")"
  [ -n "$new" ] || return 0
  echo "$new" | sed 's/^/    ⚠ intercepted: /' >&2
}

run_test() {
  local name="$1" cmd="$2"
  TOTAL=$((TOTAL + 1))
  printf "  %-55s " "$name"
  local before output rc
  before="$(sandbox_log_lines)"
  output=$(run_with_timeout "$TEST_TIMEOUT" bash -c "$cmd" 2>&1) && rc=0 || rc=$?
  if [ "$rc" -eq 0 ]; then
    echo "PASS"
    PASS=$((PASS + 1))
  elif [ "$rc" -eq 124 ] || [ "$rc" -eq 137 ]; then
    echo "TIMEOUT (${TEST_TIMEOUT}s)"
    FAIL=$((FAIL + 1))
    echo "$output" | tail -20 | sed 's/^/    /' >&2
  else
    echo "FAIL"
    FAIL=$((FAIL + 1))
    echo "$output" | tail -40 | sed 's/^/    /' >&2
  fi
  report_intercepts "$before"
}

# The time a single file of tests is given.
#
# The bound is one for every file, and the files that look at the
# machine - the health of it, the plan of the run - take minutes. The
# bound was raised for the whole run, and every file of the suite then
# had the minutes of the slowest one.
#
# The bound of a file is the bound of the run, and the files that need
# more say so by themselves.
_test_file_timeout() {
  local file="$1"
  local declared=""
  if [ -f "$file" ]; then
    declared="$(grep -m 1 -oE '^#[[:space:]]*TEST_TIMEOUT=[0-9]+' "$file" 2>/dev/null | grep -oE '[0-9]+' || true)"
  fi
  if [ -n "$declared" ] && [ "$declared" -gt "$TEST_TIMEOUT" ]; then
    printf '%s' "$declared"
  else
    printf '%s' "$TEST_TIMEOUT"
  fi
}

check_case_report() {
  local name="$1" report="$2" marker scope="local/corporate/cloud"
  local markers=()
  case "$name" in
    test_aipdlc_parity.sh)
      if [ "${AIPDLC_PARITY_LOCAL_ONLY:-0}" != 1 ]; then scope="$scope/kind"; fi
      markers=("$scope pass awaiting_approval$" "$scope fail failed$")
      ;;
    test_clean_install.sh)
      markers=('health ' '--ci ' 'preview ' '--fix-config ')
      ;;
    test_containers.sh)
      markers=('PostgreSQL ' 'Redis ' 'Qdrant ' 'Compose ')
      ;;
    test_infra_services.sh)
      markers=('postgres port ' 'redis port ' 'qdrant port ' 'prometheus port ' 'grafana port '
        'service configuration persisted POSTGRES_PORT=' 'service configuration persisted REDIS_PORT=')
      ;;
    *) return 0 ;;
  esac
  for marker in "${markers[@]}"; do
    if ! grep -Eq "^PASS: $marker" <<< "$report"; then
      echo "Missing required case: $marker" >&2
      return 1
    fi
  done
}

run_test_file() {
  local name="$1" file="$2"
  TOTAL=$((TOTAL + 1))
  printf "  %-55s " "$name"
  local before output rc file_timeout
  file_timeout="$(_test_file_timeout "$file")"
  before="$(sandbox_log_lines)"
  output=$(run_with_timeout "$file_timeout" bash "$file" 2>&1) && rc=0 || rc=$?
  # Some scripts used to return zero even when an entire group was skipped.
  if [ "$REQUIRE_ALL" = 1 ] && [ "$rc" -eq 0 ]; then
    if [ -z "$output" ]; then
      echo "FAIL (empty report)"
      FAIL=$((FAIL + 1))
      return
    fi
    if grep -Eq -e '^[[:space:]]*\(?SKIP:|(^|[^0-9])[1-9][0-9]* skipped|\(skipped\)| skipped \(' \
        -e 'skipping (container tests|checks)|(^|[^0-9])0 passed, 0 failed' <<< "$output"; then
      echo "FAIL (skipped cases)"
      FAIL=$((FAIL + 1))
      grep -Ei 'skip|0 passed' <<< "$output" | tail -10 | sed 's/^/    /' >&2
      return
    fi
    check_case_report "$name" "$output" || rc=1
    case "$file" in
      */integration/*|*/container/*|*/e2e/*)
        grep -Eiq 'passed|[1-9][0-9]* pass,|^PASS:' <<< "$output" || rc=1
        ;;
    esac
  fi
  if [ "$rc" -eq 77 ] && [[ "${output##*$'\n'}" == 'SKIP: '* ]]; then
    # A test may explicitly report an unavailable optional environment.
    echo "SKIP"
    SKIP=$((SKIP + 1))
    printf '    %s\n' "${output##*$'\n'}"
  elif [ "$rc" -eq 0 ]; then
    echo "PASS"
    if [ "$REQUIRE_ALL" = 1 ]; then
      case "$file" in
        */integration/*|*/container/*|*/e2e/*)
          grep -Ei '^(PASS:|RESULTS:)|[0-9] passed, [0-9] failed' <<< "$output" | sed 's/^/    /' || true
          ;;
      esac
    fi
    PASS=$((PASS + 1))
  elif [ "$rc" -eq 124 ] || [ "$rc" -eq 137 ]; then
    echo "TIMEOUT (${TEST_TIMEOUT}s)"
    FAIL=$((FAIL + 1))
    echo "$output" | tail -20 | sed 's/^/    /' >&2
  else
    echo "FAIL"
    FAIL=$((FAIL + 1))
    echo "$output" | tail -40 | sed 's/^/    /' >&2
  fi
  report_intercepts "$before"
}

want_section() {
  [ -z "$ONLY_SECTION" ] && return 0
  [ "$ONLY_SECTION" = "$1" ]
}

# Discovery alone cannot detect deletion of a required scenario.
require_files() {
  [ "$REQUIRE_ALL" = 1 ] || return 0
  local directory=$1 name
  shift
  for name in "$@"; do
    if [ ! -s "$SCRIPT_DIR/$directory/test_$name.sh" ]; then
      echo "Missing required test: $directory/test_$name.sh" >&2
      exit 1
    fi
  done
}

echo "============================================================"
echo "  OpenCode Initializer Test Suite"
echo "  Project: $PROJECT_DIR"
echo "  Sandbox: $([ "$TEST_SANDBOX_ACTIVE" = "1" ] && echo ON || echo OFF)"
echo "  Per-test timeout: ${TEST_TIMEOUT}s"
echo "============================================================"

# ── Syntax Checks ─────────────────────────────────────────────────────────
if want_section syntax; then
echo
echo "=== Syntax Tests (bash -n) ==="

for f in "$PROJECT_DIR/setup.sh" "$PROJECT_DIR/dev.sh" "$PROJECT_DIR/src/lib/"*.sh "$PROJECT_DIR/src/lib/experimental/"*.sh "$PROJECT_DIR/src/modes/"*.sh; do
  [ -f "$f" ] || continue
  run_test "Syntax: $(basename "$f")" "bash -n '$f'"
done

for f in "$SCRIPT_DIR"/unit/*.sh "$SCRIPT_DIR"/integration/*.sh "$SCRIPT_DIR"/e2e/*.sh; do
  [ -f "$f" ] || continue
  run_test "Syntax: tests/$(echo "$f" | sed "s|$SCRIPT_DIR/||")" "bash -n '$f'"
done

# Python syntax checks
for f in "$PROJECT_DIR/scripts/"*.py; do
  [ -f "$f" ] || continue
  run_test "Syntax: $(basename "$f")" "python3 -m py_compile '$f'"
done

# Go syntax checks
if command -v gofmt &>/dev/null; then
  for f in "$PROJECT_DIR/src/cockpit/"*.go; do
    [ -f "$f" ] || continue
    run_test "Go fmt: $(basename "$f")" "gofmt -l '$f' | wc -l | grep -q '^0$'"
  done
fi

# The tests of the program of the terminal.
#
# The tests of the panel of the terminal were written and never run:
# the suite of the project checked that the program is formatted, and
# nothing else — so a test that failed was a test that nobody saw.
if command -v go >/dev/null 2>&1; then
  run_test "Go tests: cockpit" "cd '$PROJECT_DIR/src/cockpit' && go test ./... >/dev/null 2>&1"
  run_test "Go tests: core" "cd '$PROJECT_DIR/core' && go test ./... >/dev/null 2>&1"
  run_test "Go tests: operator" "cd '$PROJECT_DIR/operator' && go test ./... >/dev/null 2>&1"
fi
fi

# ── Unit Tests ────────────────────────────────────────────────────────────
if want_section unit; then
echo
echo "=== Unit Tests ==="
require_files unit aipdlc aipdlc_cycle ci_coverage context_selector corporate_proxy daytona helpers logging mirrors \
  model_limits opencode_json_diff parallel_engine pre_session_check property provider_discovery routing \
  security_workflow state_detection

for f in "$SCRIPT_DIR/unit/"*.sh; do
  [ -f "$f" ] || continue
  run_test_file "$(basename "$f")" "$f"
done

# The Python unit tests run here as well as in the pipeline: a test that
# only the pipeline runs is a test that is only checked when it is too late
# to fix it. The files are plain scripts with a "test_" function each, so
# they run under pytest and on their own.
for f in "$SCRIPT_DIR"/unit/test_*.py; do
  [ -f "$f" ] || continue
  run_test "Python: tests/$(echo "$f" | sed "s|$SCRIPT_DIR/||")" "python3 '$f'"
done
fi

# ── Integration Tests ─────────────────────────────────────────────────────
if want_section integration; then
echo
echo "=== Integration Tests ==="
require_files integration agentic_mode aipdlc_parity aipdlc_standalone aipdlc_writers airgap_bundle args \
  containers dry_run help infra_services modes modules opencode_json_gen

for f in "$SCRIPT_DIR/integration/"*.sh; do
  [ -f "$f" ] || continue
  run_test_file "$(basename "$f")" "$f"
done
fi

# ── E2E Tests ─────────────────────────────────────────────────────────────
if want_section e2e; then
echo
if [ "$RUN_E2E" = "1" ]; then
  echo "=== End-to-End Tests (RUN_E2E=1) ==="
  require_files e2e aipdlc critical_path deployment_profiles dev_cli finalize full_install smoke_ci
  for f in "$SCRIPT_DIR/e2e/"*.sh; do
    [ -f "$f" ] || continue
    run_test_file "$(basename "$f")" "$f"
  done
else
  _e2e_count=$(find "$SCRIPT_DIR/e2e" -maxdepth 1 -name 'test_*.sh' 2>/dev/null | wc -l | tr -d ' ')
  SKIP=$((SKIP + _e2e_count))
  echo "=== End-to-End Tests ==="
  echo "  SKIP ${_e2e_count} e2e file(s) — re-run with --e2e (RUN_E2E=1)"
fi
fi

# ── Container Tests ───────────────────────────────────────────────────────
# The clean-machine check.
#
# It needs a container that starts from nothing, so it needs Docker and it
# takes a while. It is a section of its own: a machine without a Docker
# daemon is not a broken machine, and the check says so instead of failing.
if want_section container; then
echo
if [ "$RUN_CONTAINER" = "1" ]; then
  echo "=== Container Tests (RUN_CONTAINER=1) ==="
  require_files container clean_install
  for f in "$SCRIPT_DIR/container/"*.sh; do
    [ -f "$f" ] || continue
    run_test_file "$(basename "$f")" "$f"
  done
else
  _container_count=$(find "$SCRIPT_DIR/container" -maxdepth 1 -name 'test_*.sh' 2>/dev/null | wc -l | tr -d ' ')
  SKIP=$((SKIP + _container_count))
  echo "=== Container Tests ==="
  echo "  SKIP ${_container_count} container file(s) — re-run with --container (RUN_CONTAINER=1)"
fi
fi

# ── Results ───────────────────────────────────────────────────────────────
echo
echo "============================================================"
printf "  Results: %d passed, %d failed, %d skipped, %d total\n" "$PASS" "$FAIL" "$SKIP" "$TOTAL"
echo "============================================================"

if [ "$TEST_SANDBOX_ACTIVE" = "1" ] && [ -s "$TEST_SANDBOX_LOG" ]; then
  echo
  echo "  Unique privileged commands the suite tried to run (all intercepted):"
  sort "$TEST_SANDBOX_LOG" | uniq -c | sort -rn | head -20 | sed 's/^/    /'
fi

[ "$FAIL" -eq 0 ] || exit 1
if [ "$REQUIRE_ALL" = 1 ] && { [ "$SKIP" -ne 0 ] || [ "$PASS" -eq 0 ]; }; then
  echo "Required checks were skipped or no tests passed" >&2
  exit 1
fi
