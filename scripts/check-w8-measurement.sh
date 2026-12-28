#!/usr/bin/env bash
# Validate the host receipt before evaluating this task's acceptance criterion.
set -euo pipefail
cd "$(dirname "$0")/.."
bash scripts/check-aipdlc-evidence.sh >/dev/null
python3 -I -B tests/ci/w8.py measurement
