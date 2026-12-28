#!/usr/bin/env bash
# Prove the same pilot with one binary and no external service credentials.
set -euo pipefail
cd "$(dirname "$0")/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
(cd core && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$work/aipdlc" ./cmd/aipdlc)
echo "PASS: pilot binary $(sha256sum "$work/aipdlc" | cut -d' ' -f1)"
for trial in team release context interop; do
  bash "tests/ci/$trial.sh" "$work/aipdlc"
  echo "PASS: pilot $trial"
done
python3 -I -B tests/ci/interop_exports.py "$work/aipdlc"
python3 -I -B tests/ci/learning.py "$work/aipdlc"
python3 -I tests/ci/change_controls.py
python3 -I scripts/landscape.py --check
python3 -I tests/ci/landscape_controls.py
python3 -I tests/ci/pilot_controls.py "$work/aipdlc"
python3 -I -B tests/ci/bundle.py
