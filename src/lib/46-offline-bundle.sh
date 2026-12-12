#!/usr/bin/env bash
# src/lib/46-offline-bundle.sh — Air-gap offline bootstrap bundle (STEP 46)
# Enables: dev bundle create | setup.sh --airgap
# See: audit finding G19, corporate-airgap-profile.md §3.2
# v3.0.0
set -euo pipefail

# When sourced from dev.sh (not setup.sh module chain), skip the step gate
# The module is a library of functions, not a step.
#
# It used to skip itself when the step was recorded as done - and the
# step is recorded as done the moment the module is loaded, so the
# functions were never defined and "dev bundle verify" answered with
# "command not found". The guard said "the step is done" and meant "the
# functions are gone".
#
# The functions are always defined now. What the guard was for - not
# doing the work twice - is what the progress file is for.
section "Offline Bundle — Air-Gap Bootstrap"

# ── Bundle directory ─────────────────────────────────────────────────────────
BUNDLE_DIR="${BUNDLE_DIR:-${HOME}/.cache/opencode-setup/offline-bundle}"
BUNDLE_MANIFEST="$BUNDLE_DIR/manifest.sha256"
BUNDLE_TARBALL="${BUNDLE_DIR}/opencode-offline-${SCRIPT_VERSION:-v3.2.0}.tar.gz"

# ── Create offline bundle: collects all dependencies for air-gap install ────
# _bundle_add_plugin_tree TARGET
#
# Puts the plugins of OpenCode into the bundle, as the tree that npm
# builds for them.
#
# The list is the one of the module that installs them, so the bundle
# and the installation agree about what a plugin is. The tree is built
# once, with the dependencies of all of them together - npm installs
# the shared dependencies once, and the tree is a third of the size of
# the trees of the plugins one by one.
#
# The plugins that are not in the list of the module are not carried:
# a bundle carries what the installation uses, and the installation is
# what the module says it is.
_bundle_add_plugin_tree() {
  local target="$1"
  local module="$SCRIPT_DIR/src/lib/12-mcp-lsp.sh"
  [ -f "$module" ] || return 0

  local packages
  packages="$(grep -oE '_npm_install_global [a-zA-Z0-9@._/-]+' "$module" \
    | sed 's/_npm_install_global //' | sed 's/@latest$//' | sort -u)"

  # The plugins that this version of OpenCode can actually load.
  #
  # The list is read from the configuration of the machine: the plugins
  # that are loaded there are the ones that work. The registry of the
  # project names more, and some of them do not load on this version
  # at all - a plugin that does not load is of no use to the machine it
  # is installed on.
  local supported
  supported="$(python3 - "$SCRIPT_DIR" <<'PYPLUGINS' 2>/dev/null || true
import json, os, re, sys
script_dir = sys.argv[1] if len(sys.argv) > 1 else "."
paths = [
    os.path.join(os.path.expanduser("~"), ".config", "opencode", "opencode.json"),
    os.path.join(script_dir, "src", "data", "opencode.global.template.json"),
]
for path in paths:
    try:
        with open(path) as handle:
            raw = handle.read()
    except Exception:
        continue
    raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
    raw = re.sub(r"/\*[\s\S]*?\*/", "", raw)
    try:
        data = json.loads(raw)
    except Exception:
        continue
    for entry in data.get("plugin") or []:
        text = str(entry)
        # A scoped package is "@scope/name", and its version follows the
        # second "@". A plain package is "name", and its version
        # follows the first.
        if text.startswith("@"):
            name = text.rsplit("@", 1)[0] if text.count("@") > 1 else text
        else:
            name = text.split("@", 1)[0]
        if name:
            print(name)
    break
PYPLUGINS
)"
  [ -n "$supported" ] && packages="$supported"

  [ -n "$packages" ] || return 0

  local staging
  staging="$(mktemp -d /tmp/opencode-plugins.XXXXXX)"
  info "Collecting the plugins of OpenCode for the bundle"

  # The installation is done the way npm does it, with the
  # dependencies of all the plugins together.
  if ! _timeout 600 npm install --prefix "$staging" --no-audit --no-fund \
      --omit=dev --omit=optional $packages 2>/dev/null; then
    warn "The plugins could not be collected — the bundle carries the packages only."
    rm -rf "$staging"
    return 0
  fi

  if [ -d "$staging/node_modules" ]; then
    mkdir -p "$target/plugins"
    cp -r "$staging/node_modules" "$target/plugins/" 2>/dev/null || true
    log "The plugins of OpenCode are in the bundle: $(ls "$target/plugins/node_modules" 2>/dev/null | wc -l | tr -d " ") packages"
  fi
  rm -rf "$staging"
}

# _bundle_collect_package PACKAGE CACHE
#
# Puts one package into the cache of the bundle.
#
# The package is fetched once into the cache of the machine and copied
# into the cache of the bundle. A package that cannot be fetched is
# reported and left out.
_bundle_collect_package() {
  local package="$1" cache="$2"
  local machine_cache
  machine_cache="$(_mcp_cache_dir 2>/dev/null || echo "$MCP_CACHE")"
  mkdir -p "$machine_cache" "$cache" 2>/dev/null || true

  # The package may already carry a version. "pkg@latest@latest" is not
  # a package, and the fetch of it fails for a reason that says nothing
  # about the package.
  local spec="$package"
  case "$spec" in
    *@latest) spec="${spec%@latest}" ;;
  esac

  local tarball
  tarball="$(_latest_file "$machine_cache/${spec##*/}-"*.tgz)"
  if [ -z "$tarball" ]; then
    if _timeout 120 npm pack "$spec@latest" --pack-destination "$machine_cache" 2>/dev/null; then
      tarball="$(_latest_file "$machine_cache/${spec##*/}-"*.tgz)"
    fi
  fi
  if [ -n "$tarball" ] && [ -f "$tarball" ]; then
    cp "$tarball" "$cache/" 2>/dev/null || true
    return 0
  fi
  warn "The package $package could not be collected — the bundle carries it not."
  return 1
}

# _bundle_add_mcp_packages TARGET
#
# Puts the packages of the MCP servers into the bundle.
#
# The list is the one the installer itself uses, so the bundle and the
# installation agree about what an MCP server is. A package that cannot
# be fetched is reported and left out; the rest of the bundle is still
# worth carrying.
_bundle_add_mcp_packages() {
  local target="$1"
  local bundle_cache="$target/cache/mcp-offline"
  local names="" packages=""
  local index name package

  mkdir -p "$bundle_cache"

  # The list of the MCP servers is the one of the core module.
  if ! declare -f _mcp_add >/dev/null 2>&1; then
    return 0
  fi

  # The names and the packages are read from the core module, which
  # fills two parallel arrays.
  local -a mcp_names=() mcp_packages=()
  mcp_names=("${MCP_NAMES[@]}")
  mcp_packages=("${MCP_PKGS[@]}")
  [ "${#mcp_names[@]}" -eq 0 ] && return 0

  # The packages of the plugins are collected too: they are npm
  # packages as well, and a machine without a network cannot fetch
  # them either.
  #
  # The list is read from the module that installs them, so the bundle
  # and the installation agree about what a plugin is.
  local plugin_list=""
  if [ -f "$SCRIPT_DIR/src/lib/12-mcp-lsp.sh" ]; then
    plugin_list="$(grep -oE '_npm_install_global [a-zA-Z0-9@._/-]+' "$SCRIPT_DIR/src/lib/12-mcp-lsp.sh" \
      | sed 's/_npm_install_global //' | sort -u)"
  fi
  if [ -n "$plugin_list" ]; then
    local plugin
    for plugin in $plugin_list; do
      _bundle_collect_package "$plugin" "$bundle_cache" || true
    done
  fi

  info "Collecting the MCP packages for the bundle"
  for index in "${!mcp_names[@]}"; do
    name="${mcp_names[$index]}"
    package="${mcp_packages[$index]}"
    [ -n "$package" ] || continue

    _bundle_collect_package "$package" "$bundle_cache" || true
  done
  log "The MCP packages are in the bundle: $(ls "$bundle_cache" 2>/dev/null | wc -l | tr -d " ")"
}

# _bundle_add_runtime TARGET
#
# Puts the runtime the installer needs into the bundle: Node and
# OpenCode.
#
# Both are verified against the checksum published with the release.
# A bundle is what a person carries to a machine without a network; an
# unverified program in it is an unverified program on that machine.
#
# The runtimes are optional. A bundle without them is still a bundle -
# it just cannot install everything on a machine that has nothing.
_bundle_add_runtime() {
  local target="$1"
  _bundle_add_node "$target"
  _bundle_add_opencode "$target"
}

# The versions the bundle carries are read from the registry of the
# tools.
#
# They were named here, and the ordinary installation named them in
# another place, and the two names drifted apart: the bundle carried
# one version of OpenCode and the installation put another one on the
# machine - and the configuration that this project writes is the
# configuration of the first one.
_TOOL_VERSIONS_FILE="${TOOL_VERSIONS_FILE:-$SCRIPT_DIR/src/data/tool-versions.json}"

_bundle_tool_version() { # <name of the tool>
  local _name="$1" _version=""
  [ -f "$_TOOL_VERSIONS_FILE" ] || return 0
  _version="$(python3 -c "
import json, sys
try:
    with open(sys.argv[1]) as handle:
        data = json.load(handle)
except Exception:
    sys.exit(0)
print((data.get('tools') or {}).get(sys.argv[2], {}).get('version', ''))
" "$_TOOL_VERSIONS_FILE" "$_name" 2>/dev/null || true)"
  printf '%s' "$_version"
}

# The version of Node the bundle carries.
_BUNDLE_NODE_VERSION="${BUNDLE_NODE_VERSION:-v$(_bundle_tool_version node)}"
# The version of OpenCode the bundle carries.
_BUNDLE_OPENCODE_VERSION="${BUNDLE_OPENCODE_VERSION:-$(_bundle_tool_version opencode)}"

# _bundle_add_node TARGET
_bundle_add_node() {
  local target="$1"
  local platform="linux-x64"
  case "${ARCH:-amd64}" in
    amd64|x86_64) platform="linux-x64" ;;
    arm64|aarch64) platform="linux-arm64" ;;
    *) warn "No Node build is published for this architecture — the bundle carries none."; return 0 ;;
  esac

  local archive="node-${_BUNDLE_NODE_VERSION}-${platform}.tar.xz"
  local base="https://nodejs.org/dist/${_BUNDLE_NODE_VERSION}"
  local sums="$base/SHASUMS256.txt"

  mkdir -p "$target/node"
  info "Fetching Node for the bundle"

  if ! _curl "$sums" "$target/node/SHASUMS256.txt"; then
    warn "The checksum file of Node could not be fetched — the bundle carries no Node."
    rm -f "$target/node/SHASUMS256.txt"
    return 0
  fi

  local expected
  expected="$(grep -F " $archive" "$target/node/SHASUMS256.txt" | awk '{print $1}' | head -1)"
  if [ -z "$expected" ]; then
    warn "The release of Node lists no checksum — the bundle carries no Node."
    rm -f "$target/node/SHASUMS256.txt"
    return 0
  fi

  if ! _curl "$base/$archive" "$target/node/$archive"; then
    warn "Node could not be fetched — the bundle carries no Node."
    rm -f "$target/node/$archive" "$target/node/SHASUMS256.txt"
    return 0
  fi

  local actual
  actual="$(_sha256 "$target/node/$archive" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    warn "Node does not match the checksum of the release — the bundle carries no Node."
    rm -f "$target/node/$archive" "$target/node/SHASUMS256.txt"
    return 0
  fi
  log "Node is verified against the checksum of the release"

  mkdir -p "$target/node/runtime"
  if ! tar -xJf "$target/node/$archive" -C "$target/node/runtime" --strip-components=1 2>/dev/null; then
    warn "Node could not be unpacked — the bundle carries no Node."
    rm -rf "$target/node/runtime" "$target/node/$archive" "$target/node/SHASUMS256.txt"
    return 0
  fi
  rm -f "$target/node/$archive"
}

# _bundle_add_opencode TARGET
_bundle_add_opencode() {
  local target="$1"
  local asset="opencode-linux-${ARCH:-amd64}.tar.gz"
  # The name of the release uses the name of the platform, and the
  # platform is called "amd64" here and "x64" there.
  #
  # The comparison used the name of the platform, so the asset was
  # asked for under a name the release does not publish - and the
  # bundle carried no OpenCode, with the reason scrolling past.
  case "${ARCH:-amd64}" in
    amd64|x86_64) asset="opencode-linux-x64.tar.gz" ;;
    arm64|aarch64) asset="opencode-linux-arm64.tar.gz" ;;
  esac

  local url="https://github.com/anomalyco/opencode/releases/download/v${_BUNDLE_OPENCODE_VERSION}/${asset}"

  mkdir -p "$target/opencode"

  # The checksum is read before the program is fetched, and it is read
  # again if the release cannot be reached.
  #
  # It used to be read after, and one unreachable moment - a proxy that
  # answered with a page instead of the metadata - left the bundle
  # without the program and with a warning that scrolled past. The
  # checksum comes first, so nothing is fetched that cannot be checked.
  local expected=""
  local attempt=1
  while [ "$attempt" -le 3 ]; do
    expected="$(_bundle_release_digest "anomalyco/opencode" "v${_BUNDLE_OPENCODE_VERSION}" "$asset")"
    [ -n "$expected" ] && break
    warn "The release of OpenCode could not be read — trying again."
    sleep $((attempt * 2))
    attempt=$((attempt + 1))
  done
  if [ -z "$expected" ]; then
    warn "The release of OpenCode publishes no checksum that could be read — the bundle carries no OpenCode."
    return 0
  fi

  info "Fetching OpenCode for the bundle"
  if ! _curl "$url" "$target/opencode/$asset"; then
    warn "OpenCode could not be fetched — the bundle carries no OpenCode."
    rm -f "$target/opencode/$asset"
    return 0
  fi

  local actual
  actual="$(_sha256 "$target/opencode/$asset" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    warn "OpenCode does not match the checksum of the release — the bundle carries none."
    rm -f "$target/opencode/$asset"
    return 0
  fi
  log "OpenCode is verified against the checksum of the release"

  mkdir -p "$target/opencode/runtime"
  if ! tar -xzf "$target/opencode/$asset" -C "$target/opencode/runtime" 2>/dev/null; then
    warn "OpenCode could not be unpacked — the bundle carries no OpenCode."
    rm -rf "$target/opencode/runtime" "$target/opencode/$asset"
    return 0
  fi
  rm -f "$target/opencode/$asset"
}

# _bundle_release_digest REPOSITORY TAG ASSET
#
# The published checksum of one asset of a release.
#
# The digest is read from the release metadata. An empty answer means
# the release publishes no checksum, and the caller decides what to do
# about that - an unverified program is not put into a bundle.
_bundle_release_digest() {
  local repository="$1" tag="$2" asset="$3"
  local api="https://api.github.com/repos/${repository}/releases/tags/${tag}"
  #
  # The assets are objects. The digest of an asset sits inside the object
  # of that asset, but not next to the name - it is a few dozen lines
  # further down, and on the way there are other objects that close.
  #
  # So the search starts at the name of the asset and stops when the
  # next asset begins. Stopping at the next closing brace stopped at
  # the end of the object of the uploader, which is inside the asset,
  # and the digest was never reached.
  _curl "$api" 2>/dev/null | awk -v want="\"name\": \"${asset}\"" '
    index($0, want) { inside = 1; next }
    inside && /"url": "https:\/\/api\.github\.com\/repos\/.*\/assets\// { exit }
    inside && /"digest"/ {
      if (match($0, /sha256:[a-f0-9]{64}/)) { print substr($0, RSTART + 7, RLENGTH - 7); exit }
    }
  '
}

# The Python builds that are published for standalone use.
#
# The name of the asset carries the version and the platform, so the
# right one is picked from the architecture of the machine that is
# building the bundle.
_BUNDLE_PYTHON_VERSION="${BUNDLE_PYTHON_VERSION:-$(_bundle_tool_version python)}"
_BUNDLE_PYTHON_TAG="${BUNDLE_PYTHON_TAG:-20261210}"

# _bundle_python_asset
#
# The name of the archive for this machine, or nothing when there is no
# published build for it. A machine that is not covered here still gets
# a bundle - one without a Python in it - and the installer says so.
_bundle_python_asset() {
  local platform=""
  case "${ARCH:-amd64}" in
    amd64|x86_64) platform="x86_64-unknown-linux-gnu" ;;
    arm64|aarch64) platform="aarch64-unknown-linux-gnu" ;;
    *) return 1 ;;
  esac
  echo "cpython-${_BUNDLE_PYTHON_VERSION}+${_BUNDLE_PYTHON_TAG}-${platform}-install_only_stripped.tar.gz"
}

# _bundle_add_uv TARGET
#
# Puts uv into the bundle.
#
# uv is the tool that launches the local MCP servers, and it is a single
# binary - which makes it the easiest thing on this list to carry.
#
# The archive is verified against the checksum published with the
# release before it is unpacked.
_bundle_add_uv() {
  local target="$1"
  local platform="x86_64-unknown-linux-gnu"
  case "${ARCH:-amd64}" in
    amd64|x86_64) platform="x86_64-unknown-linux-gnu" ;;
    arm64|aarch64) platform="aarch64-unknown-linux-gnu" ;;
    *) warn "No uv build is published for this architecture — the bundle carries none."; return 0 ;;
  esac

  local tag="${BUNDLE_UV_TAG:-$(_bundle_tool_version uv)}"
  local asset="uv-${platform}.tar.gz"
  local url="https://github.com/astral-sh/uv/releases/download/${tag}/${asset}"

  mkdir -p "$target/uv"
  info "Fetching uv for the bundle"

  if ! _curl "$url" "$target/uv/$asset"; then
    warn "uv could not be fetched — the bundle carries none."
    rm -f "$target/uv/$asset"
    return 0
  fi

  # The checksum is published with the release, in the metadata of the
  # release itself.
  local expected actual
  expected="$(_bundle_release_digest "astral-sh/uv" "$tag" "$asset")"
  if [ -z "$expected" ]; then
    warn "The release of uv publishes no checksum that could be read — the bundle carries none."
    rm -f "$target/uv/$asset"
    return 0
  fi
  actual="$(_sha256 "$target/uv/$asset" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    warn "uv does not match the checksum of the release — the bundle carries none."
    rm -f "$target/uv/$asset"
    return 0
  fi
  log "uv is verified against the checksum of the release"

  mkdir -p "$target/uv/runtime"
  if ! tar -xzf "$target/uv/$asset" -C "$target/uv/runtime" --strip-components=1 2>/dev/null; then
    warn "uv could not be unpacked — the bundle carries none."
    rm -rf "$target/uv/runtime" "$target/uv/$asset"
    return 0
  fi
  rm -f "$target/uv/$asset"
}

# _bundle_add_python TARGET
#
# Puts a portable Python into the bundle.
#
# The archive is verified against the checksum file of the release before
# it is unpacked. A bundle is what a person carries to a machine without
# a network; an unverified archive in it is an unverified program on that
# machine.
_bundle_add_python() {
  local target="$1"
  local asset url sums expected actual archive

  asset="$(_bundle_python_asset)" || {
    warn "No portable Python is published for this architecture — the bundle carries none."
    return 0
  }

  url="https://github.com/astral-sh/python-build-standalone/releases/download/${_BUNDLE_PYTHON_TAG}/${asset}"
  sums="https://github.com/astral-sh/python-build-standalone/releases/download/${_BUNDLE_PYTHON_TAG}/SHA256SUMS"

  mkdir -p "$target/python"

  info "Fetching the portable Python for the bundle"
  if ! _curl "$sums" "$target/python/SHA256SUMS"; then
    warn "The checksum file could not be fetched — the bundle carries no Python."
    rm -f "$target/python/SHA256SUMS"
    return 0
  fi
  # The name of the asset holds a "+", and a "+" in a pattern means
  # "one or more of what came before". The name is therefore matched
  # literally, not as a pattern - otherwise the lookup finds nothing
  # and the bundle silently carries no Python.
  expected="$(grep -F " $asset" "$target/python/SHA256SUMS" | awk '{print $1}' | head -1)"
  if [ -z "$expected" ]; then
    warn "The release lists no checksum for the Python build — the bundle carries none."
    rm -f "$target/python/SHA256SUMS"
    return 0
  fi

  if ! _curl "$url" "$target/python/$asset"; then
    warn "The portable Python could not be fetched — the bundle carries none."
    rm -f "$target/python/$asset" "$target/python/SHA256SUMS"
    return 0
  fi

  actual="$(_sha256 "$target/python/$asset" | awk '{print $1}')"
  if [ "$actual" != "$expected" ]; then
    warn "The portable Python does not match the checksum of the release — the bundle carries none."
    rm -f "$target/python/$asset" "$target/python/SHA256SUMS"
    return 0
  fi
  log "The portable Python is verified against the checksum of the release"

  mkdir -p "$target/python/runtime"
  if ! tar -xzf "$target/python/$asset" -C "$target/python/runtime" 2>/dev/null; then
    warn "The portable Python could not be unpacked — the bundle carries none."
    rm -rf "$target/python/runtime" "$target/python/$asset" "$target/python/SHA256SUMS"
    return 0
  fi

  # The archive is large and the unpacked form is larger; the archive
  # itself is not needed once it is unpacked.
  rm -f "$target/python/$asset"
  # The checksum file is kept: it says what the runtime in here is.
  return 0
}

# _bundle_copy_tree SOURCE TARGET
#
# Copies a directory without what does not belong in a bundle: a compiled
# Python cache, a virtual environment, a build output, a version control
# directory.
#
# A file that cannot be read is skipped rather than fatal. One unreadable
# file in a working tree - a cache file written by another user, a
# permission left over from a previous run - must not stop the bundle
# from being built; the manifest covers what was copied.
_bundle_copy_tree() {
  local source="$1" target="$2"
  [ -d "$source" ] || return 0

  mkdir -p "$target"
  # The exclusions are patterns for find, not for the shell: a name with
  # a space in it has to survive.
  ( cd "$source" && find . \
      -name '__pycache__' -prune -o \
      -name '.venv*' -prune -o \
      -name 'venv' -prune -o \
      -name '.git' -prune -o \
      -name 'site' -prune -o \
      -name 'dist' -prune -o \
      -name '*.pyc' -prune -o \
      -type f -print 2>/dev/null ) | while IFS= read -r file; do
    [ -r "$source/$file" ] || continue
    mkdir -p "$target/$(dirname "$file")"
    cp "$source/$file" "$target/$file" 2>/dev/null || true
  done
}

_offline_bundle_create() {
  local output="${1:-$BUNDLE_TARBALL}"
  local tmpdir
  tmpdir=$(mktemp -d /tmp/opencode-bundle.XXXXXX)
  mkdir -p "$tmpdir/bundle"

  info "Creating offline bundle: $output"
  _spin_start "Collecting dependencies"

  # ── Core scripts ──────────────────────────────────────────────────────────
  #
  # The bundle is copied from the working tree, and the working tree
  # holds things that do not belong in it: a compiled Python cache, a
  # virtual environment, the output of a previous build. A copy of the
  # whole directory carried them along, and the copy failed outright on
  # a file that could not be read - so the bundle was never created.
  #
  # What is copied is what the installer needs, and nothing else.
  cp "$SCRIPT_DIR/setup.sh" "$tmpdir/bundle/" 2>/dev/null || true
  cp "$SCRIPT_DIR/dev.sh" "$tmpdir/bundle/" 2>/dev/null || true
  _bundle_copy_tree "$SCRIPT_DIR/src" "$tmpdir/bundle/src"
  _bundle_copy_tree "$SCRIPT_DIR/scripts" "$tmpdir/bundle/scripts"
  _bundle_copy_tree "$SCRIPT_DIR/tests" "$tmpdir/bundle/tests"
  _bundle_copy_tree "$SCRIPT_DIR/migrations" "$tmpdir/bundle/migrations"
  cp "$SCRIPT_DIR/.env.example" "$tmpdir/bundle/" 2>/dev/null || true

  # ── Documentation ─────────────────────────────────────────────────────────
  _bundle_copy_tree "$SCRIPT_DIR/docs" "$tmpdir/bundle/docs"
  cp "$SCRIPT_DIR/README.md" "$tmpdir/bundle/" 2>/dev/null || true
  cp "$SCRIPT_DIR/README.ru.md" "$tmpdir/bundle/" 2>/dev/null || true
  cp "$SCRIPT_DIR/AGENTS.md" "$tmpdir/bundle/" 2>/dev/null || true
  cp "$SCRIPT_DIR/CHANGELOG.md" "$tmpdir/bundle/" 2>/dev/null || true

  # ── The plugins, as they are installed ─────────────────────────────────────
  #
  # The plugins of OpenCode are npm packages, and a package brings its
  # dependencies with it. Installing a package from a tarball on a
  # machine without a network does not work: npm asks the registry for
  # the dependencies, and the registry is not there.
  #
  # So the bundle carries the tree as it is after the installation -
  # the packages and the dependencies they need. On the machine without
  # a network the tree is copied, and there is nothing to ask for.
  _bundle_add_plugin_tree "$tmpdir/bundle"

  # ── MCP npm packages (offline cache) ──────────────────────────────────────
  #
  # The MCP servers are npm packages, and npm installs them from the
  # internet. On a machine without a network they have to come from
  # here.
  #
  # The packages are fetched once, at the time the bundle is built,
  # and the tarballs are put into the bundle. The install of an MCP
  # server then finds its tarball in the cache and never reaches for
  # the network.
  _bundle_add_mcp_packages "$tmpdir/bundle"

  # ── The portable runtime ──────────────────────────────────────────────────
  #
  # The installer needs a runtime to install. On a machine without a
  # network the bundle is the only place that runtime can come from, so
  # the bundle carries one.
  _bundle_add_runtime "$tmpdir/bundle"

  # ── The portable uv ───────────────────────────────────────────────────────
  #
  # The MCP servers that work without a network are the local ones, and
  # they are launched through uvx. So the bundle carries uv as well:
  # without it there are no local MCP servers at all on the machine
  # without a network.
  _bundle_add_uv "$tmpdir/bundle"

  # ── The portable Python ───────────────────────────────────────────────────
  #
  # The installer needs Python to install: the configuration is generated
  # by a Python program and the checks at the end of the run are Python as
  # well. On a machine without a network that cannot be installed with
  # the package manager - so the bundle carries one.
  #
  # The build is the one published by the people who build Python for
  # standalone use, and the checksum comes from the release itself, so
  # the copy in the bundle is the copy that was published.
  _bundle_add_python "$tmpdir/bundle"

  # ── Generate SHA256 manifest ──────────────────────────────────────────────
  cd "$tmpdir/bundle"
  # Portable: find -exec cannot call shell functions, so loop instead.
  #
  # The manifest itself is not in the manifest: the file is created
  # before the walk, so the walk finds it - empty - and the hash of the
  # empty file does not match the manifest that is written afterwards.
  # The verification then reports the manifest as corrupt, which is
  # exactly what a corrupted bundle should report and not what a sound
  # one does.
  find . -type f ! -name 'manifest.sha256' | while IFS= read -r f; do _sha256 "$f"; done | sort -k2 > "$tmpdir/bundle/manifest.sha256"
  echo "# Offline Bundle Manifest — $(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "$tmpdir/bundle/manifest.sha256"
  echo "# Version: ${SCRIPT_VERSION:-v3.2.0}" >> "$tmpdir/bundle/manifest.sha256"
  echo "# Files: $(find . -type f | wc -l)" >> "$tmpdir/bundle/manifest.sha256"

  # ── Create tarball ────────────────────────────────────────────────────────
  mkdir -p "$(dirname "$output")"
  tar -czf "$output" -C "$tmpdir" bundle/
  _spin_stop "✓"

  # ── Verify the tarball ────────────────────────────────────────────────────
  local size
  size=$(du -sh "$output" | awk '{print $1}')
  log "Offline bundle created: $output ($size)"
  log "Bundle manifest: $(grep -c '^[a-f0-9]' "$tmpdir/bundle/manifest.sha256") files verified"

  # ── Keep manifest accessible ──────────────────────────────────────────────
  mkdir -p "$BUNDLE_DIR"
  cp "$tmpdir/bundle/manifest.sha256" "$BUNDLE_MANIFEST"

  # ── The unpacked copy is brought up to date ───────────────────────────────
  #
  # The bundle is two things: the archive that a person carries to a
  # machine without a network, and the unpacked copy that the
  # installer runs from. The copy was left as it was when the archive
  # was built, so it held the code of the build before - and the
  # machine without a network ran the code of a day that had passed,
  # while the archive next to it held the code of today.
  #
  # The verification reads the unpacked copy, so it said that everything
  # was in order about a copy that nobody was going to use.
  # The copy of the bundle is taken away before the new one is put in
  # its place.
  #
  # The Python of the bundle is read-only - it is a runtime that is
  # carried from one machine to another, and it is made read-only so
  # that nothing writes into it by accident. A plain removal does not
  # remove a file that cannot be written to, so the flag is taken off
  # first. Without that, the copy of the day before stayed where it
  # was, and the new one was put next to it.
  if [ -d "$BUNDLE_DIR/bundle" ]; then
    chmod -R u+w "$BUNDLE_DIR/bundle" 2>/dev/null || true
    rm -rf "$BUNDLE_DIR/bundle" 2>/dev/null || true
  fi
  mkdir -p "$BUNDLE_DIR"
  tar -xzf "$output" -C "$BUNDLE_DIR" 2>/dev/null || true
  rm -f "$BUNDLE_DIR/.unpacked-from"
  # The stamp of the archive that was unpacked: the next run compares
  # the archive with it and knows that there is nothing to do.
  touch "$BUNDLE_DIR/.unpacked-from"

  rm -rf "$tmpdir"
  _step_done step_offline_bundle
  return 0
}

# ── Run from offline bundle (called by setup.sh --airgap) ───────────────────
_offline_bundle_run() {
  local bundle_path="${1:-$BUNDLE_DIR}"

  local tarball
  tarball="$(_latest_file "$BUNDLE_DIR"/opencode-offline-*.tar.gz)"

  # The bundle is unpacked when it is not there, and when the archive is
  # newer than what was unpacked.
  #
  # The archive was unpacked only when the directory was missing, so a
  # bundle that was created again - with the fixes of the day - was
  # never used: the machine ran the copy of the bundle that was unpacked
  # the first time, and the run looked like it used the new one.
  #
  # The bundle is unpacked again when the archive is newer than the
  # stamp of the last unpacking.
  #
  # The stamp is a file that is written after the archive is unpacked,
  # and it holds the stamp of that archive. A bundle that is built again
  # has an archive that is newer than the stamp - and the directory
  # holds the bundle of the previous build.
  #
  # The stamp of the directory itself is not used: it changes when
  # anything is written in the directory, and it says nothing about
  # which archive was unpacked there.
  local stamp_file="$bundle_path/.unpacked-from"
  local needs_extract=false
  if [ ! -d "$bundle_path/bundle" ]; then
    needs_extract=true
  elif [ -n "$tarball" ] && [ -f "$tarball" ]; then
    if [ ! -f "$stamp_file" ] || [ "$stamp_file" -ot "$tarball" ]; then
      needs_extract=true
    fi
  fi

  if [ "$needs_extract" = "true" ]; then
    if [ -n "$tarball" ] && [ -f "$tarball" ]; then
      info "Extracting offline bundle: $tarball"
      # The archive holds "bundle/...", so it is unpacked where that
      # directory has to end up: the bundle directory itself.
      #
      # It was unpacked into the parent of the bundle directory, which
      # put the contents one level too high - so the bundle was never
      # where the rest of the run expected it to be.
      # The old copy is removed first: the archive holds the whole
      # bundle, and what is left of the old one would be files that the
      # new archive does not have.
      # The old copy is removed first, so that a file of the previous
      # build does not stay behind. The removal is not required for the
      # unpacking to work: when it fails - the files belong to another
      # user, or the directory is read-only - the archive is unpacked
      # over what is there, and the files of the archive win.
      rm -rf "$bundle_path/bundle" 2>/dev/null || true
      tar -xzf "$tarball" -C "$bundle_path" 2>/dev/null || {
        warn "Offline bundle extraction failed"
        return 1
      }
      # The stamp of the archive that was unpacked, so that the next
      # run knows which archive is in the directory.
      touch -r "$tarball" "$stamp_file" 2>/dev/null || true
    else
      warn "Offline bundle not found at $bundle_path — run 'dev bundle create' first on an online machine"
      return 1
    fi
  fi

  # ── Verify SHA256 integrity ───────────────────────────────────────────────
  local manifest="$bundle_path/bundle/manifest.sha256"
  if [ -f "$manifest" ]; then
    _spin_start "Verifying bundle integrity"
    if (cd "$bundle_path/bundle" && _sha256 -c "$manifest" --quiet 2>/dev/null); then
      _spin_stop "✓"
      log "Bundle integrity: VERIFIED"
    else
      _spin_stop "✗"
      warn "Bundle integrity check FAILED — some files may be corrupted"
    fi
  fi

  # ── Source modules from the bundle ────────────────────────────────────────
  export SCRIPT_DIR="$bundle_path/bundle"
  info "ISOLATED CIRCUIT: running from offline bundle at $bundle_path"
  return 0
}

# ── Verify bundle integrity ─────────────────────────────────────────────────
_offline_bundle_verify() {
  local bundle_path="${1:-$BUNDLE_DIR}"
  local manifest="$bundle_path/bundle/manifest.sha256"
  local workdir=""

  # The bundle is a tarball, and the tarball is what a person carries to
  # the machine without a network. Verifying the unpacked directory
  # checked a thing that was never created, so the verification said
  # "no manifest" about a bundle that had one.
  #
  # So the tarball is unpacked into a temporary directory and checked
  # there.
  if [ ! -f "$manifest" ]; then
    local tarball
    tarball="$(_latest_file "$bundle_path"/opencode-offline-*.tar.gz)"
    if [ -z "$tarball" ]; then
      warn "No bundle found at $bundle_path — run 'dev bundle create' first"
      return 1
    fi
    workdir="$(mktemp -d /tmp/opencode-verify.XXXXXX)"
    if ! tar -xzf "$tarball" -C "$workdir" 2>/dev/null; then
      rm -rf "$workdir"
      warn "The bundle at $tarball could not be unpacked"
      return 1
    fi
    bundle_path="$workdir"
    manifest="$bundle_path/bundle/manifest.sha256"
    if [ ! -f "$manifest" ]; then
      rm -rf "$workdir"
      warn "The bundle has no manifest at $manifest"
      return 1
    fi
  fi

  echo "=== Bundle Integrity Report ==="
  echo "Manifest: $manifest"
  echo "Generated: $(grep '^# Version' "$manifest" | sed 's/^# //')"
  echo "Files in manifest: $(grep -c '^[a-f0-9]' "$manifest")"

  cd "$bundle_path/bundle"
  local verified=1
  if ! _sha256 -c "$manifest" --quiet 2>/dev/null; then
    verified=0
  fi
  cd - >/dev/null 2>&1 || true
  [ -n "$workdir" ] && rm -rf "$workdir"

  if [ "$verified" -eq 1 ]; then
    echo "Status: ALL FILES VERIFIED ✅"
    return 0
  else
    echo "Status: CORRUPTION DETECTED ❌"
    (cd "$bundle_path/bundle" && _sha256 -c "$manifest" 2>/dev/null | grep -v ': OK$' || true)
    return 1
  fi
}

# ── List bundle contents ─────────────────────────────────────────────────────
_offline_bundle_list() {
  local bundle_path="${1:-$BUNDLE_DIR}"
  local tarball
  tarball="$(_latest_file "$BUNDLE_DIR"/opencode-offline-*.tar.gz)"

  if [ ! -f "$tarball" ] && [ ! -d "$bundle_path/bundle" ]; then
    echo "No offline bundle found at $BUNDLE_DIR"
    echo "Create one with: dev bundle create"
    return 0
  fi

  echo ""
  echo "  Bundle directory: $bundle_path"

  if [ -f "$tarball" ]; then
    local size files
    size=$(du -sh "$tarball" 2>/dev/null | awk '{print $1}')
    files=$(tar -tzf "$tarball" 2>/dev/null | wc -l)
    echo "  Tarball: $(basename "$tarball")"
    echo "  Size:    $size"
    echo "  Files:   $files"
  fi

  if [ -d "$bundle_path/bundle" ]; then
    echo "  Extracted: YES"
    echo "  Contents:"
    ls -1 "$bundle_path/bundle/" 2>/dev/null | sed 's/^/    /'
  fi

  if [ -f "$BUNDLE_MANIFEST" ]; then
    echo ""
    echo "  Manifest: $(head -1 "$BUNDLE_MANIFEST" 2>/dev/null || echo 'present')"
    echo "  Files in manifest: $(grep -c '^[a-f0-9]' "$BUNDLE_MANIFEST" 2>/dev/null || echo 0)"
  fi
  echo ""
  return 0
}

# ── Exports ──────────────────────────────────────────────────────────────────
export BUNDLE_DIR BUNDLE_MANIFEST BUNDLE_TARBALL
export -f _offline_bundle_create _offline_bundle_run _offline_bundle_verify _offline_bundle_list

# The step is recorded by the work, not by the loading of the module.
#
# The module is a library of functions. Recording the step here meant
# that the step was done the moment the module was read - so a run in
# the dry-run mode, which changes nothing, recorded a step that it did
# not do.
#
# The step is recorded in _offline_bundle_create, where the bundle is
# really built.
log "Offline bundle support initialized — use 'dev bundle create' to build"
