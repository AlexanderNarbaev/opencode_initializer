#!/usr/bin/env bash
# scripts/install-github-mcp-server.sh — the server of the tools that talks to GitHub
#
# The server of the issues of the project is a program of GitHub, and the
# program is fetched by the archive of its release and checked against
# the sum of that archive.
#
# The version is named in the registry of the tools of the project
# (src/data/tool-versions.json), and the sum is there too: a version
# that is not named in the tree of the project is a version that nobody
# reviewed.
#
#   bash scripts/install-github-mcp-server.sh            — install
#   bash scripts/install-github-mcp-server.sh --check    — is it there?
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

REGISTRY="$PROJECT_DIR/src/data/tool-versions.json"
TARGET_DIR="$HOME/.local/bin"
TARGET="$TARGET_DIR/github-mcp-server"

check_only=false
for arg in "$@"; do
  case "$arg" in
    --check) check_only=true ;;
    -h|--help) sed -n '2,15p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "install-github-mcp-server: the argument $arg is not known" >&2; exit 2 ;;
  esac
done

# The version and the sum come from the registry of the tools.
read -r version sum archive <<EOF
$(python3 - "$REGISTRY" <<'PYREG'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as handle:
    registry = json.load(handle)
entry = (registry.get("tools") or {}).get("github-mcp-server") or {}
print(entry.get("version", ""), entry.get("sha256", ""), entry.get("archive_url", ""))
PYREG
)
EOF

if [ -z "$version" ] || [ -z "$sum" ] || [ -z "$archive" ]; then
  echo "install-github-mcp-server: the registry of the tools does not carry the server" >&2
  exit 1
fi

# The archive of the program is named for the architecture of the
# machine.
case "$(uname -m)" in
  x86_64|amd64) machine="Linux_x86_64" ;;
  aarch64|arm64) machine="Linux_arm64" ;;
  *) echo "install-github-mcp-server: the architecture $(uname -m) is not known" >&2; exit 1 ;;
esac

url="$(printf '%s' "$archive" | sed "s/{version}/$version/g; s|Linux_x86_64|$machine|")"

if [ -x "$TARGET" ]; then
  echo "github-mcp-server: already installed at $TARGET"
  exit 0
fi

if [ "$check_only" = true ]; then
  echo "github-mcp-server: missing at $TARGET"
  exit 1
fi

mkdir -p "$TARGET_DIR"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/github-mcp-server.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT

echo "github-mcp-server: fetching $url"
if ! curl --proto '=https' --tlsv1.2 -fsSL --connect-timeout 10 --max-time 300 \
     "$url" -o "$tmp/archive.tar.gz"; then
  echo "github-mcp-server: the archive did not arrive" >&2
  exit 1
fi

echo "${sum}  ${tmp}/archive.tar.gz" | sha256sum --check --strict --status || {
  echo "github-mcp-server: the archive does not match its sum" >&2
  exit 1
}

tar -xzf "$tmp/archive.tar.gz" -C "$tmp"

# The program is named differently on some archives.
found="$(find "$tmp" -maxdepth 2 -type f -name 'github-mcp-server' | head -1)"
if [ -z "$found" ]; then
  echo "github-mcp-server: the archive does not carry the program" >&2
  exit 1
fi

install -m 0755 "$found" "$TARGET"
echo "github-mcp-server: installed at $TARGET"
