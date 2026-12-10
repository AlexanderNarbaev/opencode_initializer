#!/usr/bin/env python3
"""tests/unit/test_decision_trace.py — the answer to "why did the agent do
that?".

The complaint this answers: "the agent is a black box. It ran, it changed
things, and I cannot tell what it decided or why."

The machine records two halves of the story in two places: the token
tracker writes every call (session, agent, model, provider, tokens, cost),
and the governance plugin writes every tool (what was called, with what
arguments, what came back, whether it was blocked).

Neither half says what the agent was *doing*. The answer is in the join.

The properties:

  - The two halves are joined by the session they belong to.
  - A session is reported with the agent, the model, the provider, the
    tools and the cost.
  - The tool calls are reported in order, with their status.
  - A blocked call is reported as blocked, with the reason.
  - A truncated record does not break the report: an append-only file
    that is being written while it is read can end mid-line.
  - Nothing is written: the tool is a read-only report.
"""

import json
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "decision-trace.py"


def write_jsonl(path: Path, records: list[dict], truncate_last: bool = False) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    lines = [json.dumps(record) for record in records]
    body = "\n".join(lines)
    if truncate_last:
        body += "\n" + json.dumps({"sessionId": "ses_broken"})[:20]
    path.write_text(body + "\n")


def build_machine(root: Path) -> tuple[Path, Path]:
    """A machine with a token tracker and a governance audit."""
    tokens = root / "opencode" / "logs" / "token-tracker" / "tokens.jsonl"
    audit = root / "opencode" / "audit" / "audit.jsonl"

    write_jsonl(
        tokens,
        [
            {
                "sessionId": "ses_one", "agent": "build",
                "model": "MiniMax-M3.1-Flash", "provider": "minimax-coding-plan",
                "input": 1000, "output": 200, "cost": 0.0123, "_ts": 1000,
            },
            {
                "sessionId": "ses_one", "agent": "build",
                "model": "MiniMax-M3.1-Flash", "provider": "minimax-coding-plan",
                "input": 500, "output": 100, "cost": 0.0057, "_ts": 2000,
            },
            {
                "sessionId": "ses_two", "agent": "plan",
                "model": "deepseek-flash", "provider": "deepseek",
                "input": 300, "output": 50, "cost": 0.0011, "_ts": 3000,
            },
        ],
    )

    write_jsonl(
        audit,
        [
            {"event": "plugin.load", "details": {"directory": "/tmp"}},
            {
                "event": "tool.execute.before",
                "details": {"tool": "read", "sessionID": "ses_one", "id": "call_1"},
            },
            {
                "event": "tool.execute.after",
                "details": {
                    "tool": "read", "sessionID": "ses_one", "id": "call_1",
                    "status": "completed",
                },
            },
            {
                "event": "tool.execute.before",
                "details": {"tool": "shell", "sessionID": "ses_one", "id": "call_2"},
            },
            {
                "event": "tool.blocked",
                "details": {
                    "tool": "shell", "sessionID": "ses_one", "id": "call_2",
                    "why": "a dangerous command", "command": "rm -rf /",
                },
            },
            {
                "event": "tool.execute.before",
                "details": {"tool": "grep", "sessionID": "ses_two", "id": "call_3"},
            },
        ],
    )
    return tokens, audit


def run_trace(root: Path, *args: str) -> subprocess.CompletedProcess:
    env = {
        "HOME": str(root),
        "PATH": "/usr/bin:/bin:/usr/local/bin",
        "OPENCODE_AUDIT_DIR": str(root / "opencode" / "audit"),
        "OPENCODE_TOKEN_LOG": str(root / "opencode" / "logs" / "token-tracker" / "tokens.jsonl"),
        "OPENCODE_SESSION_LOG": str(root / "opencode" / "logs" / "token-tracker" / "sessions.jsonl"),
    }
    return subprocess.run(
        [sys.executable, str(SCRIPT), *args],
        capture_output=True,
        text=True,
        env=env,
        timeout=60,
    )


def test_the_tool_exists_and_compiles():
    """The tool has to be there and has to be valid Python."""
    assert SCRIPT.is_file(), "the trace tool is missing"
    result = subprocess.run(
        [sys.executable, "-m", "py_compile", str(SCRIPT)], capture_output=True
    )
    assert result.returncode == 0, "the trace tool does not compile"


def test_the_two_halves_are_joined_by_the_session():
    """The point of the tool: the calls and the tools meet."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        build_machine(root)
        result = run_trace(root, "--json")
        assert result.returncode == 0, f"the report failed: {result.stderr}"
        payload = json.loads(result.stdout)
        one = next(s for s in payload if s["id"] == "ses_one")
        assert one["tools"] == 3, f"expected three tool calls, got {one['tools']}"


def test_a_session_reports_the_who_and_the_how_much():
    """The agent, the model, the provider, the cost."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        build_machine(root)
        result = run_trace(root, "--json")
        payload = json.loads(result.stdout)
        one = next(s for s in payload if s["id"] == "ses_one")
        assert one["agents"] == ["build"], f"wrong agents: {one['agents']}"
        assert one["providers"] == ["minimax-coding-plan"], f"wrong providers: {one['providers']}"
        assert one["calls"] == 2, f"wrong call count: {one['calls']}"
        # The two calls of the session.
        assert abs(one["cost"] - 0.018) < 0.0001, f"wrong cost: {one['cost']}"
        assert one["tokens"] == 1800, f"wrong token count: {one['tokens']}"


def test_the_tool_calls_are_reported_with_their_status():
    """What it did, and how it went."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        build_machine(root)
        result = run_trace(root, "--session", "ses_one")
        assert result.returncode == 0, f"the report failed: {result.stderr}"
        output = result.stdout
        assert "read" in output, "the tool calls are not reported"
        assert "completed" in output, "the status is not reported"


def test_a_blocked_call_is_reported_as_blocked():
    """A refusal is the most interesting thing in the trace."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        build_machine(root)
        result = run_trace(root, "--session", "ses_one")
        output = result.stdout
        assert "refused" in output, "the blocked call is not reported"
        assert "dangerous command" in output, "the reason is not reported"


def test_the_sessions_do_not_mix():
    """Two sessions are two sessions."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        build_machine(root)
        result = run_trace(root, "--json")
        payload = json.loads(result.stdout)
        two = next(s for s in payload if s["id"] == "ses_two")
        assert two["tools"] == 1, f"the tool calls leaked between sessions: {two['tools']}"
        assert two["agents"] == ["plan"], f"wrong agents: {two['agents']}"


def test_a_truncated_record_does_not_break_the_report():
    """An append-only file that is being written can end mid-line."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        tokens, audit = build_machine(root)
        write_jsonl(
            tokens,
            [
                {
                    "sessionId": "ses_one", "agent": "build",
                    "model": "MiniMax-M3.1-Flash", "provider": "minimax-coding-plan",
                    "input": 10, "output": 5, "cost": 0.001, "_ts": 1000,
                }
            ],
            truncate_last=True,
        )
        result = run_trace(root, "--json")
        assert result.returncode == 0, "a truncated record broke the report"


def test_the_report_writes_nothing():
    """It is a report, not a mutation."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        tokens, audit = build_machine(root)
        before = (tokens.read_bytes(), audit.read_bytes())
        listing = sorted(p for p in root.rglob("*") if p.is_file())
        run_trace(root, "--json")
        run_trace(root, "--session", "ses_one")
        run_trace(root, "--cost")
        after = (tokens.read_bytes(), audit.read_bytes())
        assert before == after, "the report changed the records"
        assert listing == sorted(p for p in root.rglob("*") if p.is_file()), \
            "the report created a file"


def test_the_spend_per_route_is_reported():
    """The cost, per route: which way is expensive."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        build_machine(root)
        result = run_trace(root, "--cost", "--json")
        assert result.returncode == 0, f"the report failed: {result.stderr}"
        payload = json.loads(result.stdout)
        route = "minimax-coding-plan/MiniMax-M3.1-Flash"
        assert route in payload, f"the route is missing: {list(payload)}"
        assert payload[route]["calls"] == 2, "wrong call count for the route"


def test_a_machine_with_no_records_says_so():
    """No records is not a crash."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        result = run_trace(root)
        assert result.returncode == 1, "an empty machine did not report the absence"
        assert "no records" in result.stderr.lower(), "the absence is not explained"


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
    print(f"\ntest_decision_trace: {len(tests) - failures} passed, {failures} failed")
    sys.exit(1 if failures else 0)
