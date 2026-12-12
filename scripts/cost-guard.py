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
import re
import os
import sys
from pathlib import Path

DEFAULT_ROUTING = Path(__file__).resolve().parents[1] / "src" / "data" / "routing.json"

# The token tracker writes one record per assistant message.
# The record of the spend may be named from the outside.
#
# The place of the record is a fact of the machine, and the machine
# that is tested is not the machine that runs the agent.
DEFAULT_EVENTS = Path(
    os.environ.get(
        "OPENCODE_TOKEN_TRACKER_LOG",
        str(Path.home() / ".config" / "opencode" / "logs" / "token-tracker" / "tokens.jsonl"),
    )
)
DEFAULT_CONFIG = Path.home() / ".config" / "opencode" / "opencode.json"

# The statement that stops the calls of a provider.
#
# The policy of the provider is what OpenCode 2.4 enforces, and the
# policy of the global configuration outranks the policy of a project:
# a repository cannot lift it.
#
# The limit is applied by the policy because there is no hook before
# the call of a model (anomalyco/opencode#21240), so the policy is the
# only place where the call can be stopped.
LIMIT_STATEMENT = "cost-guard.budget-reached"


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
    """The cost of one record, in the units the cost table uses.

    The record of the tracker carries the cost of the call, and that is
    the number that is used. The table is the fallback for a record
    that does not carry it.

    The record used to be read as if it held a "usage" object with the
    counters of the tokens, and the model was looked up in the table by
    its name alone. The record holds the counters at the top level, and
    the table names the model with its provider: so the cost of every
    record was zero, and a budget of ten dollars was never reached.
    """
    # The cost of the record itself.
    raw_cost = record.get("cost")
    if isinstance(raw_cost, (int, float)) and raw_cost:
        return float(raw_cost)

    # The counters of the tokens.
    #
    # The record of the tracker holds them at the top level, and the
    # record of another producer holds them in an object. The empty
    # object is not a fallback: it is falsy, so it was chosen and the
    # counters of the record were never read.
    usage = record.get("usage")
    if not isinstance(usage, dict):
        usage = record.get("tokens")
    if not isinstance(usage, dict):
        usage = record
    model = str(record.get("model") or "")
    provider = provider_of(record)

    entry = None
    for name in (model, f"{provider}/{model}" if provider else ""):
        if name and name in cost_table:
            entry = cost_table[name]
            break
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
    if raw_budget is None or isinstance(raw_budget, str):
        # The table of the budgets carries the currency next to the
        # budgets, and the currency is not a budget.
        return {
            "provider": provider,
            "allowed": True,
            "reason": "no budget is set for this provider",
            "spent": None,
            "budget": None,
            "ratio": None,
            "warning": False,
        }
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


def _strip_jsonc(raw: str) -> str:
    """The JSON of a file that may hold comments."""
    raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
    raw = re.sub(r"/\*[\s\S]*?\*/", "", raw)
    return raw


def apply_limit(verdict: dict, config_path: Path) -> bool:
    """Write the limit into the configuration of the agent, or take it away.

    The limit is a policy of the provider: OpenCode stops the calls of
    a provider that is denied, and the policy of the global
    configuration outranks the policy of a project, so a repository
    cannot lift it.

    Returns True when the configuration was changed.
    """
    provider = verdict["provider"]
    allowed = verdict["allowed"]

    if not config_path.is_file():
        sys.stderr.write(f"cost-guard: no configuration at {config_path}\n")
        return False

    try:
        raw = config_path.read_text()
        data = json.loads(_strip_jsonc(raw))
    except (OSError, json.JSONDecodeError) as error:
        sys.stderr.write(f"cost-guard: cannot read {config_path}: {error}\n")
        return False

    policies = data.get("policies")
    if not isinstance(policies, list):
        policies = []
        data["policies"] = policies

    # The statements of this guard: the denial of the provider and the
    # allowance of its models, so that the denial does not reach the
    # models of the provider when the budget is lifted again.
    mine = [
        statement for statement in policies
        if isinstance(statement, dict) and statement.get("$comment") == LIMIT_STATEMENT
    ]
    others = [
        statement for statement in policies
        if not (isinstance(statement, dict) and statement.get("$comment") == LIMIT_STATEMENT)
    ]

    if allowed:
        # The budget is not reached: the statements of the guard are
        # taken away, and the configuration is written only when there
        # was something to take away.
        if not mine:
            return False
        data["policies"] = others
    else:
        # The budget is reached: the provider is denied, and the denial
        # comes after the statements of the other sources, because the
        # last matching statement wins.
        data["policies"] = others + [
            {
                "$comment": LIMIT_STATEMENT,
                "action": "provider.use",
                "resource": provider,
                "effect": "deny",
            }
        ]

    # The header of the file is kept: it says what the file is, and it
    # is written by the generator of the configuration.
    header = ""
    try:
        raw = config_path.read_text()
    except OSError:
        raw = ""
    for line in raw.split("\n"):
        stripped = line.strip()
        if stripped.startswith("//"):
            header += line + "\n"
        elif header:
            break

    try:
        config_path.write_text(
            header + json.dumps(data, indent=2, ensure_ascii=False) + "\n"
        )
    except OSError as error:
        sys.stderr.write(f"cost-guard: cannot write {config_path}: {error}\n")
        return False

    return True


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Check whether a call to a provider is within the budget."
    )
    parser.add_argument("--provider", help="the provider that would be called")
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
        "--apply",
        action="store_true",
        help="write the limit into the configuration of the agent, or take it away",
    )
    parser.add_argument(
        "--config",
        default=str(DEFAULT_CONFIG),
        help="the configuration of the agent",
    )
    parser.add_argument(
        "--all",
        action="store_true",
        help="check every provider that has a budget",
    )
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

    if args.all and not args.provider:
        # Every provider that has a budget is checked, and the limit is
        # written for the ones that reached it.
        policy = routing.get("cost_policy", {}) or {}
        budgets = policy.get("monthly_budgets", {}) or {}
        changed = False
        blocked = []
        for name in sorted(budgets.keys()):
            # The table of the budgets carries the currency next to the
            # budgets, and the currency is not a provider.
            if isinstance(budgets[name], str):
                continue
            verdict = evaluate(name.lower(), routing, Path(args.events), args.warn_at)
            if args.apply and apply_limit(verdict, Path(args.config)):
                changed = True
            if not verdict["allowed"]:
                blocked.append(name)
            if not args.quiet:
                state = "blocked" if not verdict["allowed"] else verdict["reason"]
                print(f"cost-guard: {name} — {state}")
        if args.quiet:
            return 1 if blocked else 0
        return 1 if blocked else 0

    if not args.provider:
        parser.error("--provider is required unless --all is given")

    verdict = evaluate(
        args.provider.lower(), routing, Path(args.events), args.warn_at
    )

    if args.apply:
        changed = apply_limit(verdict, Path(args.config))
        if changed:
            action = "lifted" if verdict["allowed"] else "written"
            print(f"cost-guard: the limit of {verdict['provider']} was {action}.")
        elif not args.quiet:
            print(f"cost-guard: the limit of {verdict['provider']} was already right.")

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
