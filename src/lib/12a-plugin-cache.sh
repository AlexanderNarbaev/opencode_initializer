#!/usr/bin/env bash
# lib/12a-plugin-cache.sh — the cache of the plugins of OpenCode
#
# The clearing of the cache of the plugins of OpenCode.
#
# The function lives in its own file because the modules run in a
# subshell: the module of the plugins and the module of the
# configuration of the agent are two different processes, and the
# function has to be in both of them.
#
# It is not a module of a step: it holds no step of its own.
set -euo pipefail

# _prune_plugin_cache
#
# Removes from the cache of the plugins of OpenCode the entries that are
# not the version that is installed.
_prune_plugin_cache() {
  local cache_dir="${HOME}/.cache/opencode/packages"
  [ -d "$cache_dir" ] || return 0
  python3 - "$cache_dir" <<'PYPRUNE' 2>/dev/null || true
import json, os, shutil, sys

cache = sys.argv[1]
global_root = os.path.expanduser("~")
installed = {}


def _version_of(directory):
    try:
        with open(os.path.join(directory, "package.json")) as handle:
            return json.load(handle).get("version")
    except Exception:
        return None


for root in (os.path.join(global_root, ".npm-global", "lib", "node_modules"),
             os.path.join(global_root, ".bun", "install", "global", "node_modules")):
    if not os.path.isdir(root):
        continue
    try:
        entries = os.listdir(root)
    except OSError:
        continue
    for entry in entries:
        if entry.startswith("@"):
            scope_dir = os.path.join(root, entry)
            if not os.path.isdir(scope_dir):
                continue
            try:
                names = os.listdir(scope_dir)
            except OSError:
                continue
            for name in names:
                version = _version_of(os.path.join(scope_dir, name))
                if version:
                    installed[entry + "/" + name] = version
        else:
            version = _version_of(os.path.join(root, entry))
            if version:
                installed[entry] = version

removed = 0
try:
    entries = os.listdir(cache)
except OSError:
    entries = []

for entry in entries:
    path = os.path.join(cache, entry)
    if entry.startswith("@"):
        scope_dir = os.path.join(cache, entry)
        try:
            names = os.listdir(scope_dir)
        except OSError:
            continue
        for name in names:
            base, _, version = name.rpartition("@")
            if not base:
                continue
            package = entry + "/" + base
            current = installed.get(package)
            # The entry of the newest version is the pointer that says
            # which version a name without a version means, and the
            # agent resolves the name through it. It is not a copy of
            # the plugin, and it is never taken away.
            if current and version != "latest" and current != version:
                shutil.rmtree(os.path.join(scope_dir, name), ignore_errors=True)
                removed += 1
        continue
    base, _, version = entry.rpartition("@")
    if not base:
        continue
    current = installed.get(base)
    # The entry of the newest version is the pointer that says which
    # version a name without a version means, and the agent resolves
    # the name through it. It is not a copy of the plugin, and it is
    # never taken away.
    #
    # It was taken away, and the agent loaded no plugin at all: the
    # name of a plugin without a version was resolved through a
    # pointer that was not there.
    if current and version != "latest" and current != version:
        shutil.rmtree(path, ignore_errors=True)
        removed += 1

if removed:
    sys.stderr.write("  [cache] removed %d stale plugin version(s)\n" % removed)
PYPRUNE

  # The cache of the downloads is cleared as well.
  #
  # It holds the archives of the versions that were installed once. A
  # version that is not the one that is installed is an archive that is
  # never read again, and it is the archive that OpenCode unpacks when
  # it installs a plugin of its own.
  local npm_cache="${HOME}/.cache/opencode/npm"
  [ -d "$npm_cache" ] || return 0

  python3 - "$npm_cache" <<'PYNPMPRUNE' 2>/dev/null || true
import json, os, shutil, sys

cache = sys.argv[1]
global_root = os.path.expanduser("~")
installed = {}


def _version_of(directory):
    try:
        with open(os.path.join(directory, "package.json")) as handle:
            return json.load(handle).get("version")
    except Exception:
        return None


for root in (os.path.join(global_root, ".npm-global", "lib", "node_modules"),
             os.path.join(global_root, ".bun", "install", "global", "node_modules")):
    if not os.path.isdir(root):
        continue
    try:
        entries = os.listdir(root)
    except OSError:
        continue
    for entry in entries:
        if entry.startswith("@"):
            scope_dir = os.path.join(root, entry)
            if not os.path.isdir(scope_dir):
                continue
            try:
                names = os.listdir(scope_dir)
            except OSError:
                continue
            for name in names:
                version = _version_of(os.path.join(scope_dir, name))
                if version:
                    installed[entry + "/" + name] = version
        else:
            version = _version_of(os.path.join(root, entry))
            if version:
                installed[entry] = version

removed = 0
try:
    entries = os.listdir(cache)
except OSError:
    entries = []


for entry in entries:
    path = os.path.join(cache, entry)
    if entry.startswith("@"):
        scope_dir = os.path.join(cache, entry)
        try:
            names = os.listdir(scope_dir)
        except OSError:
            continue
        for name in names:
            base, _, version = name.rpartition("@")
            if not base:
                continue
            package = entry + "/" + base
            current = installed.get(package)
            if current and version != "latest" and current != version:
                shutil.rmtree(os.path.join(scope_dir, name), ignore_errors=True)
                removed += 1
        continue
    base, _, version = entry.rpartition("@")
    if not base:
        continue
    current = installed.get(base)
    # The entry of the newest version is the pointer that says which
    # version a name without a version means, and the agent resolves
    # the name through it. It is not a copy of the plugin, and it is
    # never taken away.
    #
    # It was taken away, and the agent loaded no plugin at all: the
    # name of a plugin without a version was resolved through a
    # pointer that was not there.
    if current and version != "latest" and current != version:
        shutil.rmtree(path, ignore_errors=True)
        removed += 1
    # The archive of the newest version is not a copy of the plugin -
    # it is the pointer that says which version the name without a
    # version means. It was removed, and the agent loaded no plugin at
    # all: the name of a plugin without a version is resolved through
    # that pointer.
    #
    # The copy of the plugin was the archive of an older version, and
    # that one is taken away above.


if removed:
    sys.stderr.write("  [cache] removed %d stale download(s)\n" % removed)
PYNPMPRUNE
}
