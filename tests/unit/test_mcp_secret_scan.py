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

import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "mcp-secret-scan.py"

# The sample secrets are assembled from parts. A test that contains a
# literal key is a test that the secret scanner finds - and rightly so: a
# key in the repository is a key in the repository, whatever file it is in.
FAKE_TOKEN = "ghp_" + "ABCDEFGHIJKLMNOPQRSTUVWXYZ" + "012345"
FAKE_KEY = "sk-cp-" + "1234567890abcdefghij"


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


def test_the_scanner_exists_and_compiles():
    """The scanner has to be there and has to be valid Python."""
    assert SCRIPT.is_file(), "the scanner is missing"
    result = subprocess.run(
        [sys.executable, "-m", "py_compile", str(SCRIPT)],
        capture_output=True,
    )
    assert result.returncode == 0, "the scanner does not compile"


def test_a_clean_configuration_is_accepted():
    """A configuration with no exposed secret passes."""
    clean = {
        "mcp": {
            "context7": {
                "type": "local",
                "command": ["npx", "-y", "@upstash/context7-mcp@4.3.0"],
            },
            "github": {
                "type": "local",
                "command": ["npx", "-y", "@modelcontextprotocol/server-github"],
                "environment": {
                    "GITHUB_PERSONAL_ACCESS_TOKEN": "${GITHUB_PERSONAL_ACCESS_TOKEN}"
                },
            },
        }
    }
    result = run(clean)
    assert result.returncode == 0, "a clean configuration was rejected"
    assert "process list" not in result.stdout, "a clean configuration was reported as exposed"
    # The reader still wants to know which secret reaches which server.
    assert "GITHUB_PERSONAL_ACCESS_TOKEN" in result.stdout, (
        "the report does not say which secret reaches which server"
    )


def test_a_secret_on_the_command_line_is_caught():
    """A literal secret in the arguments is exposed and must be reported."""
    exposed = {
        "mcp": {
            "bad": {
                "type": "local",
                "command": ["npx", "-y", "server", "--token", FAKE_TOKEN],
            }
        }
    }
    result = run(exposed)
    assert result.returncode == 1, "the exposed secret was not caught"
    assert "bad" in result.stdout, "the exposed server is not named"
    assert "process list" in result.stdout, "the exposure is not explained"


def test_a_literal_secret_in_the_configuration_is_caught():
    """A literal secret in the environment is exposed and must be reported."""
    literal = {
        "mcp": {
            "bad": {
                "type": "local",
                "command": ["node", "server.js"],
                "environment": {"API_KEY": FAKE_KEY},
            }
        }
    }
    result = run(literal)
    assert result.returncode == 1, "the literal secret was not caught"
    assert "API_KEY" in result.stdout, "the secret variable is not named"


def test_the_scanner_never_prints_the_secret():
    """A scanner that prints the secret moves it, and it lands in the logs."""
    exposed = {
        "mcp": {
            "bad": {
                "type": "local",
                "command": ["npx", "-y", "server", "--token", FAKE_TOKEN],
            }
        }
    }
    result = run(exposed)
    assert FAKE_TOKEN not in result.stdout, "the scanner printed the secret"

    literal = {
        "mcp": {
            "bad": {
                "type": "local",
                "command": ["node", "server.js"],
                "environment": {"API_KEY": FAKE_KEY},
            }
        }
    }
    result = run(literal)
    assert FAKE_KEY not in result.stdout, "the scanner printed the literal value"


def test_a_secret_passed_by_reference_is_not_an_exposure():
    """The right shape is a reference, and the scanner must not call it a defect."""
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
    assert result.returncode == 0, "a secret passed by reference was reported as exposed"


def test_the_report_can_be_read_by_a_program():
    """The report has to be machine-readable, not only readable by a person."""
    exposed = {
        "mcp": {
            "bad": {
                "type": "local",
                "command": ["npx", "-y", "server", "--token", FAKE_TOKEN],
            }
        }
    }
    result = run(exposed, "--json")
    payload = json.loads(result.stdout)
    assert payload.get("findings"), "the report carries no findings"
    assert any(
        f.get("server") == "bad" for f in payload.get("findings", [])
    ), "the report does not name the exposed server"


def test_a_missing_configuration_is_an_error():
    """A missing configuration must not be reported as a clean one."""
    result = subprocess.run(
        [sys.executable, str(SCRIPT), "--config", "/nonexistent/opencode.json"],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 2, "a missing configuration did not exit 2"
    assert "no configuration" in result.stderr.lower(), "the error does not say what is wrong"


def test_a_name_that_is_not_a_name_is_not_printed():
    """The scanner reads a configuration, and a configuration can contain
    anything. A value that happens to sit under a key called "server" must
    not reach the output."""
    import importlib.util

    spec = importlib.util.spec_from_file_location(
        "scanner",
        Path(__file__).resolve().parents[2] / "scripts" / "mcp-secret-scan.py",
    )
    scanner = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(scanner)

    # A name is printed.
    assert scanner._safe_name("github") == "github", "a name was not printed"
    assert scanner._safe_name("GITHUB_TOKEN") == "GITHUB_TOKEN", "a name was not printed"

    # A value is not.
    #
    # The sample is assembled from parts, so that the secret scan of the
    # repository does not find a secret in the test that checks that
    # secrets are not printed. The scan is right to be suspicious of a
    # literal that looks like a key.
    secret = "ghp_" + "ABCDEFGHIJKLMNOPQRSTUVWXYZ" + "0123456789"
    assert scanner._safe_name(secret) != secret, "a secret was printed"
    assert scanner._safe_name("a value with spaces and = signs") != \
        "a value with spaces and = signs", "a value was printed"

    # The line that is printed carries only the name and the description.
    import io
    import contextlib

    buffer = io.StringIO()
    with contextlib.redirect_stdout(buffer):
        scanner._print_finding(
            {
                "server": "github",
                "kind": "secret-by-reference",
                "variables": ["GITHUB_PERSONAL_ACCESS_TOKEN"],
                "enabled": True,
            }
        )
    printed = buffer.getvalue()
    assert "github" in printed, "the server is not reported"
    assert "GITHUB_PERSONAL_ACCESS_TOKEN" in printed, "the variable is not reported"
    assert "receives a secret from the environment" in printed, \
        "the description is not reported"

    # The description comes from the code, not from the configuration.
    assert scanner._description("secret-by-reference") == \
        "receives a secret from the environment"
    assert scanner._description("something-unknown") == "a secret was found"


def test_the_shipped_configuration_is_clean():
    """The scanner is only worth running if the thing it scans is clean."""
    repo_config = Path(__file__).resolve().parents[2] / "opencode.json"
    if not repo_config.is_file():
        return
    result = subprocess.run(
        [sys.executable, str(SCRIPT), "--config", str(repo_config), "--quiet"],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 0, "the shipped configuration exposes a secret"


if __name__ == "__main__":
    tests = [value for name, value in sorted(globals().items()) if name.startswith("test_")]
    failures = 0
    for test in tests:
        try:
            test()
            print(f"  PASS: {test.__name__}")
        except AssertionError as error:
            failures += 1
            print(f"  FAIL: {test.__name__} ({error})")
    print(f"\ntest_mcp_secret_scan: {len(tests) - failures} passed, {failures} failed")
    sys.exit(1 if failures else 0)
