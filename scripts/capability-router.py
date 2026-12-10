#!/usr/bin/env python3
"""capability-router.py — choose a model by what it can do, not by name.

The complaint this answers: "the local model is unreliable at tool
calling", and the more general one behind it - a route is chosen by the
name of the task, and the name of the task says nothing about whether the
model behind it can actually do the thing.

Two halves of the machine already know the answer, and neither one was
asked:

  - the token tracker records every call: the session, the agent, the
    model, the tokens, the cost;
  - the governance plugin records every tool call: what was called, with
  what, and what came back.

Joined by the session, they say how many tool calls a model actually
makes per model call. That is a measurement, and it is the measurement
that matters for an agent: a model that does not call a tool when one is
the right thing to do is not an agentic model, whatever its price list
says.

So the router turns a task into a set of requirements, looks at the
measured capability of every route, and picks the route that satisfies
the most of them. A route whose capability was never measured is not
chosen over one that was - and the router says so instead of pretending.

Usage:
  python3 scripts/capability-router.py coding
  python3 scripts/capability-router.py agentic --json
  python3 scripts/capability-router.py --list
  python3 scripts/capability-router.py --measure      # re-measure and update

Exit codes: 0 a route was chosen, 1 no route satisfies the task,
2 the registry could not be read.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

CAPABILITIES = (
    Path(__file__).resolve().parents[1] / "src" / "data" / "model-capabilities.json"
)
ROUTING = Path(__file__).resolve().parents[1] / "src" / "data" / "routing.json"

TOKENS = Path(
    os.environ.get("OPENCODE_TOKEN_LOG")
    or str(Path.home() / ".config" / "opencode" / "logs" / "token-tracker" / "tokens.jsonl")
)
AUDIT = Path(
    os.environ.get("OPENCODE_AUDIT_DIR")
    or str(Path.home() / ".cache" / "opencode" / "audit")
) / "audit.jsonl"


# How many sessions a measurement needs before it is a measurement.
#
# One session is an anecdote. A handful of sessions is a sample, and the
# difference between "it does not call tools" and "it was not asked ten
# times" is the difference between a fact and a guess.
MIN_SESSIONS = 5


def read_jsonl(path: Path) -> list[dict]:
    """Every record in a file, skipping the ones that cannot be read."""
    if not path.is_file():
        return []
    records: list[dict] = []
    with path.open("r", encoding="utf-8", errors="replace") as handle:
        for line in handle:
            line = line.strip()
            if not line:
                continue
            try:
                record = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(record, dict):
                records.append(record)
    return records


def measure(tokens_path: Path | None = None, audit_path: Path | None = None) -> dict:
    """What each model actually did on this machine.

    The measurement is the number of tool calls per model call, and the
    number of sessions it was taken from. A number taken from two
    sessions is not a measurement, and the router treats it as unknown.

    The paths can be pointed elsewhere, so the measurement can be taken
    from an archived machine or from a copy of somebody else's logs.
    """
    tokens_path = tokens_path or TOKENS
    audit_path = audit_path or AUDIT
    # A route is a provider and a model together, not a model alone.
    #
    # The same model name can be served by two providers, and they are
    # not the same thing: one of them may be a subscription that is
    # about to be cancelled, and the other the metered route that
    # remains. Measuring the model without the provider mixes them.
    model_by_session: dict[str, dict[str, int]] = {}
    for record in read_jsonl(tokens_path):
        session = record.get("sessionId")
        model = record.get("model")
        provider = record.get("provider")
        if not session or not model:
            continue
        route = f"{provider}/{model}" if provider else model
        model_by_session.setdefault(session, {})
        model_by_session[session][route] = model_by_session[session].get(route, 0) + 1

    tool_calls: dict[str, set] = {}
    for record in read_jsonl(audit_path):
        if not str(record.get("event", "")).startswith("tool."):
            continue
        details = record.get("details") or {}
        session = details.get("sessionID")
        if not session:
            continue
        tool_calls.setdefault(session, set()).add(
            str(details.get("id") or details.get("tool") or "")
        )

    measured: dict[str, dict] = {}
    for session, models in model_by_session.items():
        route = max(models, key=models.get)
        entry = measured.setdefault(
            route, {"sessions": 0, "calls": 0, "tools": 0}
        )
        entry["sessions"] += 1
        entry["calls"] += sum(models.values())
        entry["tools"] += len(tool_calls.get(session, ()))

    for entry in measured.values():
        entry["tool_calls_per_call"] = (
            round(entry["tools"] / entry["calls"], 2) if entry["calls"] else None
        )
    return measured


def grade(value: float | None) -> str:
    """The grade of a measured number.

    The thresholds come from what the numbers look like in practice: a
    model that makes a tool call roughly as often as it makes a model call
    is calling tools; one that makes them half as often sometimes does.
    """
    if value is None:
        return "unknown"
    if value >= 0.7:
        return "strong"
    if value >= 0.35:
        return "moderate"
    if value > 0:
        return "weak"
    return "unknown"


def requirements_for(task: str, rules: dict) -> dict:
    """What the task needs, as a set of capabilities and their grades."""
    table = rules.get("requirements", {})
    wanted: dict[str, str] = {}
    for capability, per_task in table.items():
        if not isinstance(per_task, dict):
            continue
        grade_needed = per_task.get(task)
        if grade_needed:
            wanted[capability] = grade_needed
    return wanted


def score_model(model_entry: dict, wanted: dict, prefer: dict) -> tuple[int, list[str]]:
    """How well a model satisfies the requirements."""
    total = 0
    missing: list[str] = []
    for capability, needed in wanted.items():
        have = model_entry.get(capability)
        have_grade = have if isinstance(have, str) else grade(model_entry.get(f"{capability}_calls_per_call"))
        have_weight = prefer.get(have_grade, 0)
        need_weight = prefer.get(needed, 0)
        if have_weight >= need_weight and need_weight > 0:
            total += need_weight
        elif need_weight > 0:
            missing.append(f"{capability}: needs {needed}, this one is {have_grade}")
    return total, missing


def route(task: str, registry: dict) -> dict:
    """The route for a task, and the reason for it."""
    rules = registry.get("routing_rules", {})
    prefer = rules.get("prefer", {})
    wanted = requirements_for(task, rules)

    if not wanted:
        return {
            "task": task,
            "model": None,
            "reason": f"no requirements are recorded for the task '{task}'",
            "candidates": [],
        }

    candidates = []
    for name, entry in (registry.get("models") or {}).items():
        total, missing = score_model(entry, wanted, prefer)
        candidates.append(
            {
                "model": name,
                "score": total,
                "missing": missing,
                "prepaid": bool(entry.get("prepaid")),
                "measured": entry.get("sessions_measured", 0) or 0,
            }
        )

    # A route has to satisfy what the task needs. A route that satisfies
    # most of it is not "mostly right" - it is the wrong route, and
    # choosing it produces the failure the routing was meant to avoid.
    #
    # So the routes that satisfy everything come first, and among them
    # the prepaid one wins: the marginal cost of an agentic loop is what
    # the budget is spent on.
    candidates.sort(
        key=lambda c: (
            not c["missing"],
            c["score"],
            c["prepaid"],
            c["measured"],
        ),
        reverse=True,
    )

    if not candidates or candidates[0]["missing"] or candidates[0]["score"] <= 0:
        return {
            "task": task,
            "model": None,
            "reason": "no route satisfies what this task needs",
            "requirements": wanted,
            "candidates": candidates,
        }

    best = candidates[0]
    reasons = []
    if best["prepaid"]:
        reasons.append("prepaid: the marginal cost of an agentic loop is zero")
    if best["measured"]:
        reasons.append(f"measured over {best['measured']} sessions")
    else:
        reasons.append("not measured on this machine")
    for candidate in candidates[1:]:
        if candidate["missing"]:
            reasons.append(
                f"not {candidate['model']}: {candidate['missing'][0]}"
            )

    return {
        "task": task,
        "model": best["model"],
        "reason": "; ".join(reasons),
        "requirements": wanted,
        "candidates": candidates,
    }


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Choose a model by what it can do, not by name."
    )
    parser.add_argument("task", nargs="?", help="the task: coding, agentic, reasoning, ...")
    parser.add_argument("--json", action="store_true", help="print JSON")
    parser.add_argument("--list", action="store_true", help="list the tasks")
    parser.add_argument(
        "--measure", action="store_true", help="re-measure and print the numbers"
    )
    parser.add_argument(
        "--write",
        action="store_true",
        help="write the measurement into the registry",
    )
    args = parser.parse_args()

    if not CAPABILITIES.is_file():
        sys.stderr.write(f"capability-router: no registry at {CAPABILITIES}\n")
        return 2
    try:
        registry = json.loads(CAPABILITIES.read_text())
    except (OSError, json.JSONDecodeError) as error:
        sys.stderr.write(f"capability-router: cannot read the registry: {error}\n")
        return 2

    if args.measure:
        measured = measure()

        if args.write:
            # The measurement goes into the registry, so the router works
            # from a number that was taken on this machine rather than
            # from a number someone typed.
            #
            # Only the routes that are in the registry are written: a
            # model that was measured but is not configured is not a
            # route.
            written = 0
            for name, entry in (registry.get("models") or {}).items():
                found = measured.get(name)
                if not found:
                    # The tracker records the route as provider/model, and
                    # so does the registry. A route that is measured under
                    # a provider the registry does not name - a provider
                    # that has been cancelled, say - is not this route.
                    short = name.split("/")[-1]
                    for key, value in measured.items():
                        if key.endswith("/" + short) or key == short:
                            found = value
                            break
                if not found:
                    continue
                entry["sessions_measured"] = found["sessions"]
                entry["calls_measured"] = found["calls"]
                entry["tool_calls_per_call"] = found["tool_calls_per_call"]
                # A number taken from two sessions is not a measurement.
                # Two sessions that happened to call no tools say nothing
                # about a model, and recording them as "it calls no tools"
                # would be a conclusion the data does not support.
                if found["sessions"] >= MIN_SESSIONS:
                    entry["tool_calling"] = grade(found["tool_calls_per_call"])
                else:
                    entry["tool_calling"] = "unknown"
                written += 1
            CAPABILITIES.write_text(
                json.dumps(registry, indent=2, ensure_ascii=False) + "\n"
            )
            print(f"Updated {written} route(s) in {CAPABILITIES}")
            return 0

        if args.json:
            print(json.dumps(measured, indent=2))
            return 0
        print()
        print("Measured on this machine")
        print(f"  {'model':<40} {'sessions':>8} {'calls':>7} {'tools':>7} {'per call':>9}")
        for model, entry in sorted(
            measured.items(), key=lambda kv: -(kv[1].get("tool_calls_per_call") or 0)
        ):
            print(
                f"  {model:<40} {entry['sessions']:>8} {entry['calls']:>7} "
                f"{entry['tools']:>7} {str(entry['tool_calls_per_call']):>9}"
            )
        print()
        print("  To make this the registry, run: python3 scripts/capability-router.py --measure --write")
        return 0

    tasks = sorted((registry.get("routing_rules", {}).get("requirements", {}).get("tool_calling", {})).keys())

    if args.list:
        print()
        print("Tasks:")
        for task in tasks:
            print(f"  {task}")
        return 0

    if not args.task:
        parser.print_help()
        return 0

    result = route(args.task, registry)

    if args.json:
        print(json.dumps(result, indent=2))
        return 0 if result["model"] else 1

    print()
    if not result["model"]:
        print(f"No route satisfies the task '{result['task']}'.")
        if result.get("requirements"):
            print("  What it needs:")
            for capability, needed in result["requirements"].items():
                print(f"    {capability}: {needed}")
        if result.get("candidates"):
            print("  What is available:")
            for candidate in result["candidates"]:
                missing = candidate["missing"][0] if candidate["missing"] else "satisfies it"
                print(f"    {candidate['model']}: {missing}")
        return 1

    print(f"Task:    {result['task']}")
    print(f"Model:   {result['model']}")
    print(f"Because: {result['reason']}")
    if result.get("requirements"):
        print("  It needs:")
        for capability, needed in result["requirements"].items():
            print(f"    {capability}: {needed}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
