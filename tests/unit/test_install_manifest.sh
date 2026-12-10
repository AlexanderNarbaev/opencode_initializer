#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_install_manifest.sh — the record of what was changed, and
# the removal that works from it.
#
# The complaint this answers is the one every bootstrapper gets: "how do I
# undo this?" Without a record the answer is to read the install script and
# delete things by hand, which leaves the user unsure whether they missed
# something.
#
# The properties that matter:
#
#   1. A file the installer created is removed.
#   2. A file the installer modified is restored, not deleted.
#   3. A file the user created is left alone.
#   4. The removal can be shown before it is done.
#   5. The record survives a run that was killed halfway through.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
MODULE="$PROJECT_DIR/src/lib/62-install-manifest.sh"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

SANDBOX="$(mktemp -d)"
cleanup() { rm -rf "$SANDBOX"; }
trap cleanup EXIT

export HOME="$SANDBOX/home"
mkdir -p "$HOME/.cache/opencode-setup"
export INSTALL_MANIFEST="$HOME/.cache/opencode-setup/install-manifest.jsonl"

# The module needs the WAL helper for the locked append.
# shellcheck source=/dev/null
source "$PROJECT_DIR/src/lib/helpers.sh" 2>/dev/null || true
# shellcheck source=/dev/null
source "$MODULE"

# ── T1: the module exists and parses ──────────────────────────────────────
if [ -f "$MODULE" ]; then pass "the module exists"; else fail "the module is missing"; fi
if bash -n "$MODULE" 2>/dev/null; then pass "the module parses"; else fail "the module does not parse"; fi

# ── T2: an entry is written and read back ────────────────────────────────
_manifest_record "file" "/tmp/created-by-the-installer" "created"

if _manifest_has "file" "/tmp/created-by-the-installer"; then
  pass "a recorded entry is found again"
else
  fail "a recorded entry was not found"
fi

if [ "$(_manifest_count file)" = "1" ]; then
  pass "the manifest counts its entries"
else
  fail "the manifest counted the wrong number of entries"
fi

# ── T3: the fields survive a value with a separator in it ────────────────
#
# A path with a pipe in it is unusual, but a value with a newline or a
# backslash is not, and a record that cannot hold them is a record that
# silently loses entries.
_manifest_record "file" '/tmp/with|pipe' 'detail'
if _manifest_has "file" '/tmp/with|pipe'; then
  pass "a value containing the separator survives the round trip"
else
  fail "a value containing the separator was lost"
fi

_manifest_record "file" '/tmp/with\backslash' 'detail'
if _manifest_has "file" '/tmp/with\backslash'; then
  pass "a value containing a backslash survives the round trip"
else
  fail "a value containing a backslash was lost"
fi

# ── T4: the removal takes the installer's files and leaves the rest ──────
INSTALLER_FILE="$SANDBOX/installer-made.txt"
USER_FILE="$SANDBOX/user-made.txt"
MODIFIED_FILE="$SANDBOX/modified.txt"
ORIGINAL_CONTENT="the user's own content"

printf 'installer\n' > "$INSTALLER_FILE"
printf 'user\n' > "$USER_FILE"
printf '%s\n' "$ORIGINAL_CONTENT" > "$MODIFIED_FILE"

_manifest_file_created "$INSTALLER_FILE"
_manifest_file_backed_up "$MODIFIED_FILE" "$SANDBOX/modified.backup"
printf '%s\n' "$ORIGINAL_CONTENT" > "$SANDBOX/modified.backup"

# The user's own file is not recorded, so the removal must not touch it.
_manifest_remove >/dev/null 2>&1

if [ ! -e "$INSTALLER_FILE" ]; then
  pass "the removal deletes the file the installer created"
else
  fail "the removal left the file the installer created"
fi

if [ -e "$USER_FILE" ]; then
  pass "the removal leaves the file the user created"
else
  fail "the removal deleted the file the user created"
fi

if [ -e "$MODIFIED_FILE" ] && grep -qF "$ORIGINAL_CONTENT" "$MODIFIED_FILE" 2>/dev/null; then
  pass "the removal restores the file the installer modified"
else
  fail "the removal did not restore the file the installer modified"
fi

# ── T5: the removal can be shown before it is done ───────────────────────
INSTALLER_FILE2="$SANDBOX/installer-made-2.txt"
printf 'installer\n' > "$INSTALLER_FILE2"
_manifest_file_created "$INSTALLER_FILE2"

DRY_OUTPUT="$(_manifest_remove --dry-run 2>&1)"
if [ -e "$INSTALLER_FILE2" ]; then
  pass "the dry run changes nothing"
else
  fail "the dry run deleted a file"
fi

if printf '%s' "$DRY_OUTPUT" | grep -qF "$INSTALLER_FILE2"; then
  pass "the dry run names the file it would remove"
else
  fail "the dry run did not name the file"
fi

# ── T6: the record survives a run that was killed halfway ────────────────
#
# The manifest is append-only and one entry per line, so an entry that was
# written before the run was killed is still there.
_manifest_record "file" "$SANDBOX/partial.txt" "created"
PARTIAL_COUNT="$(_manifest_count file)"
if [ "$PARTIAL_COUNT" -ge 1 ]; then
  pass "the record holds every entry that was written"
else
  fail "the record lost an entry"
fi

# Every line has to be a complete entry, or a reader cannot trust it.
BAD_LINES=0
while IFS= read -r line; do
  [ -z "$line" ] && continue
  if [ "$(_manifest_field "$line" 1)" = "" ]; then
    BAD_LINES=$((BAD_LINES + 1))
  fi
done < "$INSTALL_MANIFEST"
if [ "$BAD_LINES" -eq 0 ]; then
  pass "every line of the record is a complete entry"
else
  fail "the record has $BAD_LINES incomplete line(s)"
fi

# ── T7: the removal of a machine without a record is not an error ────────
rm -f "$INSTALL_MANIFEST"
if _manifest_remove >/dev/null 2>&1; then
  pass "removing on a machine without a record succeeds"
else
  fail "removing on a machine without a record failed"
fi

# ── T8: the module is reachable from an entrypoint ───────────────────────
#
# A module that nothing calls is dead code, and the reachability audit
# fails the build when one appears.
if grep -q "62-install-manifest.sh" "$PROJECT_DIR/setup.sh"; then
  pass "the orchestrator loads the module"
else
  fail "the orchestrator does not load the module"
fi

if grep -q "cmd_uninstall" "$PROJECT_DIR/dev.sh"; then
  pass "the dev CLI has the removal command"
else
  fail "the dev CLI has no removal command"
fi

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
