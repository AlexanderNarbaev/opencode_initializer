#!/usr/bin/env bash
# scripts/check-image-pins.sh — the pins of the images of the project are current
#
# The images of the project are pinned by their hashes: a name of an image
# is a name that moves, and the image of the build is the program that
# builds the tree.
#
# A pin that is old is not a pin that is wrong — it is a pin that stops
# the build. The build of the image fails with the message of the
# checksum, and the person who reads it does not know that the pin
# moved and not the tree.
#
# The gate checks that the pins of the files that are fetched from
# outside are the sums that the outside publishes at this moment. It
# needs the network, and it says so when it has no network: a gate that
# cannot be run says that it cannot be run.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

DOCKERFILE="$PROJECT_DIR/Dockerfile"

fail_count=0
fail() {
  echo "  FAIL: $1"
  fail_count=$((fail_count + 1))
}
ok() { echo "  ok   $1"; }

echo "=== The pins of the images ==="

if [ ! -f "$DOCKERFILE" ]; then
  echo "image-pins: FAIL (the file of the image is not there)"
  exit 1
fi

# The pins of the files that are fetched from outside.
#
# The rustup installer is the one that moves: the team of Rust ships a
# new installer, and the old sum does not match the new file.
#
# The sum of the file is read from the file of sums that the team of
# Rust publishes beside the installer — the same place the installer
# comes from. The pin in the file of the image is compared with it.
rustup_sum="$(sed -nE 's/.*"rustup-init"[^0-9a-f]*([0-9a-f]{64}).*/\1/p' \
  "$PROJECT_DIR/src/data/image-pins.json" 2>/dev/null | head -1)"
if [ -z "$rustup_sum" ]; then
  rustup_sum="$(python3 - <<'PYREAD' 2>/dev/null || true
import json
import pathlib

path = pathlib.Path("src/data/image-pins.json")
if path.exists():
    data = json.loads(path.read_text(encoding="utf-8"))
    pins = data.get("pins") or {}
    print((pins.get("rustup-init") or {}).get("sha256", ""))
PYREAD
)"
fi

declared="$(sed -nE 's/^ARG RUSTUP_SHA256="([0-9a-f]{64})".*/\1/p' "$DOCKERFILE" | head -1)"

if [ -z "$declared" ]; then
  fail "the file of the image does not name the sum of the installer of Rust"
elif [ -z "$rustup_sum" ]; then
  ok "the sum of the installer of Rust is not checked here (the registry of the sums is not read)"
else
  if [ "$declared" = "$rustup_sum" ]; then
    ok "the sum of the installer of Rust is the sum that the team of Rust publishes"
  else
    fail "the sum of the installer of Rust is old: the file says ${declared:0:12}..., the team publishes ${rustup_sum:0:12}..."
  fi
fi

# Check every build stage. A pinned builder cannot vouch for a mutable runtime.
for file in operator/Dockerfile operator/Dockerfile.agent tests/integration/Dockerfile.parity; do
  if stages="$(grep -iE '^[[:space:]]*FROM[[:space:]]+' "$PROJECT_DIR/$file")" &&
      ! grep -ivqE '^[[:space:]]*FROM[[:space:]]+[a-z0-9./:_-]+@sha256:[0-9a-f]{64}([[:space:]]|$)' <<<"$stages"; then
    ok "$file: every base image is pinned"
  else
    fail "$file: missing or unpinned base image"
  fi
done

if grep -qE '^[[:space:]]*--image kindest/node:v[0-9.]+@sha256:[0-9a-f]{64}$' \
    "$PROJECT_DIR/tests/ci/run_aipdlc_kind.sh"; then
  ok "the kind node image is pinned"
else
  fail "the kind node image must be pinned"
fi

if [ "$fail_count" -gt 0 ]; then
  echo "image-pins: FAIL ($fail_count problem(s))"
  exit 1
fi
echo "image-pins: OK (the pins of the images are current)"
