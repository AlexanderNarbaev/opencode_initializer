#!/usr/bin/env python3
"""cost-guard.py — the circuit breaker for the budget.

The complaint this answers: "a loop that retries, or an agent that keeps
calling a paid model, produces a bill nobody expected, and the user finds
out from the provider's invoice."

A budget that is only reported is not a limit. It is a measurement of a
thing that already happened. The limit has to be checked *before* the
call that would spend the money, and it has to stop the work when it is
reached.

This script is that check. It answers one question - "may this call
happen?" - and it answers it by reading the same spend record the report
reads, so the two can never disagree.

The rules:

  - A provider with a prepaid plan is not limited. The money is already
    spent, and stopping the work would cost more than it saves.
  - A provider with a monthly budget stops when the budget is reached.
  - A provider with a budget and a warning threshold warns first.
  - A provider with no budget is never stopped.

Usage:
  python3 scripts/cost-guard.py --provider deepseek
  python3 scripts/cost-guard.py --provider deepseek --json

Exit codes:
  0  the call may happen
  1  the budget is reached - the call must not happen
  2  the guard could not decide (no record, no budget, an unreadable
     file). The call is allowed: a guard that stops the work because it
     cannot read a file is a guard that breaks the machine.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

DEFAULT_ROUTING = Path(__file__).resolve().parents[1] / "src" / "data" / "routing.json"

# The token tracker writes one record per assistant message.
DEFAULT_EVENTS = Path.home() / ".config" / "opencode" / "logs" / "token-tracker" / "tokens.jsonl"


def load_json(path: Path) -> dict:
    with path.open("r", encoding="utf-8") as handle:
        return json.load(handle)


def month_cutoff_ms(now_ms: float) -> float:
    """The first millisecond of the current month, in UTC."""
    import datetime

    now = datetime.datetime.fromtimestamp(now_ms / 1000, tz=datetime.timezone.utc)
    start = now.replace(day=1, hour=0, minute=0, second=0, microsecond=0)
    return start.timestamp() * 1000


def read_events(path: Path, cutoff_ms: float) -> list[dict]:
    """The events of the current month.

    A record that cannot be read is skipped rather than fatal: a truncated
    last line is a normal state for an append-only file that is being
    written while it is read.
    """
    if not path.is_file():
        return []
    events: list[dict] = []
    with path.open("r", encoding="utf-8", errors="replace") as handle:
        for line in handle:
            line = line.strip()
            if not line:
                continue
            try:
                record = json.loads(line)
            except json.JSONDecodeError:
                continue
            timestamp = record.get("timestamp") or record.get("ts") or record.get("time")
            if isinstance(timestamp, str):
                import datetime

                try:
                    timestamp = datetime.datetime.fromisoformat(
                        timestamp.replace("Z", "+00:00")
                    ).timestamp() * 1000
                except ValueError:
                    continue
            if isinstance(timestamp, (int, float)) and timestamp < cutoff_ms:
                continue
            events.append(record)
    return events


def provider_of(record: dict) -> str:
    for key in ("provider", "providerID", "provider_id"):
        value = record.get(key)
        if isinstance(value, str) and value:
            return value.lower()
    model = record.get("model") or ""
    if "/" in str(model):
        return str(model).split("/", 1)[0].lower()
    return ""


def cost_of(record: dict, cost_table: dict) -> float:
    """The cost of one record, in the units the cost table uses."""
    usage = record.get("usage") or record.get("tokens") or {}
    if not isinstance(usage, dict):
        return 0.0
    model = str(record.get("model") or "")
    entry = cost_table.get(model)
    if entry is None:
        # The table may name the model without its provider prefix.
        short = model.split("/")[-1]
        entry = cost_table.get(short)
    if entry is None:
        return 0.0

    input_tokens = float(usage.get("input") or usage.get("prompt") or 0)
    output_tokens = float(usage.get("output") or usage.get("completion") or 0)
    cache_read = float(usage.get("cache_read") or usage.get("cacheRead") or 0)

    input_rate = float(entry.get("input") or 0)
    output_rate = float(entry.get("output") or 0)
    cache_rate = float(entry.get("cache_read") or entry.get("cacheRead") or 0)

    total = 0.0
    total += input_tokens / 1_000_000 * input_rate
    total += output_tokens / 1_000_000 * output_rate
    total += cache_read / 1_000_000 * cache_rate
    return total


def evaluate(
    provider: str, routing: dict, events_path: Path, warn_percent: float
) -> dict:
    """The verdict for one provider."""
    policy = routing.get("cost_policy", {}) or {}
    budgets = policy.get("monthly_budgets", {}) or {}

    # A prepaid plan is not limited: the money is already spent, and
    # stopping the work would cost more than it saves.
    prepaid = policy.get("prepaid") or policy.get("prepaid_providers") or []
    if isinstance(prepaid, dict):
        prepaid = list(prepaid.keys())
    if provider in [str(p).lower() for p in prepaid]:
        return {
            "provider": provider,
            "allowed": True,
            "reason": "prepaid",
            "spent": None,
            "budget": None,
            "ratio": None,
            "warning": False,
        }

    raw_budget = budgets.get(provider)
    if raw_budget is None:
        return {
            "provider": provider,
            "allowed": True,
            "reason": "no budget is set for this provider",
            "spent": None,
            "budget": None,
            "ratio": None,
            "warning": False,
        }

    budget = float(raw_budget)
    cost_table = routing.get("cost_table", {}) or {}

    import time

    cutoff = month_cutoff_ms(time.time() * 1000)
    events = read_events(events_path, cutoff)

    spent = 0.0
    for record in events:
        if provider_of(record) == provider:
            spent += cost_of(record, cost_table)

    ratio = (spent / budget) if budget > 0 else 0.0
    over = budget > 0 and spent >= budget
    warning = budget > 0 and ratio >= (warn_percent / 100.0)

    if over:
        reason = "the monthly budget is reached"
    elif warning:
        reason = f"the monthly budget is {ratio * 100:.0f}% spent"
    else:
        reason = "within the monthly budget"

    return {
        "provider": provider,
        "allowed": not over,
        "reason": reason,
        "spent": round(spent, 6),
        "budget": budget,
        "ratio": round(ratio, 4),
        "warning": warning,
    }


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Check whether a call to a provider is within the budget."
    )
    parser.add_argument("--provider", required=True, help="the provider that would be called")
    parser.add_argument("--routing", default=str(DEFAULT_ROUTING), help="the routing registry")
    parser.add_argument("--events", default=str(DEFAULT_EVENTS), help="the spend record")
    parser.add_argument(
        "--warn-at",
        type=float,
        default=80.0,
        help="warn when the spend reaches this percentage of the budget",
    )
    parser.add_argument("--json", action="store_true", help="print the verdict as JSON")
    parser.add_argument(
        "--quiet",
        action="store_true",
        help="print nothing; report through the exit code only",
    )
    args = parser.parse_args()

    routing_path = Path(args.routing)
    if not routing_path.is_file():
        sys.stderr.write(f"cost-guard: no routing registry at {routing_path}\n")
        return 2

    try:
        routing = load_json(routing_path)
    except (OSError, json.JSONDecodeError) as error:
        sys.stderr.write(f"cost-guard: cannot read {routing_path}: {error}\n")
        return 2

    verdict = evaluate(
        args.provider.lower(), routing, Path(args.events), args.warn_at
    )

    if args.json:
        print(json.dumps(verdict, indent=2))
        return 0 if verdict["allowed"] else 1

    if args.quiet:
        return 0 if verdict["allowed"] else 1

    if verdict["allowed"]:
        if verdict["warning"]:
            print(
                f"cost-guard: {verdict['provider']} — {verdict['reason']} "
                f"(${verdict['spent']:.4f} of ${verdict['budget']:.2f})"
            )
        else:
            print(f"cost-guard: {verdict['provider']} — {verdict['reason']}")
        return 0

    print(
        f"cost-guard: {verdict['provider']} — {verdict['reason']} "
        f"(${verdict['spent']:.4f} of ${verdict['budget']:.2f})",
        file=sys.stderr,
    )
    print(
        "The call was not made. Raise the budget in "
        "src/data/routing.json, or use the prepaid route.",
        file=sys.stderr,
    )
    return 1


if __name__ == "__main__":
    sys.exit(main())
