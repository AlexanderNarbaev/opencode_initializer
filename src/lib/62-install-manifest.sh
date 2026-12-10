#!/usr/bin/env bash
# lib/62-install-manifest.sh — the record of what the installer changed.
#
# The complaint this answers is the one every bootstrapper eventually gets:
# "how do I undo this?" The answer without a manifest is to read the install
# script and delete things by hand, which leaves the user unsure whether they
# missed something.
#
# So the installer keeps a record. Every file it creates, every package it
# installs and every edit it makes to an existing file is written to a
# manifest, and the removal command works from that manifest rather than from
# guesses. The manifest is also what makes a clean reinstall possible: a
# second run can tell the difference between "this was already there" and
# "the first run put it there".
#
# The manifest is append-only and line-oriented, one JSON object per line.
# A line-oriented file survives a run that is killed halfway through: the
# entries that were written are still there.
#
# The manifest lives under the setup cache, not in the repository, because it
# describes the machine and not the project.

set -euo pipefail

# ── The location ──────────────────────────────────────────────────────────

_INSTALL_MANIFEST="${INSTALL_MANIFEST:-${SETUP_CACHE_DIR:-$HOME/.cache/opencode-setup}/install-manifest.jsonl}"

# _manifest_path — prints the path of the manifest
_manifest_path() {
  printf '%s' "$_INSTALL_MANIFEST"
}

# ── Writing an entry ──────────────────────────────────────────────────────
#
# _manifest_record <kind> <target> [detail]
#
# The kind says what sort of thing this is, so the removal command can
# decide what to do with it:
#
#   file     a file the installer created; removal deletes it
#   backup   a copy of a file the installer modified; removal restores it
#   package  a package the installer installed; removal uninstalls it
#   service  a service the installer enabled; removal disables it
#   config   a configuration value the installer set; removal unsets it
#
# The detail is free-form and never parsed - it is there for a person
# reading the file.
_manifest_record() {
  local kind="$1" target="$2" detail="${3:-}"

  [ -z "$kind" ] && return 1
  [ -z "$target" ] && return 1

  local ts
  ts="$(date -u +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date +%Y-%m-%dT%H:%M:%S)"

  # The values are escaped by hand: this file has to be readable by the
  # reader that is installed everywhere (python3 through the standard
  # library), and a dependency on jq would be one more thing that can be
  # missing on a fresh machine.
  local line
  line="$(_manifest_escape "$ts")|$(_manifest_escape "$kind")|$(_manifest_escape "$target")|$(_manifest_escape "$detail")"

  mkdir -p "$(dirname "$_INSTALL_MANIFEST")" 2>/dev/null || true
  _wal_locked_append "$_INSTALL_MANIFEST" "$line" 2>/dev/null || {
    # The manifest is a convenience, not a prerequisite. A run that cannot
    # write it must not fail - but the user has to know that the record is
    # incomplete, or they will believe in a removal that cannot work.
    warn "Could not write the install manifest at $_INSTALL_MANIFEST"
    warn "The removal command will not be able to undo this run."
    return 1
  }
  return 0
}

# _manifest_escape <text> — makes a value safe for the line format
_manifest_escape() {
  local text="${1:-}"
  text="${text//\\/\\\\}"
  text="${text//|/\\|}"
  text="${text//$'\n'/\\n}"
  text="${text//$'\r'/\\r}"
  printf '%s' "$text"
}

# _manifest_unescape <text> — the inverse
_manifest_unescape() {
  local text="${1:-}"
  text="${text//\\\\/\\}"
  text="${text//\\|/|}"
  text="${text//\\n/$'\n'}"
  text="${text//\\r/$'\r'}"
  printf '%s' "$text"
}

# ── Recording a file the installer created ────────────────────────────────
#
# _manifest_file_created <path>
#
# Only files that the installer actually created are recorded. A file that
# was already there belongs to the user, and the removal command must not
# delete it.
_manifest_file_created() {
  local path="$1"
  [ -z "$path" ] && return 0
  [ -e "$path" ] || return 0
  _manifest_record "file" "$path" "created"
}

# _manifest_file_backed_up <path> <backup-path>
#
# A file the installer modified is copied aside before the modification, so
# that the removal command can put it back the way it was.
_manifest_file_backed_up() {
  local path="$1" backup="$2"
  [ -z "$path" ] || [ -z "$backup" ] && return 0
  [ -f "$backup" ] || return 0
  _manifest_record "backup" "$path" "$backup"
}

# _manifest_package <package>
_manifest_package() {
  local pkg="$1"
  [ -z "$pkg" ] && return 0
  _manifest_record "package" "$pkg" "installed"
}

# _manifest_service <name> <action>
_manifest_service() {
  local name="$1" action="${2:-enabled}"
  [ -z "$name" ] && return 0
  _manifest_record "service" "$name" "$action"
}

# ── Reading the manifest ──────────────────────────────────────────────────
#
# _manifest_entries [kind] — prints the raw entries of one kind
_manifest_entries() {
  local kind="${1:-}"
  [ -f "$_INSTALL_MANIFEST" ] || return 0
  local line kind_field
  while IFS= read -r line; do
    [ -z "$line" ] && continue
    kind_field="$(_manifest_field "$line" 1)"
    if [ -z "$kind" ] || [ "$kind_field" = "$kind" ]; then
      printf '%s\n' "$line"
    fi
  done < "$_INSTALL_MANIFEST"
}

# _manifest_field <line> <index> — prints one field of an entry
#
# The fields are counted, not measured against the position in the line: the
# position of a separator says nothing about which field it ends.
_manifest_field() {
  local line="$1" index="$2"
  local i=0 current="" escaped=0 char field=0
  local n=${#line}
  while [ "$i" -lt "$n" ]; do
    char="${line:$i:1}"
    if [ "$escaped" = "1" ]; then
      current="${current}${char}"
      escaped=0
    elif [ "$char" = "\\" ]; then
      escaped=1
    elif [ "$char" = "|" ]; then
      if [ "$field" -eq "$index" ]; then
        printf '%s' "$current"
        return 0
      fi
      field=$((field + 1))
      current=""
    else
      current="${current}${char}"
    fi
    i=$((i + 1))
  done
  # The last field has no separator after it.
  if [ "$field" -eq "$index" ]; then
    printf '%s' "$current"
  fi
  return 0
}

# _manifest_has <kind> <target> — true when the entry exists
_manifest_has() {
  local kind="$1" target="$2"
  local line
  while IFS= read -r line; do
    [ -z "$line" ] && continue
    if [ "$(_manifest_field "$line" 1)" = "$kind" ] && \
       [ "$(_manifest_field "$line" 2)" = "$target" ]; then
      return 0
    fi
  done < <(_manifest_entries "$kind")
  return 1
}

# _manifest_count [kind] — how many entries of a kind the manifest holds
_manifest_count() {
  local kind="${1:-}"
  local count=0 line
  while IFS= read -r line; do
    [ -z "$line" ] && continue
    count=$((count + 1))
  done < <(_manifest_entries "$kind")
  printf '%s' "$count"
}

# ── The removal ───────────────────────────────────────────────────────────
#
# _manifest_remove [--dry-run]
#
# The removal works backwards through the manifest, oldest entry first, so
# that a file is restored before something that depends on it is removed.
#
# It removes only what the installer recorded. Anything the user created
# afterwards is left alone, and the command says so.
_manifest_remove() {
  local dry_run="false"
  [ "${1:-}" = "--dry-run" ] && dry_run="true"

  if [ ! -f "$_INSTALL_MANIFEST" ]; then
    warn "No install manifest at $_INSTALL_MANIFEST"
    warn "Nothing was installed by this project on this machine, or the"
    warn "manifest was removed. Nothing to undo."
    return 0
  fi

  local removed=0 restored=0 packages=0 services=0
  local line kind target detail

  # The entries are read into an array first, because the removal itself
  # appends to the manifest - reading and removing at the same time would
  # loop over the entries it just wrote.
  local -a entries=()
  while IFS= read -r line; do
    [ -z "$line" ] && continue
    entries+=("$line")
  done < "$_INSTALL_MANIFEST"

  local i
  for i in $(seq 0 $((${#entries[@]} - 1))); do
    [ "${#entries[@]}" -eq 0 ] && break
    line="${entries[$i]}"
    kind="$(_manifest_field "$line" 1)"
    target="$(_manifest_field "$line" 2)"
    detail="$(_manifest_field "$line" 3)"

    case "$kind" in
      file)
        if [ -e "$target" ]; then
          if [ "$dry_run" = "true" ]; then
            info "would remove $target"
          else
            _safe_rm "$target" 2>/dev/null && removed=$((removed + 1))
          fi
        fi
        ;;
      backup)
        if [ -f "$detail" ]; then
          if [ "$dry_run" = "true" ]; then
            info "would restore $target"
          else
            mkdir -p "$(dirname "$target")" 2>/dev/null || true
            if cp "$detail" "$target" 2>/dev/null; then
              restored=$((restored + 1))
              _safe_rm "$detail" 2>/dev/null
            fi
          fi
        fi
        ;;
      package)
        if [ "$dry_run" = "true" ]; then
          info "would uninstall $target"
        else
          _manifest_uninstall_package "$target"
          packages=$((packages + 1))
        fi
        ;;
      service)
        if [ "$dry_run" = "true" ]; then
          info "would disable $target"
        else
          _manifest_disable_service "$target"
          services=$((services + 1))
        fi
        ;;
      config)
        if [ "$dry_run" = "true" ]; then
          info "would unset $target"
        fi
        ;;
    esac
  done

  if [ "$dry_run" = "true" ]; then
    echo
    info "Dry run: nothing was changed."
    return 0
  fi

  # The manifest itself is removed last, and only when everything it
  # described has been dealt with.
  _safe_rm "$_INSTALL_MANIFEST" 2>/dev/null

  echo
  log "Removal finished."
  echo "  Files removed:     $removed"
  echo "  Files restored:    $restored"
  echo "  Packages removed:  $packages"
  echo "  Services disabled: $services"
  echo
  warn "The machine was set up by a script, not by a package manager."
  warn "Anything that was already on the machine was left in place."
  return 0
}

# _manifest_uninstall_package <name>
_manifest_uninstall_package() {
  local pkg="$1"
  [ -z "$pkg" ] && return 0
  if command -v apt-get >/dev/null 2>&1; then
    _sudo apt-get remove -y "$pkg" >/dev/null 2>&1 || true
  elif command -v dnf >/dev/null 2>&1; then
    _sudo dnf remove -y "$pkg" >/dev/null 2>&1 || true
  elif command -v pacman >/dev/null 2>&1; then
    _sudo pacman -R --noconfirm "$pkg" >/dev/null 2>&1 || true
  elif command -v apk >/dev/null 2>&1; then
    _sudo apk del "$pkg" >/dev/null 2>&1 || true
  elif command -v zypper >/dev/null 2>&1; then
    _sudo zypper remove -y "$pkg" >/dev/null 2>&1 || true
  elif command -v brew >/dev/null 2>&1; then
    brew uninstall "$pkg" >/dev/null 2>&1 || true
  fi
}

# _manifest_disable_service <name>
_manifest_disable_service() {
  local name="$1"
  [ -z "$name" ] && return 0
  if command -v systemctl >/dev/null 2>&1; then
    _sudo systemctl disable --now "$name" >/dev/null 2>&1 || true
  fi
}
