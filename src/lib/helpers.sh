#!/usr/bin/env bash
# lib/helpers.sh — shared functions for setup.sh and dev CLI
set -euo pipefail

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
CYAN='\033[0;36m'
BLUE='\033[0;34m'
MAGENTA='\033[0;35m'
GRAY='\033[0;90m'
BOLD='\033[1m'
NC='\033[0m'
log() { echo -e "${GREEN}[✓]${NC} $(date +%H:%M:%S) $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $(date +%H:%M:%S) $1" >&2; }
err() {
  echo -e "${RED}[✗]${NC} $(date +%H:%M:%S) $1" >&2
  exit 1
}
info() { echo -e "${CYAN}[i]${NC} $(date +%H:%M:%S) $1"; }
section() {
  echo
  echo -e "${CYAN}─── $1 ───${NC}"
}

# ── Progress indicators ───────────────────────────────────────────────────────
# Spinner frames for in-line animation
SPIN_CHARS='⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏'
_spin_idx=0
_spin_pid=""

# Start a spinner: _spin_start "Installing packages..."
# Then after work done: _spin_stop "✓" or _spin_stop "✗"
_spin_start() {
  local msg="$1"
  _spin_pid=""
  printf "\r  ${CYAN}%s${NC} ${GRAY}%s${NC}" "${SPIN_CHARS:0:1}" "$msg"
  (
    # The spinner ends when the shell that started it ends.
    #
    # The spinner writes to the output of the shell, and the output of
    # a shell is collected through a pipe. The pipe is closed when every
    # process that writes to it is gone - so a spinner that outlives
    # the shell holds the pipe open, and the step that collects the
    # output waits for a spinner that never stops.
    #
    # The shell that failed between the start and the stop is the case:
    # the stop is never reached, and the spinner keeps going.
    local i=0
    local parent=$PPID
    while kill -0 "$parent" 2>/dev/null; do
      printf "\r  ${CYAN}%s${NC} ${GRAY}%s${NC}" "${SPIN_CHARS:$((i % 10)):1}" "$msg"
      i=$((i + 1))
      sleep 0.1
    done
  ) &
  _spin_pid=$!
  disown $_spin_pid 2>/dev/null || true
}

_spin_stop() {
  local result="${1:- }"
  [ -n "$_spin_pid" ] && kill $_spin_pid 2>/dev/null || true
  _spin_pid=""
  case "$result" in
    "✓") printf "\r  ${GREEN}✓${NC}\n" ;;
    "✗") printf "\r  ${RED}✗${NC}\n" ;;
    *) printf "\r\033[K" ;;
  esac
}

# One-line progress: _progress "Step 3/19" "Installing Node.js..."
# Updates the same line with progress info
_progress() {
  local step="$1" msg="$2"
  printf "\r  ${BLUE}[%s]${NC} ${GRAY}%s${NC}" "$step" "$msg"
}

# Run command with spinner: _run_spin "Installing..." cmd arg1 arg2
_run_spin() {
  local msg="$1"
  shift
  _spin_start "$msg"
  if "$@" 2>/dev/null; then
    _spin_stop "✓"
    return 0
  else
    _spin_stop "✗"
    return 1
  fi
}

# Blurred progress line — for sensitive or verbose output
_blur() {
  local msg="$1" max="${2:-60}"
  printf "\r  ${MAGENTA}▌${NC} ${GRAY}%.*s...${NC}" "$max" "$msg"
}

# shellcheck disable=SC2034
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DL_CACHE="${HOME}/.cache/opencode-setup"
mkdir -p "$DL_CACHE"
# The file of the secrets may be named from the outside - a check that
# runs on a file of its own, and not on the file of the machine.
SECRETS_FILE="${SECRETS_FILE:-${HOME}/.config/opencode/secrets.env}"
mkdir -p "$(dirname "$SECRETS_FILE")"

cleanup() {
  local exit_code=$?
  rm -f /tmp/docker-install.*.sh /tmp/uv-install.*.sh /tmp/bun-install.*.sh \
    /tmp/sdkman-install.sh /tmp/superpowers.* /tmp/dotnet-install.*.sh \
    /tmp/rustup-init.*.sh /tmp/opencode-install.sh /tmp/ollama-install.sh 2>/dev/null
  npm config set strict-ssl true 2>/dev/null || true
  if [ $exit_code -ne 0 ] && [ "${MODE:-}" != "health" ]; then
    warn "Script exited with code $exit_code at $(date +%H:%M:%S)"
    warn "Log: ${SETUP_LOG:-not started}"
    warn "Re-run: bash ~/setup.sh --health ; or resume with --full (progress tracked)"
  fi
  exit $exit_code
}
trap cleanup EXIT INT TERM

_curl() {
  local url="$1" out="${2:-}" attempt=1 max=5 cache_key cache_file

  # A machine without a network does not reach anything.
  #
  # The download waited for it anyway: five attempts, each with a
  # timeout of thirty seconds and a growing pause between them. Every
  # step of the installation that needed something from the internet
  # spent minutes saying that it could not have it.
  #
  # The cache is still served - the bundle carries what was fetched
  # earlier - but nothing is waited for.
  if [ "${ISOLATED_CIRCUIT:-false}" = "true" ]; then
    cache_key=$(echo "$url" | _md5 | awk '{print $1}')
    cache_file="$DL_CACHE/${cache_key}.dl"
    if [ -n "$out" ] && [ -f "$cache_file" ]; then
      cp "$cache_file" "$out" 2>/dev/null && return 0
    fi
    warn "No network on this machine — $url is not fetched."
    return 1
  fi

  cache_key=$(echo "$url" | _md5 | awk '{print $1}')
  cache_file="$DL_CACHE/${cache_key}.dl"
  # The cache is served when it is there and it is fresh.
  #
  # The chain of the conditions was written as one line, and the line
  # ended the shell when the first condition was false: the file was not
  # in the cache, the chain was false, and the shell ended the run of the
  # caller — so the file was never fetched, and the caller was told
  # that the download failed.
  if [ -n "$out" ] && [ -f "$cache_file" ]; then
    local _age
    _age=$(($(date +%s) - $(_file_mtime "$cache_file" 2>/dev/null || echo 0)))
    if [ "$_age" -lt 86400 ]; then
      cp "$cache_file" "$out" 2>/dev/null || true
      return 0
    fi
  fi
  # Corporate proxy support: HTTP_PROXY, HTTPS_PROXY, NO_PROXY env vars
  local proxy_opts=""
  [ -n "${HTTPS_PROXY:-${https_proxy:-}}" ] && proxy_opts="$proxy_opts --proxy ${HTTPS_PROXY:-${https_proxy}}"
  [ -n "${HTTP_PROXY:-${http_proxy:-}}" ] && [ -z "$proxy_opts" ] && proxy_opts="$proxy_opts --proxy ${HTTP_PROXY:-${http_proxy}}"
  # Corporate certificate support: CURL_CA_BUNDLE, REQUESTS_CA_BUNDLE
  [ -n "${CURL_CA_BUNDLE:-}" ] && [ -f "${CURL_CA_BUNDLE}" ] && proxy_opts="$proxy_opts --cacert ${CURL_CA_BUNDLE}"

  # A reachability probe must fail fast.
  #
  # The download path waits: a big artifact that is slow to arrive is worth
  # waiting for. A probe that asks "can I reach this host at all" is not -
  # and with the default five attempts, a 30 s connect timeout and an
  # exponential backoff, one unreachable host cost two and a half minutes.
  # The preflight probes five hosts, so a machine behind a corporate proxy
  # that blocks one of them spent more than four minutes before the run
  # could continue.
  #
  # _curl_probe <url> therefore uses a short timeout and a single attempt.
  # It is used where the answer is "is this reachable", not "get this file".
  if [ "${_CURL_PROBE:-false}" = "true" ]; then
    curl -fsSL --connect-timeout "${_CURL_PROBE_TIMEOUT:-5}" --max-time "${_CURL_PROBE_TIMEOUT:-5}" $proxy_opts "$url" >/dev/null 2>&1 && return 0
    return 1
  fi

  # The bounds of the download.
  #
  # The bound was thirty seconds for the connection and two minutes
  # for the answer, five times over - so one unreachable address cost
  # twelve minutes, and a machine behind a corporate proxy that
  # blocks one of them spent the whole of that before the run could
  # continue.
  #
  # The runner of a pipeline is given the short bound: it fetches what
  # it needs and it says that it did not get it.
  local connect_bound="${CURL_CONNECT_TIMEOUT:-30}"
  local max_bound="${CURL_MAX_TIME:-120}"
  local attempts="$max"
  local try_mirror=true
  if [ "${CI_MODE:-false}" = "true" ]; then
    connect_bound="${CURL_CONNECT_TIMEOUT_CI:-5}"
    max_bound="${CURL_MAX_TIME_CI:-10}"
    attempts=1
    # The mirror is not tried in the mode of the runner: the mirror is
    # another address, and the runner asked for one address.
    try_mirror=false
  fi

  # Mirror-aware: try primary URL, then GH proxy mirror for github.com
  while [ $attempt -le $attempts ]; do
    if [ -n "$out" ]; then
      # The failure of the download is not the failure of the shell.
      #
      # The command of the download was given to the shell without a
      # guard, and the shell ended the run of the caller on the failure
      # of the download: the caller was told that the file was not
      # fetched, and the file was not fetched because the run ended
      # before the attempt was made.
      curl -fsSL --connect-timeout "$connect_bound" --max-time "$max_bound" --retry 1 --retry-delay 3 $proxy_opts -o "$out" "$url" 2>/dev/null || true
        # The file is checked, and not the code of the download.
        #
        # The code of the download was made always successful, so that
        # the failure of the download does not end the run of the caller
        # - and the caller was told that the file was fetched when it
        # was not: the file was empty, and the caller built the thing
        # from an empty file.
        if [ -s "$out" ]; then
          cp "$out" "$cache_file" 2>/dev/null || true
          return 0
        fi
        rm -f "$out" 2>/dev/null || true
      # Try GitHub mirror as fallback
      if [ "$try_mirror" = "true" ] && echo "$url" | grep -q 'github.com\|githubusercontent.com'; then
        local mirror_url
        mirror_url=$(echo "$url" | sed 's|https://github\.com|https://ghproxy.com/https://github.com|;s|https://raw\.githubusercontent\.com|https://ghproxy.com/https://raw.githubusercontent.com|')
        [ "$mirror_url" != "$url" ] && curl -fsSL --connect-timeout "$connect_bound" --max-time "$max_bound" --retry 1 --retry-delay 3 $proxy_opts -o "$out" "$mirror_url" 2>/dev/null || true && {
          cp "$out" "$cache_file" 2>/dev/null || true
          return 0
        }
      fi
    else
      curl -fsSL --connect-timeout "$connect_bound" --max-time "$max_bound" --retry 1 --retry-delay 3 $proxy_opts "$url" 2>/dev/null || true && return 0
      if [ "$try_mirror" = "true" ] && echo "$url" | grep -q 'github\.com'; then
        local mirror_url
        mirror_url=$(echo "$url" | sed 's|https://github\.com|https://ghproxy.com/https://github.com|')
        [ "$mirror_url" != "$url" ] && curl -fsSL --connect-timeout "$connect_bound" --max-time "$max_bound" --retry 1 $proxy_opts "$mirror_url" 2>/dev/null && return 0
      fi
    fi
    sleep $((2 ** attempt))
    attempt=$((attempt + 1))
  done
  return 1
}

# _retry MAX DESCRIPTION COMMAND
#
# The command is given a bound.
#
# The attempt was made without a bound, and a command that waits for a
# network that does not answer waits for the length of the wait of the
# network: the attempt of the installation of a server took five
# minutes on a machine behind a proxy that was never going to answer.
_retry() {
  local max="$1" desc="$2" attempt=1
  shift 2
  local bound="${RETRY_COMMAND_TIMEOUT:-120}"
  while [ $attempt -le $max ]; do
    _timeout "$bound" "$@" 2>/dev/null && return 0
    warn "$desc attempt $attempt/$max..."
    sleep $((2 ** attempt))
    attempt=$((attempt + 1))
  done
  return 1
}

MCP_CACHE="$DL_CACHE/mcp-offline"
mkdir -p "$MCP_CACHE"

# The offline bundle carries the packages of the MCP servers.
#
# The cache of the machine is used when it has the packages; the cache
# of the bundle is used when the machine has no network to fetch them
# from. The bundle wins on a machine without a network, because the
# packages there are the ones that were verified when the bundle was
# built.
#
# The place is looked for when the packages are wanted, not when this
# file is read: the bundle is unpacked later than that.
_mcp_cache_dir() {
  local bundled="$DL_CACHE/offline-bundle/bundle/cache/mcp-offline"
  if [ -d "$bundled" ]; then
    echo "$bundled"
  else
    echo "$DL_CACHE/mcp-offline"
  fi
}

# ── GNU/BSD portability wrappers (macOS support) ─────────────────────────────
# md5 of stdin: GNU md5sum or BSD md5 -q
# _latest_file PATTERN
#
# The newest file that matches the pattern, or nothing.
#
# The files are read with the shell, not with a pipeline. A pipeline
# into "head" ends the reader as soon as it has what it wants, and the
# writer is killed by SIGPIPE for it - and with "pipefail" that becomes
# the status of the whole command. So a lookup for a file that is not
# there answered with a failure that had nothing to do with the file.
_latest_file() {
  local pattern="$1"
  local candidate newest=""
  for candidate in $pattern; do
    [ -f "$candidate" ] || continue
    if [ -z "$newest" ] || [ "$candidate" -nt "$newest" ]; then
      newest="$candidate"
    fi
  done
  printf '%s' "$newest"
}

# _first_existing PATH...
#
# The first of the paths that is there, or nothing.
_first_existing() {
  local candidate
  for candidate in "$@"; do
    [ -e "$candidate" ] && { printf '%s' "$candidate"; return 0; }
  done
  printf ''
  return 0
}

_md5() {
  if command -v md5sum >/dev/null 2>&1; then
    md5sum
  else
    md5 -q
  fi
}

# sha256 of file args or stdin: GNU sha256sum or BSD shasum -a 256
# Interface-compatible with sha256sum (including -c/--quiet/--status forms).
_sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$@"
  else
    shasum -a 256 "$@"
  fi
}

# Run a command with a time limit: GNU timeout, coreutils gtimeout (macOS brew),
# or no-op fallback that just runs the command without a limit.
# _timeout SECONDS COMMAND...
#
# The command is given the seconds it may run.
#
# The command may be a function of the shell, and not a program of the
# system: the program "timeout" runs a program of the system, and it
# does not know a function of the shell — so the command was never run
# at all, and the thing that was installed said that it could not be
# installed. The installer could not put Python on a machine that is
# not root, and it said that Python could not be put there.
#
# A function is run in a shell of its own, and the program of the system
# is given the seconds as its own bound.
_timeout() {
  local _t="$1"
  shift

  # The command is a function of the shell.
  #
  # The program of the system runs a program of the system, and it does
  # not know a function of the shell — so the command was never run at
  # all, and the thing that was installed said that it could not be
  # installed.
  #
  # The function is run in the background, and the shell watches it: when
  # the seconds are over, the process of the function is ended, and the
  # shell says that the command did not finish.
  if declare -F "$1" >/dev/null 2>&1; then
    local _fn="$1"
    shift
    local _tmp_out _tmp_rc
    _tmp_out="$(mktemp "${TMPDIR:-/tmp}/opencode-timeout.XXXXXX")" || return 1

    "$_fn" "$@" >"$_tmp_out" 2>&1 &
    local _pid=$!

    (
      sleep "$_t"
      kill -TERM "$_pid" 2>/dev/null || true
    ) &
    local _watch=$!

    wait "$_pid"
    _tmp_rc=$?
    kill -TERM "$_watch" 2>/dev/null || true
    wait "$_watch" 2>/dev/null || true

    cat "$_tmp_out"
    rm -f "$_tmp_out"
    return "$_tmp_rc"
  fi

  if command -v timeout >/dev/null 2>&1; then
    timeout "$_t" "$@"
  elif command -v gtimeout >/dev/null 2>&1; then
    gtimeout "$_t" "$@"
  else
    "$@"
  fi
}

# In-place sed: GNU sed -i vs BSD sed -i ''
# BSD sed exits non-zero on --version — that is the detection signal.
_sed_i() {
  if sed --version >/dev/null 2>&1; then
    sed -i "$@"
  else
    sed -i '' "$@"
  fi
}

# File mtime (epoch): GNU stat -c %Y or BSD stat -f %m
_file_mtime() {
  if stat -c %Y "$1" >/dev/null 2>&1; then
    stat -c %Y "$1"
  else
    stat -f %m "$1"
  fi
}

# File size (bytes): GNU stat -c %s or BSD stat -f %z
_file_size() {
  if stat -c %s "$1" >/dev/null 2>&1; then
    stat -c %s "$1"
  else
    stat -f %z "$1"
  fi
}

# Canonical path resolution: GNU readlink -f, else a portable symlink loop.
_readlink_f() {
  local target="$1"
  if readlink -f "$target" >/dev/null 2>&1; then
    readlink -f "$target"
    return 0
  fi
  # BSD fallback: follow the symlink chain manually
  local dir link
  while [ -L "$target" ]; do
    dir="$(cd "$(dirname "$target")" 2>/dev/null && pwd)"
    link="$(readlink "$target")"
    case "$link" in
      /*) target="$link" ;;
      *)  target="$dir/$link" ;;
    esac
  done
  if [ -d "$target" ]; then
    (cd "$target" 2>/dev/null && pwd)
  else
    echo "$(cd "$(dirname "$target")" 2>/dev/null && pwd)/$(basename "$target")"
  fi
}

# ── Cross-platform user services: systemd --user (Linux) / launchd (macOS) ───
# LaunchAgent label for a service name.
_service_label() { echo "com.opencode.$1"; }

# Escape a string for embedding in XML text nodes.
_service_xml_escape() {
  printf '%s' "$1" | sed 's/&/\&amp;/g; s/</\&lt;/g; s/>/\&gt;/g'
}

# _service_install <name> <exec_start> [description] [KEY=VALUE ...]
# Writes a systemd user unit (Linux) or a launchd LaunchAgent (macOS),
# then enables and starts the service. Returns non-zero if no supported
# service manager is available.
_service_install() {
  local name="$1" exec_start="$2" desc="${3:-$1}"
  shift 2; [ $# -gt 0 ] && shift
  local pair
  if [ "$(uname -s)" = "Darwin" ]; then
    local uid plist_dir log_dir plist label
    uid="$(id -u)"
    label="$(_service_label "$name")"
    plist_dir="$HOME/Library/LaunchAgents"
    log_dir="$HOME/.cache/opencode-setup/logs"
    plist="$plist_dir/$label.plist"
    mkdir -p "$plist_dir" "$log_dir"
    {
      echo '<?xml version="1.0" encoding="UTF-8"?>'
      echo '<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">'
      echo '<plist version="1.0">'
      echo '<dict>'
      echo '  <key>Label</key>'
      echo "  <string>$label</string>"
      echo '  <key>ProgramArguments</key>'
      echo '  <array>'
      echo '    <string>/bin/sh</string>'
      echo '    <string>-c</string>'
      echo "    <string>exec $(_service_xml_escape "$exec_start")</string>"
      echo '  </array>'
      # The path of the machine is in the agent.
      #
      # The path of a program is the path of the session of the user,
      # and it is short: it holds the tools of the system and nothing
      # else. An agent that starts a program of this project does not
      # find the tools of this project - the same thing that was wrong
      # with the units of systemd.
      {
        echo '  <key>EnvironmentVariables</key>'
        echo '  <dict>'
        echo '    <key>PATH</key>'
        echo "    <string>$(_service_xml_escape "${SERVICE_PATH:-${CORE_PATH:+$CORE_PATH:}$PATH}")</string>"
        for pair in "$@"; do
          echo "    <key>${pair%%=*}</key>"
          echo "    <string>$(_service_xml_escape "${pair#*=}")</string>"
        done
        echo '  </dict>'
      }
      echo '  <key>RunAtLoad</key>'
      echo '  <true/>'
      echo '  <key>KeepAlive</key>'
      echo '  <true/>'
      echo '  <key>StandardOutPath</key>'
      echo "  <string>$log_dir/$name.log</string>"
      echo '  <key>StandardErrorPath</key>'
      echo "  <string>$log_dir/$name.err.log</string>"
      echo '</dict>'
      echo '</plist>'
    } > "$plist"
    # Reload if the agent was already bootstrapped (idempotent re-runs)
    launchctl bootout "gui/$uid/$label" 2>/dev/null || launchctl unload "$plist" 2>/dev/null || true
    # launchctl bootstrap (macOS 10.10+), fallback to legacy load -w
    if launchctl bootstrap "gui/$uid" "$plist" 2>/dev/null || launchctl load -w "$plist" 2>/dev/null; then
      log "Service '$name' installed (launchd agent)"
    else
      warn "Service '$name': launchctl bootstrap failed"
      return 1
    fi
  elif command -v systemctl &>/dev/null; then
    local unit_dir="$HOME/.config/systemd/user"
    mkdir -p "$unit_dir"
    {
      echo '[Unit]'
      echo "Description=$desc"
      echo 'After=network.target'
      echo 'Wants=network.target'
      echo ''
      echo '[Service]'
      # A service that starts a program and stays is "simple"; a
      # service that starts a program and leaves is "oneshot".
      if [ -n "${SERVICE_STOP_CMD:-}" ]; then
        echo 'Type=oneshot'
        echo 'RemainAfterExit=yes'
      else
        echo 'Type=simple'
      fi
      # The path of the machine is in the unit.
      #
      # The manager of the session has a short path - it does not have
      # the directories of the tools of this project in it - and a
      # service that starts with that path does not find the tools it
      # was installed for. The panel of the machine said that the
      # language servers were missing, and they were there.
      # The path of the machine is the path of the project and the path
      # of the system.
      #
      # The path of the project alone is not enough: it holds the tools
      # of this project and nothing else, and "which" and "node" are
      # not in it - so the panel of the machine said that every server
      # was missing, and they were there.
      echo "Environment=\"PATH=${SERVICE_PATH:-${CORE_PATH:+$CORE_PATH:}$PATH}\""
      for pair in "$@"; do
        echo "Environment=\"$pair\""
      done
      # The path of the home is written out.
      #
      # systemd does not expand "$HOME" in a command: it starts the
      # program named "$HOME/.opencode/bin/opencode", and there is no
      # such program - so the unit was refused and the background
      # server of OpenCode never started.
      local exec_start_path="$exec_start"
      local exec_stop_path="${SERVICE_STOP_CMD:-}"
      exec_start_path="${exec_start_path//\$HOME/$HOME}"
      [ -n "$exec_stop_path" ] && exec_stop_path="${exec_stop_path//\$HOME/$HOME}"
      echo "ExecStart=$exec_start_path"
      if [ -n "$exec_stop_path" ]; then
        echo "ExecStop=$exec_stop_path"
      else
        echo 'Restart=on-failure'
        echo 'RestartSec=5'
      fi
      echo ''
      echo '[Install]'
      echo 'WantedBy=default.target'
    } > "$unit_dir/$name.service"
    systemctl --user daemon-reload 2>/dev/null || true
    systemctl --user enable "$name.service" 2>/dev/null || true
    # The service is restarted, and not started.
    #
    # "start" leaves a running service alone: the process keeps the
    # environment it was started with, and the unit that was just
    # written - with the path of the machine in it - was never read.
    # "restart" reads the unit again and starts the service when it was
    # not running.
    if systemctl --user restart "$name.service" 2>/dev/null; then
      log "Service '$name' installed (systemd user unit)"
    else
      warn "Service '$name': systemctl restart failed"
    fi
  else
    warn "No supported service manager (systemd/launchd) — '$name' not installed"
    return 1
  fi
}

# _service_start <name> — start an installed user service
_service_start() {
  local name="$1"
  if [ "$(uname -s)" = "Darwin" ]; then
    local uid label plist
    uid="$(id -u)"
    label="$(_service_label "$name")"
    if launchctl print "gui/$uid/$label" &>/dev/null; then
      launchctl kickstart -k "gui/$uid/$label" 2>/dev/null
    else
      plist="$HOME/Library/LaunchAgents/$label.plist"
      [ -f "$plist" ] || return 1
      launchctl bootstrap "gui/$uid" "$plist" 2>/dev/null || launchctl load -w "$plist" 2>/dev/null
    fi
  else
    systemctl --user start "$name.service" 2>/dev/null
  fi
}

# _service_stop <name> — stop a user service (keeps the unit/plist on disk)
_service_stop() {
  local name="$1"
  if [ "$(uname -s)" = "Darwin" ]; then
    local uid label
    uid="$(id -u)"
    label="$(_service_label "$name")"
    launchctl bootout "gui/$uid/$label" 2>/dev/null || \
      launchctl unload "$HOME/Library/LaunchAgents/$label.plist" 2>/dev/null
  else
    systemctl --user stop "$name.service" 2>/dev/null
  fi
}

# _service_status <name> — returns 0 if the service is active/running
_service_status() {
  local name="$1"
  if [ "$(uname -s)" = "Darwin" ]; then
    launchctl print "gui/$(id -u)/$(_service_label "$name")" 2>/dev/null | grep -q 'state = running'
  else
    systemctl --user is-active --quiet "$name.service" 2>/dev/null
  fi
}

# _npm_install_global PACKAGE
#
# Installs a package globally.
#
# On a machine without a network there is nothing to fetch from, and
# the attempt to fetch it waits for a timeout that never comes: the
# installation of the plugins alone took half an hour to fail on the
# first package. The cache of the bundle is the only place a package
# can come from there.
# _opencode_install_from_release VERSION
#
# The CLI of OpenCode of the second line of the project is published as
# a release of the repository, and the registry of npm carries the
# versions of the first line only.
#
# The archive is downloaded and verified against the checksum that the
# release publishes; the work is done by the script that does it, so
# the check is one thing and not two.
_opencode_install_from_release() {
  local version="$1"
  local script="$SCRIPT_DIR/scripts/install-opencode-release.sh"
  [ -f "$script" ] || return 1
  [ -n "$version" ] || return 1
  _timeout 1200 bash "$script" "$version" >/dev/null 2>&1
}

_npm_install_global() {
  local pkg="$1"
  local cache
  cache="$(_mcp_cache_dir 2>/dev/null || echo "$MCP_CACHE")"

  if [ "${ISOLATED_CIRCUIT:-false}" = "true" ]; then
    # The bundle carries the plugins as the tree that npm builds for
    # them, and the tree is copied into place.
    #
    # Installing a package from a tarball does not work here: npm asks
    # the registry for the dependencies of the package, and the
    # registry is not there. The tree of the bundle is the tree that npm
    # would have built.
    local bundled_tree="$DL_CACHE/offline-bundle/bundle/plugins/node_modules"
    if [ -d "$bundled_tree" ]; then
      # The name of the directory in the tree is the name of the
      # package. A scoped package keeps its scope: it lives in
      # "@scope/name", not in "name".
      local package_name="${pkg%@*}"
      case "$package_name" in
        @*/*) : ;;                       # a scoped package keeps its scope
        *) package_name="${package_name##*/}" ;;
      esac
      if [ -d "$bundled_tree/$package_name" ]; then
        # The place the plugins go is the one this project uses, and it
        # is named here rather than asked of npm.
        #
        # npm was asked, and it answered with a place inside the
        # bundle: the npm of the bundle has its own prefix, and the
        # plugins were copied there - where the agent does not look.
        local prefix="${NPM_GLOBAL:-$HOME/.npm-global}/lib/node_modules"
        mkdir -p "$prefix" 2>/dev/null || true
        if cp -r "$bundled_tree/$package_name" "$prefix/" 2>/dev/null; then
          log "Plugin: $package_name (from the bundle)"
          return 0
        fi
      fi
    fi

    # The package is not in the tree of the bundle.
    #
    # Installing it from a tarball does not work here: npm asks the
    # registry for the dependencies of the package, and the registry is
    # not there. So it is not installed at all, and it is said so.
    warn "The package $pkg is not in the bundle — it is not installed on this machine."
    return 1
  fi

  # The name of the package may carry a version. "pkg@latest" is not
  # the name of a file, and the file of the package in the cache is
  # named after the package and its version: "pkg-1.2.3.tgz".
  local spec="$pkg"
  case "$spec" in
    *@*) spec="${spec%@*}" ;;
  esac

  # The bound of the installation of a package.
  #
  # The bound was three minutes for every package, and the runner of a
  # pipeline installs seven plugins: a runner with a slow answer to the
  # registry waited half an hour for plugins that the agent can live
  # without - the agent works without them, and the run of the
  # pipeline is what matters.
  local install_bound="${NPM_INSTALL_TIMEOUT:-180}"
  if [ "${CI_MODE:-false}" = "true" ]; then
    install_bound="${NPM_INSTALL_TIMEOUT_CI:-60}"
  fi

  local tarball
  tarball="$(_latest_file "$cache/${spec##*/}-"*.tgz)"
  if [ -n "$tarball" ]; then
    _timeout "$install_bound" npm install -g "$tarball" --prefer-offline 2>/dev/null && return 0
  fi

  _timeout "$install_bound" npm install -g "$pkg" --prefer-offline 2>/dev/null
}

_npm_install() {
  # The name is what the report calls the package. It is optional: a
  # package without one is reported under the name of the package
  # itself.
  #
  # It used to be required, and a call with only the package ended the
  # run on "unbound variable" - in the middle of an installation that
  # was otherwise fine.
  local pkg="$1" name="${2:-$1}" pkg_name
  pkg_name=$(echo "$pkg" | sed 's|@.*/||;s|@.*||')
  local cache
  cache="$(_mcp_cache_dir)"
  mkdir -p "$cache" 2>/dev/null || true
  # The file of the package in the cache is named after the package and
  # its version. It used to be looked for under the name "-latest", and
  # the file of that name is never there - so the cache was never used.
  # On a machine without a network the package is not installed from a
  # tarball: npm asks the registry for the dependencies of the package,
  # and the registry is not there. The install waits for a timeout that
  # never comes.
  # The bound of the installation of a package.
  #
  # The bound is two minutes for every package, and the runner of a
  # pipeline installs several of them: a runner behind a proxy that
  # does not answer stood for the sum of the bounds, and the packages
  # it waited for were never going to arrive.
  local bound="${NPM_INSTALL_TIMEOUT:-120}"
  if [ "${CI_MODE:-false}" = "true" ]; then
    bound="${NPM_INSTALL_TIMEOUT_CI:-45}"
  fi

  local tgz
  tgz="$(_latest_file "$cache/${pkg_name}-"*.tgz)"
  if [ -n "$tgz" ] && [ "${ISOLATED_CIRCUIT:-false}" != "true" ]; then
    _timeout "$bound" npm install -g "$tgz" --prefer-offline 2>/dev/null && {
      log "MCP: $name (cached)"
      return 0
    }
  fi
  # On a machine without a network there is nothing to fetch from.
  #
  # The attempt was made anyway, and every attempt waits for a timeout
  # that never comes: on a machine with no network the install of the
  # MCP servers took half an hour to fail on the first package.
  #
  # The cache is the only place a package can come from there, so only
  # the cache is used.
  if [ "${ISOLATED_CIRCUIT:-false}" = "true" ]; then
    warn "MCP: $name is not in the bundle — the machine has no network to fetch it from."
    return 1
  fi

  if _timeout "$bound" npm pack "$pkg@latest" --pack-destination "$cache" 2>/dev/null; then
    local downloaded
    downloaded="$(_latest_file "$cache/${pkg_name}-"*.tgz)"
    [ -n "$downloaded" ] && _timeout "$bound" npm install -g "$downloaded" --prefer-offline 2>/dev/null && {
      log "MCP: $name (npm pack)"
      return 0
    }
  fi
  _timeout "$bound" npm install -g "${pkg}@latest" --prefer-offline 2>/dev/null && {
    log "MCP: $name (npm)"
    return 0
  }
  command -v bun &>/dev/null && _timeout 120 bun install -g "${pkg}@latest" --prefer-offline 2>/dev/null && {
    log "MCP: $name (bun)"
    return 0
  }
  warn "MCP FAILED: $name"
  return 1
}

# Whether the escalation is needed at all.
#
# A machine that is already root does not need sudo - and a sudo that is
# not installed failed the run over a package or a service that was
# wanted, not needed. This is the case in every container and in every
# CI runner.
_SUDO_CMD=""
if [ "$(id -u)" != "0" ]; then
  _SUDO_CMD="sudo"
fi

# _sudo_run COMMAND
#
# Runs a command with the escalation that this machine needs.
#
# It is the way to write a command that needs the root rights on some
# machines and not on others. A direct "sudo" in the code asks for the
# escalation even where there is none to ask for.
_sudo_run() {
  $_SUDO_CMD "$@"
}

# _sudo_shell SCRIPT
#
# The same, for a script that is read on the standard input.
_sudo_shell() {
  if [ -n "$_SUDO_CMD" ]; then
    sudo -S "$@" 2>/dev/null <<< "${SUDO_PASS:-}"
  else
    "$@"
  fi
}

_sudo() {
  # A machine that is already root runs the command as it is.
  if [ "$(id -u)" = "0" ]; then
    "$@"
    return $?
  fi
  local sudo_err
  sudo_err=$(mktemp /tmp/opencode-sudo-err.XXXXXX)
  if [ -n "${SUDO_PASS:-}" ]; then
    sudo -S "$@" 2>"$sudo_err" <<< "$SUDO_PASS" || { warn "sudo failed: $(head -1 "$sudo_err")"; rm -f "$sudo_err"; return 1; }
  else
    _sudo_run "$@" 2>"$sudo_err" || { warn "sudo failed: $(head -1 "$sudo_err")"; rm -f "$sudo_err"; return 1; }
  fi
  rm -f "$sudo_err"
}

# Download a file and optionally verify its SHA256 checksum.
# Usage: _download_verify <url> <dest_path> [sha256_checksum]
#   - Downloads via _curl (retries, cache, mirror fallback)
#   - If sha256 provided: verifies and fails on mismatch, cleans up tmp
#   - If sha256 omitted: warns "unverified download" but continues (backward compat)
#   - Atomic: downloads to .tmp, then mv to dest on success
#   - Sets executable bit on dest after successful download
# Used by: 29-mise.sh, 28-devbox.sh, 16-llm.sh, 14-shokunin.sh, 04-zsh.sh
_download_verify() {
  local url="$1" dest="$2" sha256="${3:-}"
  local tmp="${dest}.tmp"

  _curl "$url" "$tmp" || { warn "Download failed: $url"; rm -f "$tmp"; return 1; }

  if [ -n "$sha256" ]; then
    local actual_sha
    actual_sha=$(_sha256 "$tmp" | awk '{print $1}')
    if [ "$actual_sha" = "$sha256" ]; then
      log "SHA256 verified: $dest"
    else
      err "SHA256 mismatch for $url — expected $sha256, got $actual_sha"
      rm -f "$tmp"
      return 1
    fi
  else
    warn "Unverified download (no SHA256): $url → $dest"
  fi

  mv "$tmp" "$dest" && chmod +x "$dest" 2>/dev/null || true
  return 0
}

# ── WAL atomic append (flock-based) ───────────────────────────────────────────
# Usage: _wal_locked_append <file> <json_line>
# Acquires exclusive lock via flock (util-linux) with mkdir-fallback.
# Creates parent directory. Bash 3.2-compatible (no exec {fd}>).
# Returns 1 on missing file, 0 otherwise.
_wal_locked_append() {
  local file="$1" line="${2:-}"
  [ -z "$file" ] && { warn "_wal_locked_append: missing file argument"; return 1; }
  [ -z "$line" ] && return 0  # empty content is no-op

  mkdir -p "$(dirname "$file")" 2>/dev/null || true
  local lockfile="${file}.lock"

  # Primary: flock with explicit fd 9 (bash 3.2 safe, fd 9 chosen as unlikely collision)
  if command -v flock &>/dev/null; then
    (
      exec 9>>"$lockfile"
      if flock -w 5 -x 9 2>/dev/null; then
        printf '%s\n' "$line" >> "$file"
        exec 9>&-
        exit 0
      fi
      exec 9>&-
      exit 1
    ) && return 0
    warn "_wal_locked_append: flock timeout on $file, trying mkdir fallback"
  fi

  # Fallback: mkdir-based advisory lock (10 attempts × 0.1s = 1s total)
  local lockdir="${lockfile}.d" attempt=1 max=10
  while [ $attempt -le $max ]; do
    if mkdir "$lockdir" 2>/dev/null; then
      printf '%s\n' "$line" >> "$file"
      rmdir "$lockdir" 2>/dev/null
      return 0
    fi
    sleep 0.1
    attempt=$((attempt + 1))
  done

  # Last resort: plain append with warning (better than losing data)
  warn "_wal_locked_append: mkdir lock timeout after ${max}s — appending unlocked to $file"
  printf '%s\n' "$line" >> "$file"
  return 0
}

# ── Safe rm with critical-path guard ──────────────────────────────────────────
# Usage: _safe_rm <path...>
# Blocks deletion of: /, $HOME, $HOME/.cache, $HOME/.cache/opencode + subpaths.
# Allows all other paths (mktemp dirs, /tmp, /usr/local, build/, dist/, etc.).
# Logs blocked attempts to WAL if _wal_agent_log is available.
# Returns 1 if any path is blocked (does not delete anything if blocked).
_safe_rm() {
  local cache_opencode="${HOME}/.cache/opencode"
  local p real_p blocked msg

  for p in "$@"; do
    [ -z "$p" ] && { warn "_safe_rm: empty path argument, skipping"; continue; }
    blocked=0 msg=""

    # Resolve to absolute path (best-effort)
    if command -v realpath &>/dev/null; then
      real_p=$(realpath -m "$p" 2>/dev/null || echo "$p")
    else
      case "$p" in
        /*) real_p="$p" ;;
        *)  real_p="$(cd "$(dirname "$p")" 2>/dev/null && pwd)/$(basename "$p")" ;;
      esac
    fi

    # Guard: critical paths
    case "$real_p" in
      "/")                    blocked=1; msg="root filesystem" ;;
      "$HOME")                blocked=1; msg="HOME directory" ;;
      "${HOME}/.cache")       blocked=1; msg="$HOME/.cache" ;;
      "$cache_opencode")      blocked=1; msg="$HOME/.cache/opencode" ;;
      "${cache_opencode}/"*)  blocked=1; msg="under $HOME/.cache/opencode" ;;
    esac

    if [ "$blocked" = "1" ]; then
      warn "_safe_rm: REFUSED to delete $p ($msg)"
      command -v _wal_agent_log &>/dev/null && \
        _wal_agent_log "safe_rm" "blocked: $p ($msg)" "protected path" "1.0" "S1"
      return 1
    fi
  done

  # All paths passed guard — safe to delete
  rm -rf -- "$@"
}

# ── Canonical ERR-trap handler ────────────────────────────────────────────────
# Usage: trap '_trap_cleanup "NN-module"' ERR
# Saves exit code, reports module:line, logs to WAL, cleans _CLEANUP_FILES[].
# Configurable via _SETUP_ERROR_STRICT env:
#   0 (default) = warn + continue (return 0; does NOT swallow set -e on bash<4.4)
#   1           = exit with saved exit code
# Bash 3.2-compatible.
_trap_cleanup() {
  local code=$?   # MUST be first — capture before any command resets $?
  local module="${1:-unknown}"
  local lineno="${BASH_LINENO[0]:-?}"

  # Log to agent WAL if available
  if command -v _wal_agent_log &>/dev/null; then
    _wal_agent_log "error" "${module}:${lineno} exit ${code}" "ERR trap fired" "0.9" "S2"
  fi

  # Clean registered temp files
  local f
  for f in "${_CLEANUP_FILES[@]:-}"; do
    [ -n "$f" ] && [ -e "$f" ] && rm -rf "$f" 2>/dev/null
  done

  # Error strategy
  local strict="${_SETUP_ERROR_STRICT:-0}"
  if [ "$strict" = "1" ]; then
    warn "${module}:${lineno} FATAL (exit ${code}, _SETUP_ERROR_STRICT=${strict})"
    exit "$code"
  fi

  warn "${module}:${lineno} error (exit ${code}) — continuing"
  return 0
}
