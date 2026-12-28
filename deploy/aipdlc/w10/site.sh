#!/usr/bin/env bash
# Verify a private C1 run with an approved interpreter and a pinned manifest.
set -euo pipefail
cd "$(dirname "$0")"
(
  set -eu -o pipefail
  umask 077
  cd aipdlc-pilot
  echo '__MANIFEST__  SHA256SUMS' | sha256sum -c -
  sha256sum -c --quiet SHA256SUMS
  py="${C1_PYTHON:-/usr/bin/python3}"
  "$py" -I -B - <<'PY'
import re
import sys
from importlib.metadata import version
if sys.version_info < (3, 10):
    raise SystemExit("C1 requires Python 3.10+")
try:
    import jsonschema
    v = version("jsonschema")
except ImportError:
    raise SystemExit("Select an approved Python with jsonschema 4.19+ via C1_PYTHON")
match = re.fullmatch(r"(\d+)\.(\d+)(?:\.\d+)*(?:\.post\d+)?(?:\+[-.\w]+)?", v)
if not match or tuple(map(int, match.groups())) < (4, 19):
    raise SystemExit("Select an approved Python with stable jsonschema 4.19+")
print(sys.executable, "jsonschema", v)
PY
  private=$(mktemp -d "$HOME/w10-c1.XXXXXXXX")
  printf 'Private directory: %s\n' "$private"
  "$py" -I -B c1/field.py run "$private/records"
  "$py" -I -B c1/field.py verify "$private/records"
)
