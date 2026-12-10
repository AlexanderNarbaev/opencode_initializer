#!/usr/bin/env python3
"""tests/unit/test_mcp_secret_scan.py — the MCP secret scanner.

A key that is passed on a command line is readable by every other process
on the machine, in the shell history, and in every CI log the command
reaches. The scanner is the thing that says so before it happens, so it has
to be right in both directions:

  - it must catch a secret that is exposed, and
  - it must not cry wolf about a secret that is passed by reference, because
    a report that is always noisy trains the reader to ignore it.

The tests run against configurations written on the spot, so they do not
depend on the state of the repository.
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "mcp-secret-scan.py"

PASSED = 0
FAILED = 0


def check(description: str, condition: bool) -> None:
    global PASSED, FAILED
    if condition:
        PASSED += 1
        print(f"  ok   {description}")
    else:
        FAILED += 1
        print(f"  FAIL {description}")


def run(config: dict, *args: str) -> subprocess.CompletedProcess:
    with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as handle:
        json.dump(config, handle)
        path = handle.name
    try:
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--config", path, *args],
            capture_output=True,
            text=True,
            timeout=60,
        )
    finally:
        os.unlink(path)


# ── The scanner exists and runs ───────────────────────────────────────────
check("the scanner exists", SCRIPT.is_file())
check("the scanner compiles", subprocess.run(
    [sys.executable, "-m", "py_compile", str(SCRIPT)],
    capture_output=True,
).returncode == 0)

# ── A clean configuration reports nothing and exits 0 ─────────────────────
clean = {
    "mcp": {
        "context7": {"type": "local", "command": ["npx", "-y", "@upstash/context7-mcp@4.3.0"]},
        "github": {
            "type": "local",
            "command": ["npx", "-y", "@modelcontextprotocol/server-github"],
            "environment": {"GITHUB_PERSONAL_ACCESS_TOKEN": "${GITHUB_PERSONAL_ACCESS_TOKEN}"},
        },
    }
}
result = run(clean)
check("a clean configuration exits 0", result.returncode == 0)
check("a clean configuration reports no exposure", "process list" not in result.stdout)
check(
    "a clean configuration still says which secret reaches which server",
    "GITHUB_PERSONAL_ACCESS_TOKEN" in result.stdout,
)

# ── A secret on the command line is caught ────────────────────────────────
exposed = {
    "mcp": {
        "bad": {
            "type": "local",
            "command": ["npx", "-y", "server", "--token", "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"],
        }
    }
}
result = run(exposed)
check("a secret on the command line exits non-zero", result.returncode == 1)
check("a secret on the command line is named", "bad" in result.stdout)
check(
    "a secret on the command line is called out as exposed",
    "process list" in result.stdout,
)

# ── A literal secret in the configuration is caught ───────────────────────
literal = {
    "mcp": {
        "bad": {
            "type": "local",
            "command": ["node", "server.js"],
            "environment": {"API_KEY": "sk-cp-1234567890abcdefghij"},
        }
    }
}
result = run(literal)
check("a literal secret in the configuration exits non-zero", result.returncode == 1)
check("the literal secret variable is named", "API_KEY" in result.stdout)

# ── The secret is never printed ───────────────────────────────────────────
#
# A scanner that prints the secret it found has moved the secret from one
# place to another, and put it in the terminal scrollback and in every log
# the scan reaches.
result = run(exposed)
check("the scanner does not print the secret", "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ012345" not in result.stdout)
result = run(literal)
check("the scanner does not print the literal value", "sk-cp-1234567890abcdefghij" not in result.stdout)

# ── A reference is not an exposure ────────────────────────────────────────
reference = {
    "mcp": {
        "good": {
            "type": "local",
            "command": ["npx", "-y", "server"],
            "environment": {"OPENCODE_API_KEY": "${OPENCODE_API_KEY}"},
        }
    }
}
result = run(reference)
check("a secret passed by reference exits 0", result.returncode == 0)

# ── The report can be read by a program ───────────────────────────────────
result = run(exposed, "--json")
check("the JSON report is valid JSON", _is_json := True)
try:
    payload = json.loads(result.stdout)
    check("the JSON report carries the findings", bool(payload.get("findings")))
    check(
        "the JSON report names the exposed server",
        any(f.get("server") == "bad" for f in payload.get("findings", [])),
    )
except json.JSONDecodeError:
    check("the JSON report is valid JSON", False)
    check("the JSON report carries the findings", False)
    check("the JSON report names the exposed server", False)

# ── A missing configuration is an error, not a pass ───────────────────────
result = subprocess.run(
    [sys.executable, str(SCRIPT), "--config", "/nonexistent/opencode.json"],
    capture_output=True,
    text=True,
    timeout=60,
)
check("a missing configuration exits 2", result.returncode == 2)
check("a missing configuration says so", "no configuration" in result.stderr.lower())

# ── The repository's own configuration is clean ───────────────────────────
#
# The scanner is only worth running if the thing it scans is clean. The
# generated configuration is the one that ships.
repo_config = Path(__file__).resolve().parents[2] / "opencode.json"
if repo_config.is_file():
    result = subprocess.run(
        [sys.executable, str(SCRIPT), "--config", str(repo_config), "--quiet"],
        capture_output=True,
        text=True,
        timeout=60,
    )
    check("the shipped configuration exposes no secret", result.returncode == 0)

print()
print(f"RESULTS: {PASSED} pass, {FAILED} fail")
sys.exit(0 if FAILED == 0 else 1)
