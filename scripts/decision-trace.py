#!/usr/bin/env python3
"""decision-trace.py — the answer to "why did the agent do that?".

The complaint this answers: "the agent is a black box. It ran, it changed
things, and I cannot tell what it decided or why."

The machine already records two halves of the story, in two places:

  - the token tracker writes every call: the session, the agent, the
    model, the provider, the tokens, the cost;
  - the governance plugin writes every tool: what was called, with what
    arguments, what came back, and whether it was blocked.

Neither half says what the agent was *doing*. The answer to "why" is in
the join: which model, on which route, made which tool calls, in which
session, at what cost.

So this tool joins them and prints the session as a story. It is a
read-only report: it never writes, and it never changes the machine.

Usage:
  python3 scripts/decision-trace.py                     # the recent sessions
  python3 scripts/decision-trace.py --session <id>      # one session in full
  python3 scripts/decision-trace.py --last 20           # how many sessions
  python3 scripts/decision-trace.py --json              # for a machine
  python3 scripts/decision-trace.py --cost              # the spend of the route

Exit codes: 0 the report was produced, 1 nothing to report, 2 the
records could not be read.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from collections import defaultdict
from pathlib import Path

# The records are read from paths that can be pointed elsewhere, because a
# machine that is not this one - a container, a test, an archived copy of
# somebody else's machine - has its records somewhere else, and a tool
# that only reads one path is a tool that only works on one machine.
TOKENS = Path(
    os.environ.get("OPENCODE_TOKEN_LOG")
    or str(Path.home() / ".config" / "opencode" / "logs" / "token-tracker" / "tokens.jsonl")
)
SESSIONS = Path(
    os.environ.get("OPENCODE_SESSION_LOG")
    or str(Path.home() / ".config" / "opencode" / "logs" / "token-tracker" / "sessions.jsonl")
)
# The governance plugin writes the tool calls. The directory is
# configurable through OPENCODE_AUDIT_DIR; the default is what the plugin
# uses.
AUDIT = Path(
    os.environ.get("OPENCODE_AUDIT_DIR")
    or str(Path.home() / ".cache" / "opencode" / "audit")
) / "audit.jsonl"
# The installer's own hash-chained audit.
INSTALLER_AUDIT = Path.home() / ".cache" / "opencode-setup" / "audit.jsonl"


def read_jsonl(path: Path) -> list[dict]:
    """Every record in a file, skipping the ones that cannot be read.

    An append-only file that is being written while it is read can end
    mid-line. A truncated last line is not a reason to fail the report.
    """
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


def collect_sessions() -> dict[str, dict]:
    """The sessions, with the calls that belong to each of them."""
    sessions: dict[str, dict] = {}

    for record in read_jsonl(TOKENS):
        session_id = str(record.get("sessionId") or record.get("session_id") or "")
        if not session_id:
            continue
        entry = sessions.setdefault(
            session_id,
            {"id": session_id, "calls": [], "agents": set(), "models": set(),
             "providers": set(), "cost": 0.0, "tokens": 0, "first": None, "last": None},
        )
        entry["calls"].append(record)
        for key, bucket in (("agent", "agents"), ("model", "models"), ("provider", "providers")):
            value = record.get(key)
            if value:
                entry[bucket].add(str(value))
        try:
            entry["cost"] += float(record.get("cost") or 0)
        except (TypeError, ValueError):
            pass
        try:
            entry["tokens"] += int(record.get("input") or 0) + int(record.get("output") or 0)
        except (TypeError, ValueError):
            pass
        stamp = record.get("_ts")
        if isinstance(stamp, (int, float)):
            if entry["first"] is None or stamp < entry["first"]:
                entry["first"] = stamp
            if entry["last"] is None or stamp > entry["last"]:
                entry["last"] = stamp

    for record in read_jsonl(SESSIONS):
        session_id = str(record.get("id") or record.get("sessionId") or "")
        if not session_id:
            continue
        entry = sessions.setdefault(
            session_id,
            {"id": session_id, "calls": [], "agents": set(), "models": set(),
             "providers": set(), "cost": 0.0, "tokens": 0, "first": None, "last": None},
        )
        for key in ("title", "directory", "project"):
            if record.get(key) and not entry.get(key):
                entry[key] = record[key]

    # The tool calls, joined by the session they belong to.
    #
    # One call is recorded twice: once before it runs and once after. The
    # report shows it once - what was called and how it went - because a
    # list where every action appears twice is a list nobody reads.
    tools: dict[str, list[dict]] = defaultdict(list)
    invocations: dict[str, dict] = {}
    for record in read_jsonl(AUDIT) + read_jsonl(INSTALLER_AUDIT):
        event = str(record.get("event") or record.get("type") or "")
        if not event.startswith("tool."):
            continue
        # The session the call belongs to is inside the details: the
        # record itself has the event and the hash chain.
        details = record.get("details") or {}
        session_id = str(
            details.get("sessionID")
            or details.get("session_id")
            or record.get("sessionID")
            or record.get("session_id")
            or ""
        )
        if not session_id:
            continue

        call_id = str(details.get("id") or record.get("id") or "")
        tool = str(details.get("tool") or record.get("tool") or "?")

        if event == "tool.blocked":
            tools[session_id].append(
                {
                    "tool": tool,
                    "status": "refused",
                    "why": details.get("why") or "blocked",
                    "command": details.get("command"),
                }
            )
            continue

        if not call_id:
            # No call id: the record stands on its own.
            tools[session_id].append(
                {"tool": tool, "status": details.get("status") or "started"}
            )
            continue

        entry = invocations.get(call_id)
        if entry is None:
            entry = {"tool": tool, "status": "started", "session": session_id}
            invocations[call_id] = entry
        status = details.get("status")
        if status:
            entry["status"] = status
        elif event == "tool.execute.after":
            entry["status"] = "completed"

    for call_id, entry in invocations.items():
        tools[entry["session"]].append(entry)

    for session_id, entry in sessions.items():
        entry["tools"] = tools.get(session_id, [])

    return sessions


def describe(entry: dict) -> dict:
    """One session, as a flat record."""
    return {
        "id": entry["id"],
        "title": entry.get("title"),
        "directory": entry.get("directory"),
        "agents": sorted(entry["agents"]),
        "models": sorted(entry["models"]),
        "providers": sorted(entry["providers"]),
        "calls": len(entry["calls"]),
        "tools": len(entry.get("tools", [])),
        "cost": round(entry["cost"], 6),
        "tokens": entry["tokens"],
        "started": entry["first"],
        "ended": entry["last"],
    }


def print_session(entry: dict) -> None:
    """The session as a story."""
    print()
    print(f"Session {entry['id']}")
    if entry.get("title"):
        print(f"  {entry['title']}")
    if entry.get("directory"):
        print(f"  in {entry['directory']}")
    if entry.get("agents"):
        print(f"  agents:    {', '.join(sorted(entry['agents']))}")
    if entry.get("models"):
        print(f"  models:    {', '.join(sorted(entry['models']))}")
    if entry.get("providers"):
        print(f"  providers: {', '.join(sorted(entry['providers']))}")
    print(f"  calls:     {len(entry['calls'])}")
    print(f"  tools:     {len(entry.get('tools', []))}")
    print(f"  tokens:    {entry['tokens']}")
    print(f"  cost:      ${entry['cost']:.4f}")

    tools = entry.get("tools", [])
    if tools:
        print()
        print("  What it did:")
        for call in tools[:40]:
            tool = call.get("tool", "?")
            status = call.get("status", "")
            if status == "refused":
                print(f"    - {tool}: refused ({call.get('why', 'blocked')})")
            elif status:
                print(f"    - {tool}: {status}")
            else:
                print(f"    - {tool}")
        if len(tools) > 40:
            print(f"    ... and {len(tools) - 40} more")


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Show what the agent decided and what it did."
    )
    parser.add_argument("--session", help="one session in full")
    parser.add_argument("--last", type=int, default=10, help="how many sessions to show")
    parser.add_argument("--json", action="store_true", help="print JSON")
    parser.add_argument(
        "--cost", action="store_true", help="show the spend per route instead"
    )
    args = parser.parse_args()

    sessions = collect_sessions()
    if not sessions:
        sys.stderr.write(
            "decision-trace: no records found. The token tracker writes to "
            f"{TOKENS}\n"
        )
        return 1

    if args.cost:
        per_route: dict[str, dict] = defaultdict(lambda: {"cost": 0.0, "calls": 0})
        for entry in sessions.values():
            for record in entry["calls"]:
                route = f"{record.get('provider', '?')}/{record.get('model', '?')}"
                per_route[route]["cost"] += float(record.get("cost") or 0)
                per_route[route]["calls"] += 1
        if args.json:
            print(json.dumps(per_route, indent=2))
            return 0
        print()
        print("Spend per route:")
        for route, data in sorted(per_route.items(), key=lambda kv: -kv[1]["cost"]):
            print(f"  {route:<48} ${data['cost']:.4f}  ({data['calls']} calls)")
        return 0

    if args.session:
        entry = sessions.get(args.session)
        if not entry:
            sys.stderr.write(f"decision-trace: no session {args.session}\n")
            return 1
        if args.json:
            print(json.dumps(describe(entry), indent=2))
            return 0
        print_session(entry)
        return 0

    ordered = sorted(
        sessions.values(),
        key=lambda e: (e["last"] or e["first"] or 0),
        reverse=True,
    )[: args.last]

    if args.json:
        print(json.dumps([describe(entry) for entry in ordered], indent=2))
        return 0

    print()
    print("Recent sessions")
    print("  session                 agents      models                     tools    cost")
    for entry in ordered:
        agents = ",".join(sorted(entry["agents"])) or "-"
        models = ",".join(sorted(entry["models"])) or "-"
        print(
            f"  {entry['id'][:22]:<22} {agents[:12]:<12} {models[:24]:<24} "
            f"{len(entry.get('tools', [])):<7} ${entry['cost']:.4f}"
        )
    print()
    print("  One session in full: python3 scripts/decision-trace.py --session <id>")
    return 0


if __name__ == "__main__":
    sys.exit(main())
