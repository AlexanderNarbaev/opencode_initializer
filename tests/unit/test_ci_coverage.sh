#!/usr/bin/env bash
# Prove that a skipped check or missing scenario cannot turn a required job green.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/oc-coverage.XXXXXXXX")"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/tests/container"
cp "$root"/tests/{run_tests.sh,test_sandbox.sh} "$work/tests/"
runner="$work/tests/run_tests.sh"
fixture="$work/tests/container/test_clean_install.sh"
run_container_test() {
  bash "$runner" --section container --container --require-all > "$work/log" 2>&1
}

reject() {
  if run_container_test; then
    echo "FAIL: accepted $1" >&2
    exit 1
  fi
  grep -Fq "$2" "$work/log"
}

reject "missing required file" "Missing required test"
printf '%s\n' 'echo "SKIP: unavailable"' 'exit 77' > "$fixture"
reject "explicit skip" "Required checks were skipped"
printf '%s\n' 'echo "Results: 1 passed, 0 failed, 2 skipped"' > "$fixture"
reject "embedded skip" "FAIL (skipped cases)"
printf '%s\n' 'exit 0' > "$fixture"
reject "silent exit" "1 failed"
printf '%s\n' 'echo "PASS: health ran"' 'echo "PASS: preview ran"' 'echo "PASS: --fix-config ran"' > "$fixture"
reject "missing installation" "Missing required case: --ci"
printf '%s\n' 'echo "PASS: --ci ran"' >> "$fixture"
run_container_test
grep -Fq '1 passed, 0 failed, 0 skipped' "$work/log"
echo "PASS: required shell cases"

python3 -B - "$root/tests/check_pytest.py" "$work/report.xml" <<'PY'
import runpy
import sys
import xml.etree.ElementTree as ET

gate = runpy.run_path(sys.argv[1])
path = sys.argv[2]
suite = ET.Element("testsuite")
for case in gate["REQUIRED"]:
    group, name = case.split(".")
    ET.SubElement(suite, "testcase", classname=f"tests.integration.test_infra_containers.{group}", name=name)


def verify(error=None):
    ET.ElementTree(suite).write(path)
    try:
        gate["check"](path)
    except SystemExit as exc:
        if error and error in str(exc):
            return
        raise
    if error:
        raise SystemExit("accepted incomplete pytest report")


verify()
suite.set("skipped", "1")
verify("did not pass")
suite.attrib.clear()
suite.set("tests", str(len(suite) + 1))
verify("Incomplete pytest report")
suite.attrib.clear()
for status in ("skipped", "error", "failure"):
    result = ET.SubElement(suite[0], status)
    verify("did not pass")
    suite[0].remove(result)
suite.remove(suite[0])
verify("Missing infrastructure tests")
suite.clear()
verify("Missing infrastructure tests")
PY
echo "PASS: required pytest cases"
