#!/usr/bin/env python3
"""The budget is checked, and the limit is real when it is reached.

The guard answers one question — "may this call happen?" — and it
answers it by reading the record of the spend. The check used to read
that record as if it held a "usage" object with the counters of the
tokens, and the model was looked up in the table of the costs by its
name alone. The record holds the counters at the top level, and the
table names the model with its provider: so the cost of every record
was zero, and a budget of ten dollars was never reached.

And the check was never made before the call. It was a question that
was asked in the diagnostics and nowhere else. Now the limit is a
policy of the provider, which is what OpenCode enforces, and the
policy of the global configuration outranks the policy of a project.
"""
import json
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

PROJECT_ROOT = pathlib.Path(__file__).resolve().parents[2]
GUARD = PROJECT_ROOT / "scripts" / "cost-guard.py"
ROUTING = PROJECT_ROOT / "src" / "data" / "routing.json"

PASSED = 0
FAILED = 0


def passed(message):
    global PASSED
    PASSED += 1
    print(f"  PASS: {message}")


def failed(message):
    global FAILED
    FAILED += 1
    print(f"  FAIL: {message}")


def check(condition, message):
    if condition:
        passed(message)
    else:
        failed(message)


def read_config(path):
    raw = path.read_text()
    raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
    raw = re.sub(r"/\*[\s\S]*?\*/", "", raw)
    return json.loads(raw)


def run_guard(args):
    return subprocess.run(
        [sys.executable, str(GUARD)] + args,
        capture_output=True, text=True, cwd=str(PROJECT_ROOT),
    )


def main():
    print("=== The budget is checked ===")

    check(GUARD.is_file(), "the guard exists")

    # ── The cost of a record is read ───────────────────────────────────────
    # The record of the tracker holds the counters of the tokens at the
    # top level, and the table of the costs names the model with its
    # provider.
    events = pathlib.Path(tempfile.mkdtemp(prefix="cost-guard.")) / "events.jsonl"
    events.write_text(json.dumps({
        "provider": "deepseek",
        "model": "deepseek-v4-pro",
        "input": 1000,
        "output": 100,
        "cost": 0.5,
    }) + "\n")

    routing = json.loads(ROUTING.read_text())
    routing_path = events.parent / "routing.json"
    routing_path.write_text(json.dumps(routing))

    result = run_guard(["--provider", "deepseek", "--routing", str(routing_path),
                        "--events", str(events), "--json"])
    verdict = json.loads(result.stdout)
    check(abs(verdict["spent"] - 0.5) < 1e-6,
          f"the cost of the record is read ({verdict['spent']})")

    # ── A record without a cost is counted from the table ─────────────────
    events.write_text(json.dumps({
        "provider": "deepseek",
        "model": "deepseek-v4-pro",
        "input": 1000,
        "output": 100,
    }) + "\n")
    result = run_guard(["--provider", "deepseek", "--routing", str(routing_path),
                        "--events", str(events), "--json"])
    verdict = json.loads(result.stdout)
    check(verdict["spent"] > 0,
          f"a record without a cost is counted from the table ({verdict['spent']})")

    # ── The limit is written into the configuration ───────────────────────
    config = events.parent / "opencode.json"
    config.write_text("// the header of the file\n" + json.dumps({
        "policies": [
            {"action": "provider.use", "resource": "*", "effect": "deny"},
            {"action": "provider.use", "resource": "deepseek", "effect": "allow"},
        ],
    }, indent=2) + "\n")

    # A budget that is reached.
    routing["cost_policy"]["monthly_budgets"]["deepseek"] = 0.0000001
    routing_path.write_text(json.dumps(routing))

    result = run_guard(["--provider", "deepseek", "--routing", str(routing_path),
                        "--events", str(events), "--config", str(config), "--apply"])
    check(result.returncode != 0, "the guard refuses the call when the budget is reached")

    data = read_config(config)
    limits = [p for p in data.get("policies", [])
              if p.get("action") == "provider.use" and p.get("resource") == "deepseek"
              and p.get("effect") == "deny"]
    check(len(limits) == 1, "the limit is written as a denial of the provider")

    # The statements that were there before are still there: the
    # denial of every provider, and the allowance of the one that is
    # measured.
    wildcard = [p for p in data.get("policies", [])
                if p.get("action") == "provider.use" and p.get("resource") == "*"
                and p.get("effect") == "deny"]
    allowance = [p for p in data.get("policies", [])
                 if p.get("action") == "provider.use" and p.get("resource") == "deepseek"
                 and p.get("effect") == "allow"]
    check(len(wildcard) == 1, "the denial of every provider is not touched")
    check(len(allowance) == 1, "the allowance of the provider is not touched")

    # The denial of the provider comes after the others, because the
    # last matching statement wins.
    provider_statements = [p for p in data.get("policies", [])
                           if p.get("action") == "provider.use"
                           and p.get("resource") == "deepseek"]
    check(provider_statements[-1].get("effect") == "deny",
          "the denial of the provider comes last")
    check(config.read_text().startswith("//"), "the header of the file is kept")

    # ── The limit is taken away when the budget is not reached ────────────
    routing["cost_policy"]["monthly_budgets"]["deepseek"] = 10.0
    routing_path.write_text(json.dumps(routing))

    run_guard(["--provider", "deepseek", "--routing", str(routing_path),
               "--events", str(events), "--config", str(config), "--apply"])

    data = read_config(config)
    limits = [p for p in data.get("policies", [])
              if p.get("action") == "provider.use" and p.get("resource") == "deepseek"
              and p.get("effect") == "deny"]
    check(len(limits) == 0, "the limit is taken away when the budget is not reached")

    # ── A prepaid plan is not limited ─────────────────────────────────────
    routing["cost_policy"]["prepaid"] = ["deepseek"]
    routing_path.write_text(json.dumps(routing))
    result = run_guard(["--provider", "deepseek", "--routing", str(routing_path),
                        "--events", str(events), "--json"])
    verdict = json.loads(result.stdout)
    check(verdict["allowed"] and verdict["reason"] == "prepaid",
          "a prepaid plan is not limited")

    shutil.rmtree(events.parent, ignore_errors=True)

    print(f"\ntest_cost_guard_budget: {PASSED} passed, {FAILED} failed")
    return FAILED


if __name__ == "__main__":
    sys.exit(1 if main() else 0)
