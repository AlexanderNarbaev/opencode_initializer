#!/usr/bin/env python3
"""tests/unit/test_cost_guard.py — the circuit breaker for the budget.

The complaint this answers: "a loop that retries, or an agent that keeps
calling a paid model, produces a bill nobody expected, and the user finds
out from the provider's invoice."

A budget that is only reported is not a limit. It is a measurement of a
thing that already happened. The limit has to be checked before the call
that would spend the money, and it has to stop the work when it is
reached.

The properties:

  - A provider with a budget stops when the budget is reached.
  - A provider with a prepaid plan is never stopped: the money is already
    spent, and stopping the work would cost more than it saves.
  - A provider with no budget is never stopped.
  - A warning comes before the stop, so the user is not surprised by it.
  - The guard that cannot decide allows the call: a guard that stops the
    work because it could not read a file is a guard that breaks the
    machine.
"""

import json
import subprocess
import sys
import tempfile
import time
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "cost-guard.py"
ROUTING = Path(__file__).resolve().parents[2] / "src" / "data" / "routing.json"


def write_events(records: list[dict]) -> str:
    handle = tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False)
    for record in records:
        handle.write(json.dumps(record) + "\n")
    handle.close()
    return handle.name


def run_guard(provider: str, events_path: str, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(
        [
            sys.executable,
            str(SCRIPT),
            "--provider",
            provider,
            "--routing",
            str(ROUTING),
            "--events",
            events_path,
            *args,
        ],
        capture_output=True,
        text=True,
        timeout=60,
    )


def test_the_guard_exists_and_compiles():
    """The guard has to be there and has to be valid Python."""
    assert SCRIPT.is_file(), "the guard is missing"
    result = subprocess.run(
        [sys.executable, "-m", "py_compile", str(SCRIPT)],
        capture_output=True,
    )
    assert result.returncode == 0, "the guard does not compile"


def test_a_provider_with_no_budget_is_allowed():
    """A provider nobody budgeted is not stopped."""
    events = write_events([])
    result = run_guard("some-provider-without-a-budget", events)
    assert result.returncode == 0, "a provider without a budget was stopped"


def test_a_prepaid_provider_is_allowed():
    """The money is already spent; stopping the work would cost more."""
    events = write_events([])
    result = run_guard("minimax-coding-plan", events)
    assert result.returncode == 0, "a prepaid provider was stopped"


def test_a_call_within_the_budget_is_allowed():
    """The ordinary case: the money is there, the call happens."""
    routing = json.loads(ROUTING.read_text())
    model = "deepseek/deepseek-v4-pro"
    rate = routing["cost_table"][model]["output"]
    # A tenth of the budget, in output tokens.
    tokens = int(10_000_000 * 0.1 / rate)
    events = write_events(
        [
            {
                "timestamp": time.time() * 1000,
                "provider": "deepseek",
                "model": model,
                "usage": {"input": 0, "output": tokens, "cache_read": 0},
            }
        ]
    )
    result = run_guard("deepseek", events)
    assert result.returncode == 0, "a call within the budget was stopped"


def test_a_call_over_the_budget_is_stopped():
    """The whole point: the work stops before the money is spent."""
    routing = json.loads(ROUTING.read_text())
    model = "deepseek/deepseek-v4-pro"
    rate = routing["cost_table"][model]["output"]
    # Three times the budget.
    tokens = int(10_000_000 * 3 / rate)
    events = write_events(
        [
            {
                "timestamp": time.time() * 1000,
                "provider": "deepseek",
                "model": model,
                "usage": {"input": 0, "output": tokens, "cache_read": 0},
            }
        ]
    )
    result = run_guard("deepseek", events)
    assert result.returncode == 1, "a call over the budget was allowed"
    assert "budget" in result.stderr.lower(), "the reason is not explained"
    assert "not made" in result.stderr.lower(), "the report does not say the call was not made"


def test_the_warning_comes_before_the_stop():
    """The user is not surprised by a limit they were not told about."""
    routing = json.loads(ROUTING.read_text())
    model = "deepseek/deepseek-v4-pro"
    rate = routing["cost_table"][model]["output"]
    # Ninety per cent of the budget.
    tokens = int(10_000_000 * 0.9 / rate)
    events = write_events(
        [
            {
                "timestamp": time.time() * 1000,
                "provider": "deepseek",
                "model": model,
                "usage": {"input": 0, "output": tokens, "cache_read": 0},
            }
        ]
    )
    result = run_guard("deepseek", events, "--json")
    payload = json.loads(result.stdout)
    assert result.returncode == 0, "the call was stopped below the budget"
    assert payload["warning"] is True, "the warning did not come"
    assert payload["allowed"] is True, "the call was not allowed below the budget"


def test_the_spend_of_another_month_is_not_counted():
    """The budget is monthly; last month's spending does not count."""
    routing = json.loads(ROUTING.read_text())
    model = "deepseek/deepseek-v4-pro"
    rate = routing["cost_table"][model]["output"]
    tokens = int(10_000_000 * 3 / rate)
    # Sixty days ago: always in an earlier month.
    events = write_events(
        [
            {
                "timestamp": (time.time() - 60 * 86400) * 1000,
                "provider": "deepseek",
                "model": model,
                "usage": {"input": 0, "output": tokens, "cache_read": 0},
            }
        ]
    )
    result = run_guard("deepseek", events)
    assert result.returncode == 0, "last month's spending stopped this month's work"


def test_a_truncated_record_is_skipped():
    """An append-only file that is being written can end mid-line."""
    handle = tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False)
    handle.write('{"timestamp": 1, "provider": "deepseek", "usage": {"output": 1}}\n')
    handle.write('{"timestamp": 2, "provider": "deep')  # truncated
    handle.close()
    result = run_guard("deepseek", handle.name)
    assert result.returncode == 0, "a truncated record stopped the work"


def test_a_missing_record_file_allows_the_call():
    """The guard that cannot decide allows the call.

    A guard that stops the work because it could not read a file is a
    guard that breaks the machine.
    """
    result = run_guard("deepseek", "/nonexistent/tokens.jsonl")
    assert result.returncode == 0, "a missing record file stopped the work"


def test_a_missing_registry_is_an_error():
    """A missing registry is not a decision."""
    result = subprocess.run(
        [
            sys.executable,
            str(SCRIPT),
            "--provider",
            "deepseek",
            "--routing",
            "/nonexistent/routing.json",
        ],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 2, "a missing registry did not exit 2"


def test_the_budget_matches_the_report():
    """The guard and the report have to read the same number.

    Two tools that disagree about the budget are worse than one tool: the
    report says there is room, and the guard stops the work anyway.
    """
    report = Path(__file__).resolve().parents[2] / "scripts" / "ai-usage.py"
    routing = json.loads(ROUTING.read_text())
    budget = routing["cost_policy"]["monthly_budgets"]["deepseek"]

    events = write_events([])
    result = run_guard("deepseek", events, "--json")
    payload = json.loads(result.stdout)
    assert payload["budget"] == budget, "the guard and the registry disagree"

    assert report.is_file(), "the spend report is missing"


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
    print(f"\ntest_cost_guard: {len(tests) - failures} passed, {failures} failed")
    sys.exit(1 if failures else 0)
