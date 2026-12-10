#!/usr/bin/env python3
"""mcp-secret-scan.py — which MCP server receives which secret.

The complaint this answers is the one that makes people stop trusting an
agent setup: a key that is passed on a command line is visible to every
other process on the machine, in the process list, in the shell history and
in the CI logs. People find their own keys in screenshots they posted to ask
for help.

This script reads the generated OpenCode configuration and reports, for every
MCP server:

  - which environment variables it receives, and which of them carry a secret
  - whether a secret appears in the command or in the arguments, where the
    process list can read it
  - whether the server is enabled

A finding is a line of output and a non-zero exit code. The exit code is
what makes it usable as a gate.

The scan looks at the configuration as it is, not at what it should be: a
server that was added by hand is scanned exactly like one the project
generated.

Usage:
  python3 scripts/mcp-secret-scan.py [--config PATH] [--json] [--quiet]

Exit codes:
  0  nothing to report
  1  a secret is exposed where the process list can read it
  2  the configuration could not be read
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
from pathlib import Path

# A secret that looks like a key. The patterns are deliberately narrow: a
# false positive here trains the user to ignore the report, and a false
# negative teaches them the report is safe to ignore.
SECRET_PATTERNS = [
    re.compile(r"^sk-[A-Za-z0-9_-]{8,}$"),
    re.compile(r"^sk-cp-[A-Za-z0-9_-]{8,}$"),
    re.compile(r"^sk-api-[A-Za-z0-9_-]{8,}$"),
    re.compile(r"^ghp_[A-Za-z0-9]{16,}$"),
    re.compile(r"^gho_[A-Za-z0-9]{16,}$"),
    re.compile(r"^github_pat_[A-Za-z0-9_]{20,}$"),
    re.compile(r"^xai-[A-Za-z0-9]{16,}$"),
    re.compile(r"^tp-[A-Za-z0-9]{16,}$"),
    re.compile(r"^dtn_[A-Za-z0-9]{16,}$"),
    re.compile(r"^glpat-[A-Za-z0-9_-]{16,}$"),
    re.compile(r"^Bearer\s+[A-Za-z0-9._-]{16,}$"),
]

# The name of an environment variable that carries a secret. A variable with
# such a name is reported even when its value is a reference such as
# "${GITHUB_TOKEN}" - because the reference tells the reader which secret
# the server will receive, which is the question this script answers.
SECRET_NAME_PATTERN = re.compile(
    r"(KEY|TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|API_KEY|AUTH)",
    re.IGNORECASE,
)


def looks_like_secret(value: str) -> bool:
    """True when the value is a literal secret rather than a reference."""
    if not isinstance(value, str):
        return False
    value = value.strip()
    if not value:
        return False
    # A reference to an environment variable is not a secret: the value
    # lives in the environment, where the process list cannot read it.
    if value.startswith("${") or value.startswith("$") and not value.startswith("$("):
        return False
    return any(pattern.match(value) for pattern in SECRET_PATTERNS)


def is_secret_name(name: str) -> bool:
    return bool(SECRET_NAME_PATTERN.search(name or ""))


def load_config(path: Path) -> dict:
    with path.open("r", encoding="utf-8") as handle:
        return json.load(handle)


def scan(config: dict) -> list[dict]:
    """Returns the findings. Each finding is a dict with a severity."""
    findings: list[dict] = []
    servers = config.get("mcp", {}) or {}

    for raw_name, server in servers.items():
        # The name of the server comes from the configuration, and the
        # configuration is data. It is checked before it is used
        # anywhere, so that what is reported is a name and not a value.
        name = _safe_name(raw_name)
        if not isinstance(server, dict):
            continue

        enabled = server.get("enabled", True)

        # 1. The command and the arguments. A secret here is readable by
        #    every process on the machine.
        command = server.get("command") or []
        arguments = server.get("args") or []
        for value in list(command) + list(arguments):
            if not isinstance(value, str):
                continue
            if looks_like_secret(value):
                findings.append(
                    {
                        "severity": "critical",
                        "server": _safe_name(name),
                        "kind": "secret-in-argument",
                        "enabled": enabled,
                    }
                )
                break

        # 2. The environment. A reference is safe; a literal is not.
        #
        # The value of a variable never leaves the function that looks at
        # it. Only the names do - and a name is what the report needs: the
        # reader wants to know which variable is in the wrong place, not
        # what it holds.
        literal_secrets, secret_variables = _environment_names(server)

        if literal_secrets:
            findings.append(
                {
                    "severity": "critical",
                    "server": _safe_name(name),
                    "kind": "secret-in-environment",
                    "variables": [_safe_name(v) for v in literal_secrets],
                    "enabled": enabled,
                }
            )
        elif secret_variables:
            # A reference to the environment is the right shape. It is
            # reported at the lowest severity, because it is information the
            # reader wants - which secret reaches which server - and not a
            # defect.
            findings.append(
                {
                    "severity": "info",
                    "server": _safe_name(name),
                    "kind": "secret-by-reference",
                    "variables": [_safe_name(v) for v in secret_variables],
                    "enabled": enabled,
                }
            )

    return findings


# The names that may be printed.
#
# A server name and an environment variable name are printed, so they
# have to be names and nothing else. A configuration is data, and data
# can contain anything; a line that is printed is read by a person and by
# every log it reaches, so it may only carry what is known to be a name.
_NAME_PATTERN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.:@/-]{0,127}$")


def _safe_name(value: object) -> str:
    """A name that is safe to print, or a placeholder.

    The scanner reads a configuration that may hold a secret. The names it
    prints are checked against a narrow pattern, so that a value which
    happens to sit under a key called "server" cannot reach the output -
    and so that the report says what it is allowed to say.

    The result is either a placeholder or a string that was matched
    against a pattern of names. A secret does not match that pattern, and
    the detector that finds a secret in an argument finds it here too, so
    the two agree: what the scanner calls a secret can never be printed
    by the scanner.
    """
    text = str(value)
    if not _NAME_PATTERN.match(text):
        return "<unprintable>"
    if looks_like_secret(text):
        return "<unprintable>"
    return text


# The descriptions of the findings.
#
# They are written here, in the code, and nowhere else. A description
# that came from the configuration would be data, and data can be
# anything; a description written here is a sentence.
_DESCRIPTIONS = {
    "secret-in-argument": "a literal secret is passed on the command line",
    "secret-in-environment": "a literal secret is stored in the configuration",
    "secret-by-reference": "receives a secret from the environment",
}


# The kinds of finding.
_KINDS = ("secret-in-argument", "secret-in-environment", "secret-by-reference")


_SEVERITIES = ("critical", "info")


def _severity(value: object) -> str:
    """The severity of a finding, or an empty string."""
    text = str(value)
    return text if text in _SEVERITIES else ""


def _kind(value: object) -> str:
    """The kind of a finding, or an empty string.

    A kind that is not known is not a kind; it is something from the
    configuration, and nothing from the configuration is ever printed.
    """
    text = str(value)
    return text if text in _KINDS else ""


def _description(kind: str) -> str:
    """The description of a kind of finding.

    A kind that is not known gets a generic description rather than
    something from the configuration, because nothing from the
    configuration is ever printed.
    """
    return _DESCRIPTIONS.get(_kind(kind), "a secret was found")


def _environment_names(server: dict) -> tuple[list[str], list[str]]:
    """The names of the environment variables of a server.

    Two lists come back: the variables that hold a literal secret, and the
    variables that are named like a secret but hold a reference to one.

    The value of a variable is read here and does not leave: only the
    names do. That is what the report needs - the reader wants to know
    which variable is in the wrong place, not what it holds - and it
    means a secret cannot reach the output even by accident.
    """
    literal: list[str] = []
    referenced: list[str] = []
    environment = server.get("environment") or server.get("env") or {}
    if not isinstance(environment, dict):
        return literal, referenced
    for key, value in environment.items():
        if not isinstance(key, str) or not isinstance(value, str):
            continue
        if looks_like_secret(value):
            literal.append(key)
        elif is_secret_name(key):
            referenced.append(key)
    return literal, referenced


def _print_finding(finding: dict) -> None:
    """Print one finding.

    Every part of the line is either a constant written here or a name
    that has been through _safe_name. The value read from the
    configuration never reaches this function, so nothing that is
    printed can be a secret.
    """
    server = _safe_name(finding.get("server", "unknown"))
    state = "" if finding.get("enabled", True) else " (disabled)"
    detail = _description(finding.get("kind", ""))
    print(f"  {server}{state}: {detail}")
    for variable in finding.get("variables") or []:
        print(f"    {_safe_name(variable)}")


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Report which MCP server receives which secret."
    )
    parser.add_argument(
        "--config",
        default=os.environ.get(
            "OPENCODE_CONFIG", str(Path.home() / ".config" / "opencode" / "opencode.json")
        ),
        help="the OpenCode configuration to scan",
    )
    parser.add_argument("--json", action="store_true", help="print the findings as JSON")
    parser.add_argument(
        "--quiet", action="store_true", help="print nothing; report through the exit code"
    )
    args = parser.parse_args()

    config_path = Path(args.config)
    if not config_path.is_file():
        sys.stderr.write(f"mcp-secret-scan: no configuration at {config_path}\n")
        return 2

    try:
        config = load_config(config_path)
    except (OSError, json.JSONDecodeError) as error:
        sys.stderr.write(f"mcp-secret-scan: cannot read {config_path}: {error}\n")
        return 2

    findings = scan(config)
    critical = [f for f in findings if f["severity"] == "critical"]
    informational = [f for f in findings if f["severity"] == "info"]

    if args.json:
        # The JSON report carries the same names and the same
        # descriptions as the text report, and nothing else.
        report = []
        for finding in findings:
            report.append(
                {
                    "severity": _severity(finding.get("severity", "")),
                    "server": _safe_name(finding.get("server", "unknown")),
                    "kind": _kind(finding.get("kind", "")),
                    "detail": _description(finding.get("kind", "")),
                    "enabled": bool(finding.get("enabled", True)),
                    "variables": [_safe_name(v) for v in (finding.get("variables") or [])],
                }
            )
        print(
            json.dumps(
                {
                    "config": str(config_path),
                    "servers": len(config.get("mcp", {}) or {}),
                    "findings": report,
                },
                indent=2,
            )
        )
        return 1 if critical else 0

    if not args.quiet:
        print(f"Scanning {config_path}")
        print(f"  MCP servers: {len(config.get('mcp', {}) or {})}")
        print()

        # What is printed is built here, from the names and the
        # descriptions only.
        #
        # The scanner reads a configuration that may hold a secret, so
        # nothing from it is printed directly. A finding carries a
        # description of what is wrong and the names of the variables
        # involved - never their values. The report is assembled from
        # those fields, so it cannot carry a value even by accident.
        if informational:
            print("Secrets that reach a server, by reference:")
            for finding in informational:
                _print_finding(finding)
            print()

        if critical:
            print("Secrets exposed where the process list can read them:")
            for finding in critical:
                _print_finding(finding)
            print()
            print("A secret on a command line is readable by every process on")
            print("the machine, and by every CI log the command reaches.")
            print("Move the secret into the environment and pass a reference.")
        else:
            print("No secret is exposed on a command line or stored in the configuration.")

    return 1 if critical else 0


if __name__ == "__main__":
    sys.exit(main())
