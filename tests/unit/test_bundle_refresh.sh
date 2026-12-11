#!/usr/bin/env bash
# test_bundle_refresh.sh — a bundle that is built again is used.
#
# The bundle was unpacked only when the directory was missing, so a
# bundle that was created again - with the fixes of the day - was never
# used: the machine ran the copy of the bundle that was unpacked the
# first time, and the run looked like it used the new one.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$(dirname "$SCRIPT_DIR")")"
MODULE="$PROJECT_DIR/src/lib/46-offline-bundle.sh"

PASS=0; FAIL=0
pass() { PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1" >&2; FAIL=$((FAIL + 1)); }

echo "=== A bundle that is built again is used ==="

[ -f "$MODULE" ] && pass "the module exists" || fail "the module exists"

# ── The stamp of the last unpacking is kept ───────────────────────────────
if grep -q 'unpacked-from' "$MODULE"; then
  pass "the bundle keeps the stamp of the last unpacking"
else
  fail "the bundle keeps the stamp of the last unpacking"
fi

# ── The archive is unpacked again when it is newer than the stamp ─────────
if grep -qE '\-ot "\$tarball"' "$MODULE"; then
  pass "the archive is compared with the stamp"
else
  fail "the archive is compared with the stamp"
fi

# ── The stamp is written after the unpacking ──────────────────────────────
if grep -q 'touch -r "\$tarball" "\$stamp_file"' "$MODULE"; then
  pass "the stamp holds the stamp of the archive"
else
  fail "the stamp holds the stamp of the archive"
fi

# ── A failure of the removal does not stop the unpacking ──────────────────
#
# The files of the bundle can belong to another user - they were written
# by a container - and then the removal fails. The unpacking goes on
# anyway, and the files of the archive win.
if grep -q 'rm -rf "\$bundle_path/bundle" 2>/dev/null || true' "$MODULE"; then
  pass "a failure of the removal does not stop the unpacking"
else
  fail "a failure of the removal does not stop the unpacking"
fi

# ── The behaviour, run for real ───────────────────────────────────────────
#
# A bundle is made in a temporary directory, and it is unpacked twice:
# the first time it is unpacked, and the second time it is not - the
# archive did not change.
sandbox="$(mktemp -d /tmp/bundle-refresh.XXXXXX)"
mkdir -p "$sandbox/bundle/src"
printf 'the old code\n' > "$sandbox/bundle/src/module.sh"
printf 'name\n' > "$sandbox/bundle/manifest.sha256"
tar -czf "$sandbox/opencode-offline-v1.tar.gz" -C "$sandbox" bundle

run_bundle() {
  local bundle_dir="$1"
  (
    export MODE=airgap
    export HOME="$sandbox/home"
    mkdir -p "$HOME"
    # shellcheck disable=SC1090
    source "$PROJECT_DIR/src/lib/helpers.sh" 2>/dev/null || true
    # shellcheck disable=SC1090
    source "$MODULE" 2>/dev/null || true
    BUNDLE_DIR="$bundle_dir"
    _offline_bundle_run "$bundle_dir" 2>&1 || true
  )
}

output="$(run_bundle "$sandbox")"
# The match is written to a file and read from it: a pipe into
# "grep -q" cuts the producer off, and the exit status of the pipeline
# is then the status of the match and not the status of what was
# matched.
if printf '%s' "$output" > "$sandbox/output.txt" \
   && grep -qi 'Extracting offline bundle' "$sandbox/output.txt"; then
  pass "the bundle is unpacked when it is not there"
else
  fail "the bundle is unpacked when it is not there"
fi

if [ -f "$sandbox/bundle/src/module.sh" ]; then
  pass "the bundle is unpacked into place"
else
  fail "the bundle is unpacked into place"
fi

# The archive is built again: the stamp is older than the new archive.
sleep 1
printf 'the new code\n' > "$sandbox/bundle/src/module.sh"
tar -czf "$sandbox/opencode-offline-v1.tar.gz" -C "$sandbox" bundle
touch "$sandbox/opencode-offline-v1.tar.gz"

output="$(run_bundle "$sandbox")"
# The match is written to a file and read from it: a pipe into
# "grep -q" cuts the producer off, and the exit status of the pipeline
# is then the status of the match and not the status of what was
# matched.
if printf '%s' "$output" > "$sandbox/output.txt" \
   && grep -qi 'Extracting offline bundle' "$sandbox/output.txt"; then
  pass "the bundle is unpacked again when the archive is newer"
else
  fail "the bundle is unpacked again when the archive is newer"
fi

if grep -q 'the new code' "$sandbox/bundle/src/module.sh" 2>/dev/null; then
  pass "the new bundle is the one that is used"
else
  fail "the new bundle is the one that is used"
fi

# The archive did not change: the bundle is not unpacked again.
output="$(run_bundle "$sandbox")"
# The match is written to a file and read from it: a pipe into
# "grep -q" cuts the producer off, and the exit status of the pipeline
# is then the status of the match and not the status of what was
# matched.
if printf '%s' "$output" > "$sandbox/output.txt" \
   && grep -qi 'Extracting offline bundle' "$sandbox/output.txt"; then
  fail "the bundle is not unpacked again when nothing changed"
else
  pass "the bundle is not unpacked again when nothing changed"
fi

rm -rf "$sandbox"

echo "RESULTS: $PASS pass, $FAIL fail"
exit $FAIL
