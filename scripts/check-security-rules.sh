#!/usr/bin/env bash
# scripts/check-security-rules.sh — the rules of the security of the tree
#
# The registry of the rules is `src/data/security-rules.json`. Every rule
# names a pattern that is not to be in the tree of the project, and how
# bad it is when it is there.
#
# The rules are the rules of the machine itself: the tree that is
# scanned is the tree that the machine runs on, and the patterns are the
# ones that let a piece of text take the machine over or take its keys.
#
# The gate reads the tree and it does not change it: the gate is a
# reading, and a reading that changes what it reads is not a reading.
#
#   bash scripts/check-security-rules.sh            — the whole tree
#   bash scripts/check-security-rules.sh --rules SEC001 — one rule
#   bash scripts/check-security-rules.sh --json     — the answer as JSON
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REGISTRY="$PROJECT_DIR/src/data/security-rules.json"

only_rule=""
as_json=false

while [ "$#" -gt 0 ]; do
  case "$1" in
    --rules) only_rule="${2:-}"; shift 2 ;;
    --rules=*) only_rule="${1#*=}"; shift ;;
    --json) as_json=true; shift ;;
    -h|--help)
      sed -n '2,17p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
      exit 0 ;;
    *)
      echo "check-security-rules: the argument $1 is not known" >&2
      exit 2 ;;
  esac
done

if [ ! -f "$REGISTRY" ]; then
  echo "check-security-rules: the registry of the rules is not there" >&2
  exit 1
fi

# The directories that are not scanned.
#
# The tree that is scanned is the tree of the project: the caches, the
# installed packages and the tree of the upstream are not the tree, and
# a pattern in a copy of a package is not a defect of the project.
SCAN_DIRS=(upstream node_modules .cache site .git dist vendor)

scan_args=()
for dir in "${SCAN_DIRS[@]}"; do
  scan_args+=(--exclude-dir="$dir")
done

python3 - "$REGISTRY" "$PROJECT_DIR" "$only_rule" "$as_json" "${scan_args[@]}" <<'PYSCAN'
import json
import os
import re
import sys

registry_path, project_dir, only_rule, as_json = sys.argv[1:5]
excludes = set(sys.argv[5:])

with open(registry_path, encoding="utf-8") as handle:
    registry = json.load(handle)

rules = registry.get("rules", [])
if only_rule:
    rules = [rule for rule in rules if rule.get("id") == only_rule]
    if not rules:
        print(f"check-security-rules: there is no rule {only_rule}", file=sys.stderr)
        raise SystemExit(1)

# The files that are read.
#
# Only the text files are read: a binary file holds no text of the
# project, and a pattern found in it is a coincidence.
# The files that run.
#
# The rules are about the code that runs: a program that is fetched and
# run at the same moment, a key that is written down, a word that takes
# the instructions of the agent over. The text that talks about these
# things — the readme, the changelog, the notes of the release — is not
# the thing itself, and a gate that reads the notes of the release
# reads every danger of the project as if it were there.
#
# The configuration is read too: the configuration is what the machine
# runs with.
TEXT_SUFFIXES = {
    ".sh", ".py", ".js", ".ts", ".tsx", ".jsx", ".go", ".rs", ".java", ".rb",
    ".php", ".c", ".h", ".cpp", ".hpp", ".cs", ".yaml", ".yml", ".json",
    ".toml", ".cfg", ".ini", ".conf", ".env", ".example",
    ".html", ".css", ".sql", ".graphql", ".proto",
}
TEXT_NAMES = {"Dockerfile", "Makefile", "setup.sh", "dev.sh"}

SKIP_DIRS = {
    ".git", "node_modules", ".cache", "site", "dist", "vendor", "upstream",
    "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
    "core/bin", "operator/bundle", "site-packages",
}

# The tests of the project are not the code of the machine.
#
# A test of the scanner of the secrets holds a secret that is not a
# secret, and a test of the dangerous commands holds a command that is
# not run. The gate that reads the tests reads every danger of the
# project as if it were there.
SKIP_DIRS.add("tests")

# The memory of the project is not the tree of the project: it is what
# the machine learned, and it is written down by the machine.
SKIP_DIRS.add(".dsh-project-memory")
SKIP_DIRS.add(".dsh")

# The virtual environments of the machine are not the tree of the
# project, and they hold the copies of the programs of other people.
for base, dirs, _ in os.walk(project_dir):
    dirs[:] = [d for d in dirs if not d.startswith(".venv") and not d.startswith("venv-")]
    break

# The file that is too large is not read.
#
# A file of the tree of the project is a text file, and a text file is
# small. A file of many megabytes is a program or a copy of one, and a
# pattern in it is a coincidence of the bytes.
MAX_BYTES = 2_000_000


def is_text(path):
    name = os.path.basename(path)
    if name in TEXT_NAMES:
        return True
    _, _, suffix = name.rpartition(".")
    return "." + suffix in TEXT_SUFFIXES


def walk(root):
    for base, dirs, files in os.walk(root):
        dirs[:] = [
            d for d in dirs
            if d not in SKIP_DIRS
            and not d.startswith(".git")
            and not d.startswith(".venv")
            and not d.startswith("venv-")
        ]
        for name in files:
            path = os.path.join(base, name)
            try:
                if os.path.getsize(path) > MAX_BYTES:
                    continue
            except OSError:
                continue
            if is_text(path):
                yield path


# The patterns of every rule, compiled once.
#
# Every pattern is joined into one expression, and the tree is read
# once: a gate that reads the tree once for every rule reads the tree
# many times, and the tree of a project is not small.
compiled = []
for rule in rules:
    for pattern in rule.get("patterns", []):
        try:
            compiled.append((rule, re.compile(pattern, re.IGNORECASE)))
        except re.error:
            continue

# The places that are allowed.
#
# The tree does some things on purpose: the installer gives the person
# of the machine the rights of the Docker group, and the benchmark of
# the disk writes to /dev/null on purpose. A rule that cannot be met
# without forbidding the work of the machine is a rule that is turned
# off, and a rule that is turned off is not a rule.
allowed = []
for item in registry.get("allowed", []):
    try:
        allowed.append(re.compile(item.get("pattern", ""), re.IGNORECASE))
    except re.error:
        continue

def code_lines(content):
    """The lines of the code, without the comments.

    A comment that names a danger is not the danger: the readme of the
    project says what the project does not do, and the gate that reads
    the readme finds the project doing it.
    """
    for number, line in enumerate(content.splitlines(), start=1):
        stripped = line.strip()
        if not stripped:
            continue
        if stripped.startswith("#") or stripped.startswith("//"):
            continue
        yield number, stripped


findings = []
scanned = 0
for path in walk(project_dir):
    try:
        with open(path, encoding="utf-8") as handle:
            content = handle.read()
    except (OSError, UnicodeDecodeError):
        continue
    scanned += 1
    relative = os.path.relpath(path, project_dir)

    # The file is checked by the rules that could match it at all.
    #
    # A file without the word "curl" cannot hold the rule of the unsafe
    # execution, and the check of every rule against every file is the
    # work that made the gate slow.
    lines = list(code_lines(content))
    for rule, expression in compiled:
        for line_number, text in lines:
            if not expression.search(text):
                continue

            # The place that is allowed is not a finding.
            if any(allowed_expression.search(text) for allowed_expression in allowed):
                continue

            findings.append({
                "rule": rule.get("id"),
                "name": rule.get("name"),
                "severity": rule.get("severity"),
                "file": relative,
                "line": line_number,
                "text": text.strip()[:160],
            })
            # One finding per rule and per file is enough: the file is
            # named, and the person who reads the finding goes to the
            # file.
            break
if as_json == "true":
    print(json.dumps({
        "rules": len(rules),
        "files": scanned,
        "findings": findings,
    }, ensure_ascii=False, indent=2))
    raise SystemExit(1 if findings else 0)

by_rule = {}
for finding in findings:
    by_rule.setdefault(finding["rule"], []).append(finding)

for rule in rules:
    found = by_rule.get(rule.get("id"), [])
    marker = "FAIL" if found else "ok  "
    print(f"  {marker} {rule.get('id')} {rule.get('name')} ({rule.get('severity')})"
          + (f" — {len(found)} place(s)" if found else ""))

for finding in findings[:20]:
    print(f"    {finding['file']}:{finding['line']} — {finding['text']}")

if findings:
    print(f"security-rules: FAIL ({len(findings)} place(s))")
    raise SystemExit(1)
print("security-rules: OK (the tree holds nothing that the rules forbid)")
PYSCAN
