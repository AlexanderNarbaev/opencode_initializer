#!/usr/bin/env bash
# Validate the host proof and the task-specific observations inside the sandbox.
set -euo pipefail
cd "$(dirname "$0")/.."
bash scripts/check-aipdlc-evidence.sh >/dev/null
python3 -I -B tests/ci/w10.py outcomes
