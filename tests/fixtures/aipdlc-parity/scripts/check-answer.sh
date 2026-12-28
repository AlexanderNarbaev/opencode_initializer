#!/usr/bin/env bash
# The operator mounts the agent's volume at /tmp in the verification pod.
set -euo pipefail

if [ "$PWD" = /scenario ]; then
  cd /tmp
fi
actual="$(sha256sum answer.txt)"
expected="$(printf '42\n' | sha256sum)"
# Keep the exact content digest in the check result even for a wrong answer.
printf '%s\n' "${actual%% *}"
[ "${actual%% *}" = "${expected%% *}" ]
