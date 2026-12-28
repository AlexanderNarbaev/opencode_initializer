#!/usr/bin/env bash
# Exercise the Go and Python writers against one temporary project.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/aipdlc-writers.XXXXXX")"
trap 'rm -rf "$work"' EXIT
export AIPDLC_ROOT="$work/project"
mkdir -p "$AIPDLC_ROOT/knowledge" "$AIPDLC_ROOT/scripts"
cp -R "$root/contracts" "$AIPDLC_ROOT/"
printf '#!/usr/bin/env bash\nset -euo pipefail\necho OK\n' > "$AIPDLC_ROOT/scripts/check.sh"
chmod +x "$AIPDLC_ROOT/scripts/check.sh"
(cd "$root/core" && go build -o "$work/aipdlc" ./cmd/aipdlc)

python3 - "$work/aipdlc" "$root/scripts/aipdlc.py" <<'PY'
import fcntl
import json
import os
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

go, console = sys.argv[1:]
registry = Path(os.environ["AIPDLC_ROOT"]) / "knowledge"
requirements = registry / "requirements.jsonl"
tasks = registry / "tasks.jsonl"
python = [sys.executable, console]
criterion = ["--by", "tester", "--criterion", "works", "--check", "scripts/check.sh", "--expected", "OK"]


def run(command, expected=0):
    result = subprocess.run(command, capture_output=True, text=True, timeout=20)
    if result.returncode != expected:
        raise SystemExit(f"{command} returned {result.returncode}, expected {expected}: {result.stderr}")


def records(path):
    return [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines()]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


run([go, "requirement", "add", "unbound", *criterion[:-2]], 2)
run([go, "requirement", "add", "outside", *criterion, "--check", "../check.sh"], 2)
run([go, "requirement", "add", "first", *criterion])
run([*python, "task", "add", "missing", "--requirement", "REQ-999"], 1)
require(not tasks.exists(), "a dangling requirement created a task")

# Both writers must wait for the same sidecar before reading. A mutation
# committed by its current holder has to survive every queued writer.
with (registry / "requirements.jsonl.lock").open("a+b") as lock:
    fcntl.flock(lock, fcntl.LOCK_EX)
    commands = [
        [go, "requirement", "add", "second", *criterion],
        [*python, "task", "add", "first", "--requirement", "REQ-001"],
    ]
    children = [subprocess.Popen(cmd, stdout=subprocess.DEVNULL) for cmd in commands]
    try:
        for child in children:
            try:
                child.wait(timeout=0.2)
            except subprocess.TimeoutExpired:
                continue
            raise SystemExit("writer ignored the shared lock")
        original = records(requirements)[0]
        original["description"] = "concurrent edit"
        requirements.write_text(json.dumps(original) + "\n", encoding="utf-8")
    finally:
        fcntl.flock(lock, fcntl.LOCK_UN)
        for child in children:
            require(child.wait(timeout=12) == 0, "queued writer failed")

commands = []
for i in range(8):
    commands += [
        [go, "requirement", "add", f"requirement {i}", *criterion],
        [*python, "task", "add", f"task {i}", "--requirement", "REQ-001"],
    ]
commands.append([*python, "task", "prioritize", "T-001", "--priority", "3"])
with ThreadPoolExecutor(max_workers=8) as pool:
    list(pool.map(run, commands))

req = records(requirements)
work = records(tasks)
require(len(req) == len({r["id"] for r in req}) == 10, "requirement ID collision")
require(len(work) == len({t["id"] for t in work}) == 9, "task ID collision")
require(req[0]["description"] == "concurrent edit", "earlier update was lost")
require(work[0]["priority"] == 3, "priority update was lost")
require(sorted(req[0]["task_refs"]) == sorted(t["id"] for t in work), "lost back-reference")
require(all(t["requirement_ref"] == "REQ-001" for t in work), "missing requirement reference")

before = tasks.read_bytes()
run([*python, "task", "add", "duplicate", "--id", "T-001"], 1)
require(tasks.read_bytes() == before, "duplicate task replaced another task")

# Crash after flushing the temporary file but before atomically publishing it.
interrupt = """
import os, runpy, sys
def stop(src, dst):
    os._exit(73)
os.replace = stop
sys.argv = [sys.argv[1], "task", "prioritize", "T-001", "--priority", "6"]
runpy.run_path(sys.argv[0], run_name="__main__")
"""
run([sys.executable, "-c", interrupt, console], 73)
require(tasks.read_bytes() == before, "interrupted writer damaged the previous file")
run([*python, "task", "prioritize", "T-001", "--priority", "7"])
require(records(tasks)[0]["priority"] == 7, "crashed writer retained its lock")

damaged = requirements.read_bytes() + b"{broken\n"
requirements.write_bytes(damaged)
run([go, "requirement", "add", "after damage", *criterion], 1)
run([*python, "task", "add", "after damage", "--requirement", "REQ-001"], 1)
require(requirements.read_bytes() == damaged, "a writer discarded a damaged record")
require(len(records(tasks)) == 9, "task was added despite a damaged requirement")

print("PASS: concurrent Go/Python writers, unique IDs, crash recovery and damaged rows")
PY
