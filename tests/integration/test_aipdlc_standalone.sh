#!/usr/bin/env bash
# Check public dispatch from a project without a cluster or provider.
set -euo pipefail
project="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/knowledge"
cp -R "$project/contracts" "$work/"
export AIPDLC_ROOT="$work"
unset AIPDLC_EXECUTION_POLICY
dev() { bash "$project/dev.sh" aipdlc "$@"; }
if dev requirement add Report --by reviewer --criterion "output" --check check.sh; then
  echo "missing expectation accepted" >&2
  exit 1
fi
printf '%s\n' 'echo green' > "$work/check.sh"
dev requirement add Report --by reviewer --criterion "output" --check check.sh --expected green
dev task add Report --id T-OFFLINE --requirement REQ-001
dev plan > "$work/plan"
grep -q T-OFFLINE "$work/plan"
if dev approve --task T-OFFLINE --by reviewer; then exit 1; fi
if dev cycle --task T-OFFLINE --network; then exit 1; fi
test ! -s "$work/knowledge/runs.jsonl"
echo "Offline CLI and refusal checks passed"
