#!/usr/bin/env bash
# ============================================================================
# ISOLATED Unit Test for the Trivy security workflow.
# Target: .github/workflows/security.yml
#
# Context: on the GitVerse runner the upstream aquasecurity/trivy-action clones
# aquasecurity/trivy from github.com during its install step. That clone is
# attempted with the GitVerse token, github.com answers 401, git then asks for
# a username interactively and the job dies with exit code 128. The workflow
# must therefore install the pinned release asset itself and never depend on
# the upstream action.
#
# Isolation: structural assertions only (no network, no runner).
# ============================================================================
set -uo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
TESTS_PASS=0; TESTS_FAIL=0
WF="$PROJECT_DIR/.github/workflows/security.yml"
# The Trivy installation moved into a reusable composite action, so the
# installer checks belong to the action, not to the workflow.
ACTION="$PROJECT_DIR/.github/actions/install-trivy/action.yml"

assert() {
  local d="$1" c="$2"
  if (eval "$c") &>/dev/null; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $d" >&2
  fi
}

assert_grep() {
  local d="$1" needle="$2" file="$3"
  if grep -qF -- "$needle" "$file"; then
    TESTS_PASS=$((TESTS_PASS + 1))
  else
    TESTS_FAIL=$((TESTS_FAIL + 1))
    echo "    FAIL: $d (missing: $needle)" >&2
  fi
}

echo "=== Testing security workflow (Trivy) ==="

# ── File exists ─────────────────────────────────────────────────────────────
assert "security.yml exists" "[ -f '$WF' ]"

# ── Workflow structure ──────────────────────────────────────────────────────
assert_grep "workflow pins the trivy version in one place" "TRIVY_VERSION:" "$WF"
assert_grep "workflow uses the reusable installer" "actions/install-trivy" "$WF"
assert "the reusable installer exists" "[ -f '$ACTION' ]"
assert_grep "workflow calls trivy directly" "trivy fs" "$WF"
assert_grep "blocking job exits 1 on findings" "--exit-code 1" "$WF"
assert_grep "blocking job keeps CRITICAL,HIGH" "--severity CRITICAL,HIGH" "$WF"
assert_grep "blocking job ignores unfixed" "--ignore-unfixed" "$WF"
assert_grep "advisory job is non-blocking" "continue-on-error: true" "$WF"
assert_grep "advisory job exits 0" "--exit-code 0" "$WF"
assert_grep "advisory job scans secrets too" "--scanners vuln,secret" "$WF"
assert_grep "submodules are excluded" "--skip-dirs upstream" "$WF"
assert_grep "permissions are least-privilege" "contents: read" "$WF"
assert_grep "workflow has both jobs" "trivy-advisory:" "$WF"

# ── The upstream action must NOT be used anymore (comments are ignored) ─────
if grep -vE '^[[:space:]]*#' "$WF" | grep -qF "aquasecurity/trivy-action"; then
  TESTS_FAIL=$((TESTS_FAIL + 1))
  echo "    FAIL: no upstream trivy-action dependency" >&2
else
  TESTS_PASS=$((TESTS_PASS + 1))
fi

# ── The reusable installer structure ───────────────────────────────────────
assert_grep "installer verifies the checksum" "sha256sum" "$ACTION"
assert_grep "installer fails on a checksum mismatch" "Checksum mismatch" "$ACTION"
assert_grep "installer fails on a missing checksum" "No checksum for" "$ACTION"
assert_grep "installer downloads the release asset" "releases/download" "$ACTION"
assert_grep "installer uses the published checksums file" "checksums.txt" "$ACTION"
assert_grep "installer exports the binary path" "GITHUB_PATH" "$ACTION"
assert_grep "installer extracts the binary" "tar -xzf" "$ACTION"
assert_grep "installer prints the version" "--version" "$ACTION"
assert_grep "installer takes the version as an input" "inputs:" "$ACTION"

# ── The image scan closes the gap a filesystem scan cannot ────────────────
assert_grep "the container image is scanned" "image-scan:" "$WF"
assert_grep "the image scan builds the image" "docker build -t" "$WF"
assert_grep "the image scan uses trivy image" "trivy image" "$WF"
assert_grep "the image scan is blocking" "--exit-code 1" "$WF"
# The act-based GitVerse runner has no docker socket inside the job container,
# so the image scan is GitHub-only.
assert_grep "the image scan is limited to GitHub" "server_url == 'https://github.com'" "$WF"

# ── YAML sanity (python yaml if available) ─────────────────────────────────
YAML_CHECK="$(mktemp)"
cat > "$YAML_CHECK" <<'PYEOF_CHECK'
import sys
import yaml
with open(sys.argv[1]) as fh:
    yaml.safe_load(fh)
PYEOF_CHECK
if command -v python3 >/dev/null 2>&1 && python3 -c 'import yaml' 2>/dev/null; then
  assert "security.yml parses as YAML" "python3 $YAML_CHECK $WF"
  assert "the install-trivy action parses as YAML" "python3 $YAML_CHECK $ACTION"
else
  echo "    SKIP: PyYAML not available, YAML parse check skipped"
fi
rm -f "$YAML_CHECK"

echo "test_security_workflow: $TESTS_PASS passed, $TESTS_FAIL failed"
[ "$TESTS_FAIL" -eq 0 ] || exit 1
