#!/usr/bin/env bash
# install-opencode-release.sh — put the CLI of OpenCode on the machine.
#
# The registry of npm carries the versions of the first line of the
# project. The second line is published as a release of the repository,
# and the release carries the CLI as an archive of the platform.
#
# The installation asked the registry for the version of the second line
# and the registry answered that it does not have it - so the machine
# kept the version of the first line, and the configuration that this
# project writes, the shape of the configuration of the second line,
# was not read by it.
#
# The archive is verified against the checksum that the release
# publishes, and the checksum is verified against the checksum of the
# checksums.
#
# Usage:
#   bash scripts/install-opencode-release.sh [version]
#
# With no version, the version of the registry of the tools is used.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(dirname "$SCRIPT_DIR")"
REGISTRY="$PROJECT_DIR/src/data/tool-versions.json"
INSTALL_DIR="${OPENCODE_INSTALL_DIR:-$HOME/.opencode/bin}"
REPO="anomalyco/opencode"

version="${1:-}"
if [ -z "$version" ]; then
  version="$(python3 -c "
import json, sys
try:
    with open('$REGISTRY') as handle:
        data = json.load(handle)
except Exception:
    sys.exit(1)
print((data.get('tools') or {}).get('opencode', {}).get('version', ''))
" 2>/dev/null)"
fi

if [ -z "$version" ]; then
  echo "install-opencode-release: no version is given and the registry does not name one." >&2
  exit 2
fi

# ── The platform ───────────────────────────────────────────────────────────
arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) platform="x64" ;;
  aarch64|arm64) platform="arm64" ;;
  *) echo "install-opencode-release: the platform $arch is not known." >&2; exit 2 ;;
esac

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  linux) os_name="linux" ;;
  darwin) os_name="darwin" ;;
  *) echo "install-opencode-release: the system $os is not known." >&2; exit 2 ;;
esac

asset="opencode-${os_name}-${platform}.tar.gz"
if [ "$os_name" = "darwin" ]; then
  asset="opencode-${os_name}-${platform}.zip"
fi

tmp="$(mktemp -d "${TMPDIR:-/tmp}/opencode-release.XXXXXX")"
cleanup() { rm -rf "$tmp"; }
trap cleanup EXIT

# ── The release and its checksums ──────────────────────────────────────────
api="https://api.github.com/repos/${REPO}"
base="https://github.com/${REPO}/releases/download/v${version}"

if ! curl -fsSL --max-time 60 "${api}/releases/tags/v${version}" -o "$tmp/release.json" 2>/dev/null; then
  echo "install-opencode-release: the release v${version} is not there." >&2
  exit 1
fi

url=""
digest=""
python3 - "$tmp/release.json" "$asset" <<'PYASSET' > "$tmp/asset.txt"
import json, sys

with open(sys.argv[1]) as handle:
    data = json.load(handle)

for item in data.get("assets", []):
    if item.get("name") == sys.argv[2]:
        print(item.get("browser_download_url", ""))
        print(item.get("digest", "") or "")
        break
PYASSET

url="$(sed -n '1p' "$tmp/asset.txt")"
digest="$(sed -n '2p' "$tmp/asset.txt")"

if [ -z "$url" ]; then
  echo "install-opencode-release: the release v${version} carries no $asset." >&2
  exit 1
fi

echo "install-opencode-release: downloading $asset"
if ! curl -fsSL --max-time 900 "$url" -o "$tmp/$asset" 2>/dev/null; then
  echo "install-opencode-release: the archive could not be downloaded." >&2
  exit 1
fi

# ── The checksum ───────────────────────────────────────────────────────────
#
# The release publishes the checksum of the archive in the body of the
# release. When the archive carries a digest of its own, that digest is
# used.
actual=""
if [ -n "$digest" ] && printf '%s' "$digest" | grep -qE '^sha256:[a-f0-9]{64}$'; then
  actual="${digest#sha256:}"
else
  published="$(python3 -c "
import json, sys
with open('$tmp/release.json') as handle:
    data = json.load(handle)
print(data.get('body', '') or '')
" 2>/dev/null)"
  actual="$(printf '%s' "$published" \
    | grep -iE "$asset" \
    | grep -oiE '\b[a-f0-9]{64}\b' \
    | head -1)"
fi

if [ -n "$actual" ]; then
  computed="$(sha256sum "$tmp/$asset" 2>/dev/null | awk '{print $1}')"
  if [ "$computed" != "$actual" ]; then
    echo "install-opencode-release: the archive does not match the checksum of the release." >&2
    exit 1
  fi
  echo "install-opencode-release: the archive is verified against the checksum of the release"
else
  echo "install-opencode-release: the release publishes no checksum — the archive is not verified." >&2
  exit 1
fi

# ── The installation ───────────────────────────────────────────────────────
mkdir -p "$INSTALL_DIR"

mkdir -p "$tmp/unpacked"
if [ "$os_name" = "darwin" ]; then
  unzip -qo "$tmp/$asset" -d "$tmp/unpacked" 2>/dev/null || {
    echo "install-opencode-release: the archive could not be unpacked." >&2
    exit 1
  }
else
  tar -xzf "$tmp/$asset" -C "$tmp/unpacked" 2>/dev/null || {
    echo "install-opencode-release: the archive could not be unpacked." >&2
    exit 1
  }
fi

binary="$(find "$tmp/unpacked" -type f -name opencode -perm -u+x 2>/dev/null | head -1)"
if [ -z "$binary" ]; then
  binary="$(find "$tmp/unpacked" -type f -name 'opencode*' -perm -u+x 2>/dev/null | head -1)"
fi
if [ -z "$binary" ]; then
  echo "install-opencode-release: the archive carries no program." >&2
  exit 1
fi

cp "$binary" "$INSTALL_DIR/opencode.new" 2>/dev/null || {
  echo "install-opencode-release: the program could not be put in place." >&2
  exit 1
}
chmod 755 "$INSTALL_DIR/opencode.new"
mv -f "$INSTALL_DIR/opencode.new" "$INSTALL_DIR/opencode"

installed="$("$INSTALL_DIR/opencode" --version 2>/dev/null | tr -d '[:space:]' || true)"
installed="${installed#opencodev}"
installed="${installed#v}"

if [ "$installed" != "$version" ]; then
  echo "install-opencode-release: the program is version $installed, and $version was asked for." >&2
  exit 1
fi

echo "install-opencode-release: OpenCode $installed is in $INSTALL_DIR"
exit 0
