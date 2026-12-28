#!/usr/bin/env bash
# Run the same core on three local profiles and in a single-node Docker kind.
# TEST_TIMEOUT=600
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# Keep the temporary path short enough for the executor's cancellation socket.
work="$(mktemp -d /tmp/aipdlc-parity.XXXXXXXX)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/image/project/knowledge"
cp -R "$root/contracts" "$work/image/project/"
cp -R "$root/tests/fixtures/aipdlc-parity/." "$work/image/project/"
# Build once from this checkout. The kind verification pod receives these exact bytes.
(cd "$root/core" && CGO_ENABLED=0 go build -o "$work/image/aipdlc" ./cmd/aipdlc)
python3 "$root/tests/integration/aipdlc_parity.py" "$work"
