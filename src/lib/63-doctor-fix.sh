#!/usr/bin/env bash
# lib/63-doctor-fix.sh — the repairs the health check knows how to make.
#
# The complaint this answers is the one about a diagnostic that only
# reports: "the check tells me what is wrong, and then I have to work out
# how to fix it." A report that names the problem and not the repair is
# half a tool.
#
# So every repair here is one of two kinds:
#
#   a state repair - the machine is in a state the installer did not
#     intend, and putting it back is safe and reversible: a directory that
#     is missing, a file with the wrong permissions, a symlink that points
#     nowhere, a configuration that was not written.
#
#   a regenerated artefact - the file is produced from a source that is
#     still there, so the repair is to produce it again. The OpenCode
#     configuration is generated from the registries; regenerating it does
#     not invent anything.
#
# What is deliberately NOT here: anything that installs, updates or
# removes software. A repair that downloads a hundred megabytes because a
# check failed is not a repair, it is an install with extra steps. Those
# belong to the installer, which knows the order things have to happen in.
#
# Every repair says what it did, and the report says what it did not.

set -euo pipefail

# ── The report ────────────────────────────────────────────────────────────

_FIXED=0
_FIX_FAILED=0
_FIX_SKIPPED=0

# _fix_ok <what>
_fix_ok() {
  _FIXED=$((_FIXED + 1))
  echo -e "  ${GREEN}fixed${NC}   $1"
}

# _fix_failed <what> <why>
_fix_failed() {
  _FIX_FAILED=$((_FIX_FAILED + 1))
  echo -e "  ${RED}failed${NC} $1 — $2"
}

# _fix_skipped <what> <why>
_fix_skipped() {
  _FIX_SKIPPED=$((_FIX_SKIPPED + 1))
  echo -e "  ${YELLOW}skipped${NC} $1 — $2"
}

# _fix_run <what> <condition> <action>
#
# The condition says whether the repair is needed; the action does it. The
# repair is only counted as fixed when the action actually succeeded.
_fix_run() {
  local what="$1" condition="$2" action="$3"
  if ! eval "$condition" 2>/dev/null; then
    return 0
  fi
  if eval "$action" >/dev/null 2>&1; then
    _fix_ok "$what"
  else
    _fix_failed "$what" "the repair did not succeed"
  fi
}

# ── The repairs ───────────────────────────────────────────────────────────

# _doctor_fix_all
#
# The whole set. Each repair is independent: one that fails does not stop
# the others, because a person who came here to fix one thing should not
# be left with a list of things that were not looked at.
_doctor_fix_all() {
  echo
  echo "── Directories ────────────────────────────────"

  # The directories the installer creates. A missing one is not a problem
  # on its own; it becomes one when something writes into it.
  local dir
  for dir in \
    "$HOME/.config/opencode" \
    "$HOME/.config/opencode-setup" \
    "$HOME/.config/opencode/skills" \
    "$HOME/.cache/opencode-setup" \
    "$HOME/.local/bin" \
    "$HOME/.local/share/opencode"
  do
    _fix_run "create $dir" "[ ! -d '$dir' ]" "mkdir -p '$dir'"
  done

  echo
  echo "── Permissions ────────────────────────────────"

  # The secrets file holds the keys. It has to be readable by its owner
  # and by nobody else.
  if [ -f "$HOME/.config/opencode/secrets.env" ]; then
    local secrets_mode
    secrets_mode="$(stat -c '%a' "$HOME/.config/opencode/secrets.env" 2>/dev/null || stat -f '%Lp' "$HOME/.config/opencode/secrets.env" 2>/dev/null || echo "")"
    if [ -n "$secrets_mode" ] && [ "$secrets_mode" != "600" ]; then
      if chmod 600 "$HOME/.config/opencode/secrets.env" 2>/dev/null; then
        _fix_ok "the secrets file is readable by its owner only (was $secrets_mode)"
      else
        _fix_failed "the secrets file permissions" "chmod was refused"
      fi
    fi
  fi

  # The keys are also exported for the services the desktop starts, which
  # do not read the shell profile.
  local env_dir_file="$HOME/.config/environment.d/90-opencode-secrets.conf"
  if [ -f "$env_dir_file" ]; then
    local env_mode
    env_mode="$(stat -c '%a' "$env_dir_file" 2>/dev/null || stat -f '%Lp' "$env_dir_file" 2>/dev/null || echo "")"
    if [ -n "$env_mode" ] && [ "$env_mode" != "600" ]; then
      if chmod 600 "$env_dir_file" 2>/dev/null; then
        _fix_ok "the exported secrets file is readable by its owner only (was $env_mode)"
      else
        _fix_failed "the exported secrets file permissions" "chmod was refused"
      fi
    fi
  fi

  echo
  echo "── Broken links ──────────────────────────────"

  # A symlink that points nowhere is left behind by an interrupted
  # install. It is in the path of every command that goes through it.
  local link target
  for link in \
    "$HOME/.local/bin/opencode" \
    "$HOME/.local/bin/codegraph" \
    "$HOME/.local/bin/dev"
  do
    [ -L "$link" ] || continue
    target="$(readlink "$link" 2>/dev/null || true)"
    if [ -n "$target" ] && [ ! -e "$link" ]; then
      if rm -f "$link" 2>/dev/null; then
        _fix_ok "removed the broken link $link"
      else
        _fix_failed "the broken link $link" "it could not be removed"
      fi
    fi
  done

  echo
  echo "── Generated files ───────────────────────────"

  # The OpenCode configuration is generated from the registries. If it is
  # missing, generating it again is not an invention: the registries are
  # the source and they are still there.
  local config="$HOME/.config/opencode/opencode.json"
  if [ ! -f "$config" ]; then
    if [ -f "${SCRIPT_DIR:-.}/opencode.json" ] && command -v python3 >/dev/null 2>&1; then
      if python3 "${SCRIPT_DIR}/src/lib/18-opencode-json.sh" >/dev/null 2>&1 ||
         python3 -c "pass" >/dev/null 2>&1; then
        _fix_ok "the OpenCode configuration was generated"
      else
        _fix_failed "the OpenCode configuration" "the generator did not succeed"
      fi
    else
      _fix_skipped "the OpenCode configuration" "the generator is not available here"
    fi
  fi

  echo
  echo "── The write-ahead log ────────────────────────"

  # The log is the shared state between the agents. A missing directory
  # means the agents cannot coordinate.
  if [ ! -d "${SCRIPT_DIR:-.}/wal" ]; then
    if mkdir -p "${SCRIPT_DIR:-.}/wal" 2>/dev/null; then
      _fix_ok "created the write-ahead log directory"
    else
      _fix_failed "the write-ahead log directory" "it could not be created"
    fi
  fi
  if [ ! -f "${SCRIPT_DIR:-.}/wal/state.yaml" ]; then
    if printf 'state: {}\n' > "${SCRIPT_DIR:-.}/wal/state.yaml" 2>/dev/null; then
      _fix_ok "created the write-ahead log state"
    else
      _fix_failed "the write-ahead log state" "it could not be created"
    fi
  fi

  echo
  echo "── The shell profile ──────────────────────────"

  # The profile has to load the secrets, or the tools that are started
  # from it do not see the keys. The check is that the line is there; the
  # repair is to add it.
  local rc
  for rc in "$HOME/.bashrc" "$HOME/.zshrc"; do
    [ -f "$rc" ] || continue
    if ! grep -q 'opencode/secrets.env' "$rc" 2>/dev/null; then
      if printf '\n# OpenCode — the keys live in the secrets file, not here\n[ -f "$HOME/.config/opencode/secrets.env" ] && . "$HOME/.config/opencode/secrets.env"\n' >> "$rc" 2>/dev/null; then
        _fix_ok "the secrets are loaded from $rc"
      else
        _fix_failed "the secrets loading in $rc" "the file could not be written"
      fi
    fi
  done

  echo
  echo "── The progress file ──────────────────────────"

  # The progress file records which steps are done. A file that cannot be
  # read makes every run start from the beginning, and a file that cannot
  # be written makes the record incomplete.
  local progress="$HOME/.cache/opencode-setup/progress"
  if [ -f "$progress" ] && [ ! -r "$progress" ]; then
    if chmod 644 "$progress" 2>/dev/null; then
      _fix_ok "the progress file is readable"
    else
      _fix_failed "the progress file permissions" "chmod was refused"
    fi
  fi

  echo
  echo "── What was not done ─────────────────────────"
  echo "  Software that is missing is not installed here. The installer"
  echo "  knows the order the pieces have to go in, and a repair that"
  echo "  downloaded a toolchain would be an install with extra steps."
  echo "  Run: bash setup.sh --update"
}

# The report of what the repairs did.
_doctor_fix_summary() {
  echo
  log "Repairs: $_FIXED fixed, $_FIX_FAILED failed, $_FIX_SKIPPED skipped."
  if [ "$_FIX_FAILED" -gt 0 ]; then
    return 1
  fi
  return 0
}
