#!/usr/bin/env bash
# Deterministic work without a provider or a credential.
set -euo pipefail

input="$(<input.txt)"
printf '%s\n' "$((input + 1))" > answer.txt
sha256sum answer.txt
