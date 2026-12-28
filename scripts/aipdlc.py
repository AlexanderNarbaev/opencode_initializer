#!/usr/bin/env python3
"""scripts/aipdlc.py — the registry of the work and the registry of the lessons.

The system knows two things that the person of the machine does not have to
keep in their head: what has to be done, and what the machine has learned
from the things that went wrong.

The lessons come from the incidents. An incident is something that was seen
in the life of the machine — a bug in the production, a failure of a check,
a surprise of the person. The incident is read, and the sentence of what was
not considered before is written down as a candidate.

A candidate is a guess. It stays a guess until a person reads it and says
"yes, this is what the machine keeps". Only then it enters the registry of
the lessons. Checklist items and rules can be manual. A rule with a
script configures a check whose result belongs to a later verdict.

The tasks are the other half: what has to be done, in what order, and who
does it. The priority is the order — the smaller the number, the earlier
the task is taken — and the person of the machine pushes the task that
matters forward by lowering it. The order is read from the tasks every
time it is asked for, so a change of the priority is a change of the order
at once, with nothing to recompute by hand.

The commands:
    task add       — write a task down
    task list      — the tasks, in the order they are taken
    task show      — one task, with everything that is known about it
    task prioritize— move a task forward or back in the order
    incident add   — write down what went wrong
    incident list  — the incidents
    incident show  — one incident
    lesson propose — turn an incident into a candidate lesson
    lesson list    — the candidates and the confirmed lessons
    lesson show    — one lesson, candidate or confirmed
    lesson approve — a person confirms the lesson; it enters the registry
    lesson reject  — a person refuses the lesson, and says why
    rules show     — the checklists of the machine
    plan           — the order of the work, with the forecast
"""

from __future__ import annotations

import argparse
import fcntl
import json
import os
import re
import stat
import subprocess
import sys
import tempfile
import time
from contextlib import ExitStack
from datetime import datetime, timezone
from functools import wraps
from pathlib import Path

ROOT = Path(os.environ.get("AIPDLC_ROOT") or Path(__file__).resolve().parent.parent).resolve()
KNOWLEDGE = ROOT / "knowledge"
CONTRACTS = ROOT / "contracts"

TASKS = KNOWLEDGE / "tasks.jsonl"
REQUIREMENTS = KNOWLEDGE / "requirements.jsonl"
INCIDENTS = KNOWLEDGE / "incidents.jsonl"
ENTRIES = KNOWLEDGE / "entries.jsonl"
CANDIDATES = KNOWLEDGE / "candidates.jsonl"
RULES = KNOWLEDGE / "rules.jsonl"
RULES_DIR = KNOWLEDGE / "rules"
CHECKLIST = RULES_DIR / "default.checklist.json"


# ── helpers ──────────────────────────────────────────────────────────────────

def now() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def registry_writer(*paths: Path):
    """Lock all files of a mutation before reading state or allocating IDs.

    Sidecars survive replacement of the data file. All local writers take
    multiple locks in the same order and release them by closing the handles.
    """
    def decorate(function):
        @wraps(function)
        def mutate(args):
            if getattr(args, "in_cluster", False):
                return function(args)
            with ExitStack() as locks:
                for path in sorted(paths):
                    if path == REQUIREMENTS and getattr(args, "requirement", None) is None:
                        continue
                    path.parent.mkdir(parents=True, exist_ok=True)
                    fd = os.open(str(path) + ".lock", os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW, 0o600)
                    locks.enter_context(os.fdopen(fd, "r+b"))
                    deadline = time.monotonic() + 10
                    while True:
                        try:
                            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
                            break
                        except BlockingIOError:
                            if time.monotonic() >= deadline:
                                die(f"timed out waiting for the registry lock on {path}")
                            time.sleep(0.02)
                    if (path.parent / ".aipdlc-transaction").exists():
                        die("Pending registry transaction. Run aipdlc tasks to recover.")
                    if path.is_symlink() or (path.exists() and not path.is_file()):
                        die(f"{path}: expected a regular registry file")
                return function(args)
        return mutate
    return decorate


def replace_file(path: Path, body: str) -> None:
    """Publish a complete file and persist the rename under the writer lock."""
    mode = stat.S_IMODE(path.stat().st_mode) & 0o777 if path.exists() else 0o600
    fd, name = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.", suffix=".tmp")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            handle.write(body)
            handle.flush()
            os.fchmod(handle.fileno(), mode)
            os.fsync(handle.fileno())
        os.replace(name, path)
        directory = os.open(path.parent, os.O_DIRECTORY | os.O_RDONLY)
        try:
            os.fsync(directory)
        finally:
            os.close(directory)
    finally:
        Path(name).unlink(missing_ok=True)


def check_identity(path: Path, number: int, row: dict, seen: set[str]) -> None:
    if not isinstance(row, dict):
        die(f"{path}:{number}: expected a JSON object")
    if path.name == "history.jsonl" and "id" not in row:
        return
    key = row.get("id")
    if not isinstance(key, str) or not key.strip():
        die(f"{path}:{number}: missing or invalid id")
    if key in seen:
        die(f"{path}:{number}: duplicate id {key!r}")
    seen.add(key)


def read_jsonl(path: Path) -> list[dict]:
    if (path.parent / ".aipdlc-transaction").exists():
        die("Pending registry transaction. Run aipdlc tasks to recover.")
    try:
        data = path.read_bytes()
    except FileNotFoundError:
        return []
    out = []
    seen = set()
    for number, line in enumerate(data.split(b"\n"), 1):
        if not line.strip():
            continue
        try:
            row = json.loads(line.decode("utf-8"), parse_constant=reject_constant)
        except ValueError:
            die(f"{path}:{number}: damaged JSON record")
        check_identity(path, number, row, seen)
        out.append(row)
    return out


def reject_constant(value: str) -> None:
    raise ValueError("invalid JSON constant")


# The version of the contracts of the machine.
#
# The contract is a promise to the things that read it, and a record says
# which promise it was written against: a record without a version is a
# promise that can be broken without anybody noticing. The core of the
# machine writes the same version, and the two write one fact.
CONTRACT_VERSION = "1.0.0"


def with_version(row: dict) -> dict:
    """Write the version of the contract into the record.

    The record that carries a version of its own keeps it: the version of
    the shape of the record and the version of the contract are two
    different things.
    """
    if row is not None and "version" not in row:
        row["version"] = CONTRACT_VERSION
    return row


def write_jsonl(path: Path, rows: list[dict]) -> None:
    seen = set()
    for number, row in enumerate(rows, 1):
        check_identity(path, number, row, seen)
    body = "".join(json.dumps(with_version(r), ensure_ascii=False, allow_nan=False) + "\n" for r in rows)
    replace_file(path, body)


def next_id(rows: list[dict], prefix: str) -> str:
    used = set()
    for row in rows:
        rid = str(row.get("id", ""))
        m = re.match(rf"^{prefix}-(\d+)$", rid)
        if m:
            used.add(int(m.group(1)))
    n = 1
    while n in used:
        n += 1
    return f"{prefix}-{n:03d}"


def validate(name: str, payload: dict) -> list[str]:
    """Check the payload against the contract.

    The validator is written here and not taken from a library on purpose:
    the machine that has no network has no library, and the machine that
    has no network is exactly the machine that has to check its own
    contracts. The subset that is checked is the subset that the contracts
    actually use: the type, the required fields, the enum and the pattern.
    """
    schema_path = CONTRACTS / f"{name}.schema.json"
    if not schema_path.exists():
        return [f"the contract {name} is not there"]
    schema = json.loads(schema_path.read_text(encoding="utf-8"))
    problems: list[str] = []

    props = schema.get("properties", {})
    required = schema.get("required", [])
    for key in required:
        if key not in payload or payload[key] in (None, "", []):
            problems.append(f"the field {key} is required")

    type_map = {
        "string": str,
        "integer": int,
        "number": (int, float),
        "array": list,
        "object": dict,
        "boolean": bool,
    }
    for key, value in payload.items():
        spec = props.get(key)
        if not spec or value is None:
            continue
        want = spec.get("type")
        if want and want in type_map:
            if want == "integer" and isinstance(value, bool):
                problems.append(f"the field {key} is not a number")
            elif not isinstance(value, type_map[want]):
                problems.append(f"the field {key} is not a {want}")
        if "enum" in spec and value not in spec["enum"]:
            problems.append(f"the field {key} is not one of {spec['enum']}")
        pattern = spec.get("pattern")
        if pattern and isinstance(value, str) and not re.match(pattern, value):
            problems.append(f"the field {key} does not match {pattern}")
        min_len = spec.get("minLength")
        if min_len and isinstance(value, str) and len(value) < min_len:
            problems.append(f"the field {key} is too short")
        minimum = spec.get("minimum")
        if minimum is not None and isinstance(value, (int, float)) and value < minimum:
            problems.append(f"the field {key} is below {minimum}")

    # The arrays of the contracts have their own shape.
    for key, value in payload.items():
        spec = props.get(key)
        if not spec or not isinstance(value, list):
            continue
        item_spec = spec.get("items") or {}
        item_type = item_spec.get("type")
        for item in value:
            if item_type and item_type in type_map and not isinstance(item, type_map[item_type]):
                problems.append(f"the field {key} holds something that is not a {item_type}")
                break
            if item_spec.get("pattern") and isinstance(item, str) \
                    and not re.match(item_spec["pattern"], item):
                problems.append(f"the field {key} holds {item!r}, which does not match")
                break
    return problems


def die(message: str) -> None:
    print(f"aipdlc: {message}", file=sys.stderr)
    raise SystemExit(1)


# ── tasks ────────────────────────────────────────────────────────────────────

def load_tasks() -> list[dict]:
    return read_jsonl(TASKS)


def save_tasks(rows: list[dict]) -> None:
    write_jsonl(TASKS, rows)


@registry_writer(TASKS, REQUIREMENTS)
def task_add(args: argparse.Namespace) -> int:
    rows = load_tasks()

    # The task may come from an issue of the project on GitHub.
    #
    # The person names the issue, and the task is the issue: its title,
    # its text and the lines of it that are marked. The work of the
    # machine begins where the work of the person is written down.
    title = args.title
    description = args.description
    acceptance = list(args.accept) if args.accept else []
    labels = list(args.labels) if args.labels else []
    if args.from_issue:
        issue = github_issue(args.from_issue)
        if title is None:
            title = issue["title"]
        if not description:
            description = issue.get("body", "")
        if not acceptance:
            acceptance = marked_lines(issue.get("body", ""))
        if not labels:
            labels = list(issue.get("labels") or [])

    for row in rows:
        if row.get("title") == title and row.get("status") not in ("done", "cancelled"):
            die(f"the task {title!r} is already there ({row['id']})")
    task = {
        "id": args.id or next_id(rows, "T"),
        "title": title,
        "priority": args.priority,
        "status": "proposed",
    }
    if description:
        task["description"] = description
    if acceptance:
        task["acceptance"] = acceptance
    if labels:
        task["labels"] = labels
    if args.depends:
        task["depends_on"] = list(args.depends)
    if args.owner:
        task["owner"] = args.owner
    if getattr(args, "executor", None):
        task["executor"] = args.executor
    if args.artifacts:
        task["artifacts"] = list(args.artifacts)
    if args.command:
        try:
            command = json.loads(args.command)
        except json.JSONDecodeError:
            die("the command of the task is a JSON list of words")
        if not isinstance(command, list):
            die("the command of the task is a JSON list of words")
        task["command"] = [str(word) for word in command]
    if args.checks:
        task["checks"] = list(args.checks)
    if args.requirement is not None:
        requirements = read_jsonl(REQUIREMENTS)
        requirement = next((row for row in requirements if row["id"] == args.requirement), None)
        if requirement is None or requirement.get("status") not in ("approved", "in_progress"):
            die(f"no approved requirement {args.requirement!r}")
        refs = requirement.setdefault("task_refs", [])
        if not isinstance(refs, list):
            die(f"invalid task_refs on requirement {args.requirement!r}")
        if task["id"] not in refs:
            refs.append(task["id"])
        requirement["updated_at"] = now()
        task["requirement_ref"] = args.requirement
    task["created_at"] = now()
    task["updated_at"] = task["created_at"]

    problems = validate("task", task)
    if problems:
        die("the task does not fit the contract: " + "; ".join(problems))

    write_jsonl(TASKS, rows + [task])
    if args.requirement is not None:
        write_jsonl(REQUIREMENTS, requirements)
    print(f"{task['id']} {task['title']} (priority {task['priority']})")
    return 0


def ordered_tasks() -> list[dict]:
    """The tasks in the order they are taken.

    The order is read from the tasks every time: the priority is the
    order, and the dependencies are the walls. A task whose wall is not
    taken yet waits, and it waits where it is — the person of the machine
    sees the wall, and the person of the machine decides.
    """
    rows = load_tasks()
    done = {r["id"] for r in rows if r.get("status") in ("done", "cancelled")}
    open_rows = [r for r in rows if r.get("status") not in ("done", "cancelled")]
    by_priority = sorted(open_rows, key=lambda r: (r.get("priority", 9999), r.get("created_at", ""), r["id"]))

    placed: list[dict] = []
    waiting: list[dict] = []
    placed_ids = set(done)
    for row in by_priority:
        walls = [d for d in row.get("depends_on", []) if d not in placed_ids]
        if walls:
            waiting.append(row)
        else:
            placed.append(row)
            placed_ids.add(row["id"])
    return placed + waiting


def task_list(args: argparse.Namespace) -> int:
    rows = ordered_tasks()

    # The tasks of the cluster are the tasks of the machine.
    #
    # The work is one work, and the cluster holds a part of it. The
    # person of the machine has to see both — otherwise the person does
    # not know that the work they planned is waiting in the cluster.
    for task in cluster_tasks():
        task["in_cluster"] = True
        rows.append(task)

    if not rows:
        print("no tasks")
        return 0
    if args.json:
        print(json.dumps(rows, indent=2, ensure_ascii=False))
        return 0
    width = max(len(r["id"]) for r in rows)
    for row in rows:
        walls = [d for d in row.get("depends_on", []) if d not in {x["id"] for x in rows[:rows.index(row)]}]
        mark = "wait" if walls else "    "
        where = " [cluster]" if row.get("in_cluster") else ""
        print(f"{row['id']:<{width}}  p{row.get('priority', 0):<4} {row.get('status', '?'):<10} "
              f"{row.get('title', '')}{where}")


def task_show(args: argparse.Namespace) -> int:
    rows = load_tasks()
    for row in rows:
        if row["id"] == args.id:
            print(json.dumps(row, indent=2, ensure_ascii=False))
            return 0
    die(f"no task {args.id}")
    return 1


@registry_writer(TASKS)
def task_prioritize(args: argparse.Namespace) -> int:
    rows = load_tasks()
    for row in rows:
        if row["id"] != args.id:
            continue
        old = row.get("priority", 9999)
        row["priority"] = args.priority
        row["updated_at"] = now()
        save_tasks(rows)
        print(f"{row['id']}: priority {old} -> {args.priority}")
        # The order is read from the tasks every time, so the change is
        # already in the order. The order is shown to prove it.
        for position, item in enumerate(ordered_tasks(), 1):
            marker = ">" if item["id"] == row["id"] else " "
            print(f" {marker} {position}. {item['id']} p{item.get('priority', 0)} {item['title']}")
        return 0
    die(f"no task {args.id}")
    return 1


# ── incidents ────────────────────────────────────────────────────────────────

# incident_fields reads the words of the incident.
#
# The incident may come from an issue of the project on GitHub. The
# incident is what went wrong, and the issue is where the person writes
# down what went wrong. The incident is made from it — so the person
# does not write the same thing twice.
def incident_fields(args: argparse.Namespace) -> dict:
    title = args.title
    symptom = args.symptom
    scenario = args.scenario
    source = args.source
    if args.from_issue:
        issue = github_issue(args.from_issue)
        if not title:
            title = issue["title"]
        body = (issue.get("body") or "").strip()
        if not symptom:
            symptom = body[:400]
        if not scenario:
            scenario = body[:400]
        if not source:
            source = f"github issue {args.from_issue}"
    return {"title": title, "symptom": symptom, "scenario": scenario, "source": source}


@registry_writer(INCIDENTS)
def incident_add(args: argparse.Namespace) -> int:
    # The incident may be written in the cluster.
    #
    # The incidents of the cluster are the incidents of the machine, and
    # the person writes the incident where it went wrong.
    if getattr(args, "in_cluster", False):
        return incident_add_in_cluster(args)

    rows = read_jsonl(INCIDENTS)
    fields = incident_fields(args)
    title = fields["title"]
    symptom = fields["symptom"]
    scenario = fields["scenario"]
    source = fields["source"]

    incident = {
        "id": args.id or next_id(rows, "INC"),
        "title": title,
        "severity": args.severity,
        "status": "open",
        "detected_at": now(),
    }
    if source:
        incident["source"] = source
    if symptom:
        incident["symptom"] = symptom
    if scenario:
        incident["scenario"] = scenario
    if args.analysis:
        incident["analysis"] = args.analysis

    problems = validate("incident", incident)
    if problems:
        die("the incident does not fit the contract: " + "; ".join(problems))

    write_jsonl(INCIDENTS, rows + [incident])
    print(f"{incident['id']} {incident['title']} ({incident['severity']})")
    return 0


def incident_list(args: argparse.Namespace) -> int:
    rows = read_jsonl(INCIDENTS)

    # The incidents of the cluster are the incidents of the machine.
    #
    # The memory is one memory, and the cluster holds a part of it: an
    # incident that happened in the cluster is an incident of the
    # machine, and the lesson that comes out of it is a lesson of the
    # machine as well.
    for incident in cluster_incidents():
        incident["in_cluster"] = True
        rows.append(incident)

    if not rows:
        print("no incidents")
        return 0
    if args.json:
        print(json.dumps(rows, indent=2, ensure_ascii=False))
        return 0
    for row in rows:
        lessons = row.get("lesson_refs") or []
        where = " [cluster]" if row.get("in_cluster") else ""
        print(f"{row['id']:<8} {row.get('severity', '?'):<9} {row.get('status', '?'):<10} "
              f"{row['title']}{where} {('→ ' + ', '.join(lessons)) if lessons else ''}")


def incident_show(args: argparse.Namespace) -> int:
    for row in read_jsonl(INCIDENTS):
        if row["id"] == args.id:
            print(json.dumps(row, indent=2, ensure_ascii=False))
            return 0
    die(f"no incident {args.id}")
    return 1


# ── lessons ──────────────────────────────────────────────────────────────────

def all_lessons() -> list[dict]:
    return read_jsonl(CANDIDATES) + read_jsonl(ENTRIES)


@registry_writer(CANDIDATES, ENTRIES, INCIDENTS)
def lesson_propose(args: argparse.Namespace) -> int:
    # The lesson may be proposed in the cluster.
    #
    # The lessons of the cluster are the lessons of the machine, and the
    # person writes the lesson where the incident was written down.
    if getattr(args, "in_cluster", False):
        return propose_in_cluster(args)

    candidates = read_jsonl(CANDIDATES)
    entries = read_jsonl(ENTRIES)
    incidents = read_jsonl(INCIDENTS)

    incident = None
    for row in incidents:
        if row["id"] == args.incident:
            incident = row
            break

    # The incident may come from an issue of the project on GitHub.
    #
    # A lesson comes from an incident, and the incident is what went
    # wrong. The issue of the project is where the person writes down
    # what went wrong, and the incident is made from it — so the person
    # does not write the same thing twice.
    if incident is None and args.from_issue:
        issue = github_issue(args.from_issue)
        incident = {
            "id": next_id(incidents, "INC"),
            "title": issue["title"],
            "severity": "medium",
            "status": "open",
            "source": f"github issue {args.from_issue}",
            "symptom": (issue.get("body") or "").strip()[:400],
            "scenario": (issue.get("body") or "").strip()[:400],
            "detected_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        }
        incidents.append(incident)
        write_jsonl(INCIDENTS, incidents)

    if incident is None:
        die(f"no incident {args.incident} — a lesson comes from an incident")

    lesson = {
        "id": args.id or next_id(candidates + entries, "L"),
        "title": args.title,
        "lesson": args.lesson,
        "incident_ref": incident["id"],
        "context": incident.get("scenario") or incident.get("symptom") or incident["title"],
        "status": "candidate",
        "proposed_by": args.by or "agent",
        "created_at": now(),
    }
    if args.applies_to:
        lesson["applies_to"] = list(args.applies_to)
    if args.checklist:
        lesson["checklist"] = list(args.checklist)
    if args.rules:
        lesson["rules"] = list(args.rules)
    if args.script:
        lesson["script"] = args.script

    problems = validate("lesson", lesson)
    if problems:
        die("the lesson does not fit the contract: " + "; ".join(problems))

    if any(entry["id"] == lesson["id"] for entry in entries):
        die(f"duplicate lesson {lesson['id']!r}")
    write_jsonl(CANDIDATES, candidates + [lesson])
    print(f"{lesson['id']} candidate: {lesson['title']}")
    print("  the lesson waits for a person. Confirm it with: "
          f"dev aipdlc lesson approve {lesson['id']} --by <person>")
    return 0


def lesson_automation(lesson: dict) -> str:
    """Report what was configured. Only a verdict can prove execution."""
    script = (lesson.get("script") or "").strip()
    if not script or not lesson.get("rules"):
        return "no automated check (requires both --rules and --script)"
    if lesson.get("status") != "approved":
        return f"check inactive ({script})"
    return f"check configured ({script}), execution requires a separate verdict"


def lesson_list(args: argparse.Namespace) -> int:
    rows = all_lessons()

    # The lessons of the cluster are the lessons of the machine.
    #
    # The memory is one memory, and the cluster holds a part of it. The
    # person of the machine has to see both — otherwise the person does
    # not know that a lesson they confirmed in the cluster is there.
    for lesson in cluster_lessons():
        lesson["in_cluster"] = True
        rows.append(lesson)

    if not rows:
        print("no lessons")
        return 0
    if args.json:
        print(json.dumps(rows, indent=2, ensure_ascii=False))
        return 0
    for row in rows:
        mark = "approved" if row.get("status") == "approved" else row.get("status", "candidate")
        who = row.get("approved_by") or row.get("proposed_by") or ""
        where = "cluster" if row.get("in_cluster") else ""
        print(f"{row['id']:<8} {mark:<10} {row.get('incident_ref', '-'):<10} {row['title']}"
              f"  ({who}){' [' + where + ']' if where else ''}  {lesson_automation(row)}")


def lesson_show(args: argparse.Namespace) -> int:
    for row in all_lessons():
        if row["id"] == args.id:
            print(json.dumps(row, indent=2, ensure_ascii=False))
            return 0
    die(f"no lesson {args.id}")
    return 1


@registry_writer(CANDIDATES, ENTRIES, INCIDENTS, RULES, CHECKLIST)
def lesson_approve(args: argparse.Namespace) -> int:
    """A person confirms the lesson. Only then it changes the machine.

    The approval is not a flag on a file: the lesson leaves the list of
    the candidates and enters the registry of the lessons, the checklist
    of the machine grows by the items of the lesson, and the incident that
    gave the lesson remembers it. The registry says afterwards which
    lesson came from which incident, and who confirmed it.
    """
    if not (args.by or "").strip():
        die("a lesson is confirmed by a person — say who with --by")

    # The lesson may live in the cluster.
    #
    # The lessons of the cluster are the lessons of the machine, and a
    # person may confirm a lesson where it was written down. The state
    # of the lesson is written through the subresource of the status:
    # the cluster holds the state apart from the thing, and the way
    # into it is the subresource.
    if getattr(args, "in_cluster", False):
        return approve_in_cluster(args)

    candidates = read_jsonl(CANDIDATES)
    entries = read_jsonl(ENTRIES)
    incidents = read_jsonl(INCIDENTS)

    for index, row in enumerate(candidates):
        if row["id"] != args.id:
            continue
        if row.get("status") != "candidate":
            die(f"the lesson {args.id} is not a candidate any more ({row.get('status')})")
        lesson = dict(row)
        lesson["status"] = "approved"
        lesson["approved_by"] = args.by
        lesson["approved_at"] = now()
        candidates.pop(index)
        # Validate all inputs before publishing any changes.
        rules = read_jsonl(RULES)
        if CHECKLIST.exists():
            checklist = json.loads(CHECKLIST.read_text(encoding="utf-8"))
        else:
            checklist = {"name": "default", "version": 0, "items": []}
        for item in lesson.get("checklist", []):
            if item not in checklist["items"]:
                checklist["items"].append(item)
        checklist["version"] = int(checklist.get("version", 1)) + 1

        for rule in lesson.get("rules", []):
            rules.append({
                "id": next_id(rules, "RULE"),
                "text": rule,
                "script": lesson.get("script") or "",
                "lesson_ref": lesson["id"],
                "applies_to": lesson.get("applies_to", []),
                "created_at": now(),
            })

        # The incident remembers the lesson it gave.
        for incident in incidents:
            if incident["id"] == lesson.get("incident_ref"):
                refs = incident.setdefault("lesson_refs", [])
                if lesson["id"] not in refs:
                    refs.append(lesson["id"])
                incident["status"] = "resolved"
                incident["resolved_at"] = now()
        write_jsonl(ENTRIES, entries + [lesson])
        write_jsonl(CANDIDATES, candidates)
        replace_file(CHECKLIST, json.dumps(checklist, indent=2, ensure_ascii=False) + "\n")
        write_jsonl(RULES, rules)
        write_jsonl(INCIDENTS, incidents)

        print(f"{lesson['id']} approved by {args.by}")
        print(f"  {lesson_automation(lesson)}")
        added = len(lesson.get("checklist", [])) + len(lesson.get("rules", []))
        print(f"  the machine keeps it: {added} item(s) added to the checklist and the rules")
        return 0

    for row in entries:
        if row["id"] == args.id:
            die(f"the lesson {args.id} is already approved by {row.get('approved_by')}")
    die(f"no candidate {args.id}")
    return 1


@registry_writer(CANDIDATES)
def lesson_reject(args: argparse.Namespace) -> int:
    if not (args.by or "").strip():
        die("a lesson is refused by a person — say who with --by")
    if not (args.reason or "").strip():
        die("a refused lesson says why — say it with --reason")

    candidates = read_jsonl(CANDIDATES)
    for index, row in enumerate(candidates):
        if row["id"] != args.id:
            continue
        lesson = dict(row)
        lesson["status"] = "rejected"
        lesson["approved_by"] = args.by
        lesson["rejected_reason"] = args.reason
        lesson["approved_at"] = now()
        candidates[index] = lesson
        write_jsonl(CANDIDATES, candidates)
        print(f"{lesson['id']} rejected by {args.by}")
        return 0
    die(f"no candidate {args.id}")
    return 1


def rules_show(args: argparse.Namespace) -> int:
    checklists = sorted(RULES_DIR.glob("*.checklist.json"))
    if not checklists:
        print("no checklists")
        return 0
    for path in checklists:
        data = json.loads(path.read_text(encoding="utf-8"))
        print(f"{data.get('name', path.stem)} (version {data.get('version', 1)})")
        for item in data.get("items", []):
            print(f"  - {item}")
    rules = read_jsonl(RULES)
    if rules:
        print("rules")
        for rule in rules:
            script = (rule.get("script") or "").strip()
            if script:
                print(f"  - {rule.get('text')}   [{rule.get('lesson_ref', '-')}]"
                      f"   check configured ({script})")
            else:
                print(f"  - {rule.get('text')}   [{rule.get('lesson_ref', '-')}]"
                      f"   names no check")
    return 0


# ── plan ─────────────────────────────────────────────────────────────────────

def plan(args: argparse.Namespace) -> int:
    """The order of the work, with the forecast.

    The forecast is what the history of the machine says. A machine with
    no history says that it has none: a number that is made up is worse
    than no number at all, because the person of the machine plans with it.
    """
    rows = ordered_tasks()
    history = read_jsonl(KNOWLEDGE / "history.jsonl")

    # The forecast of a task: the average of the runs of the tasks of the
    # same labels, and the median when there is one of them.
    by_label: dict[str, list[int]] = {}
    for row in history:
        seconds = row.get("seconds")
        if not seconds:
            continue
        label = ",".join(sorted(row.get("labels", []))) or "*"
        by_label.setdefault(label, []).append(int(seconds))

    if args.json:
        print(json.dumps(rows, indent=2, ensure_ascii=False))
        return 0

    if not rows:
        print("no tasks")
        return 0

    total = 0
    known = True
    print("order")
    for position, row in enumerate(rows, 1):
        label = ",".join(sorted(row.get("labels", []))) or "*"
        samples = by_label.get(label) or []
        if samples:
            seconds = sorted(samples)[len(samples) // 2]
            forecast = f"{seconds // 60}m {seconds % 60}s"
            total += seconds
        else:
            forecast = "no history"
            known = False
        walls = [d for d in row.get("depends_on", [])]
        print(f"  {position}. {row['id']:<8} p{row.get('priority', 0):<4} {forecast:<12} "
              f"{row['title']}" + (f"  (after {', '.join(walls)})" if walls else ""))
    print(f"total: {total // 60}m {total % 60}s" if known else "total: unknown — the machine has no history yet")
    return 0


# ── the command line ─────────────────────────────────────────────────────────

def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="aipdlc", description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="group", required=True)

    task = sub.add_parser("task", help="the tasks of the work")
    task_sub = task.add_subparsers(dest="action", required=True)
    add = task_sub.add_parser("add", help="write a task down")
    # The title of the task is optional when the task comes from an
    # issue: the issue carries the title.
    add.add_argument("title", nargs="?")
    add.add_argument("--id")
    add.add_argument("--priority", type=int, default=100)
    add.add_argument("--description")
    # The options that carry a list take the list several times.
    #
    # With "nargs=*" alone the second use of the option replaces the
    # first: the person writes two conditions and one of them is lost,
    # and the person does not see it — the list that is written down is
    # the list of the last use.
    add.add_argument("--depends", nargs="*", action="extend")
    add.add_argument("--owner")
    add.add_argument("--requirement", metavar="REQ-ID", help="link an approved requirement and its criteria")
    add.add_argument("--accept", nargs="*", action="extend")
    add.add_argument("--checks", nargs="*", action="extend")
    add.add_argument("--labels", nargs="*", action="extend")
    # The artifacts of the task are the files that it leaves behind, and
    # the acceptance of the task is checked by them.
    add.add_argument("--artifacts", nargs="*", action="extend")
    # The command of the task is the work of the agent of the task.
    #
    # The command is given as JSON — a list of the words of the command.
    # The words of a command often begin with a dash, and a dash is
    # what an option of this program begins with; a JSON list says
    # where the words of the command begin and where they end.
    add.add_argument("--command", help="the command of the agent, as a JSON list of words")
    # The task may come from an issue of the project on GitHub.
    add.add_argument("--from-issue", help="the number of the issue of the project on GitHub")
    # Where the work of the task is done.
    #
    # The task of the machine is done by the machine, and the task of
    # the cluster is done by the cluster. The task says where — and the
    # memory of the machine carries the task to that place.
    add.add_argument("--executor", help="where the work is done — the machine (local) or the cluster (k8s)")
    listing = task_sub.add_parser("list", help="the tasks, in the order they are taken")
    listing.add_argument("--json", action="store_true")
    show = task_sub.add_parser("show", help="one task")
    show.add_argument("id")
    prio = task_sub.add_parser("prioritize", help="move a task in the order")
    prio.add_argument("id")
    prio.add_argument("--priority", type=int, required=True)

    incident = sub.add_parser("incident", help="the things that went wrong")
    incident_sub = incident.add_subparsers(dest="action", required=True)
    iadd = incident_sub.add_parser("add", help="write down what went wrong")
    iadd.add_argument("title", nargs="?")
    # The incident may come from an issue of the project on GitHub.
    iadd.add_argument("--from-issue", help="the number of the issue of the project on GitHub")
    iadd.add_argument("--id")
    iadd.add_argument("--severity", default="medium",
                      choices=["critical", "high", "medium", "low"])
    iadd.add_argument("--source")
    iadd.add_argument("--symptom")
    iadd.add_argument("--analysis")
    iadd.add_argument("--scenario", help="the scenario that was not considered before")
    iadd.add_argument("--in-cluster", action="store_true",
                      help="the incident is written in the cluster, not in the registry of the machine")
    ilist = incident_sub.add_parser("list", help="the incidents")
    ilist.add_argument("--json", action="store_true")
    ishow = incident_sub.add_parser("show", help="one incident")
    ishow.add_argument("id")

    lesson = sub.add_parser("lesson", help="what the machine learned")
    lesson_sub = lesson.add_subparsers(dest="action", required=True)
    propose = lesson_sub.add_parser("propose", help="turn an incident into a candidate lesson")
    propose.add_argument("--incident")
    # The incident may come from an issue of the project on GitHub.
    propose.add_argument("--from-issue", help="the number of the issue of the project on GitHub")
    propose.add_argument("--in-cluster", action="store_true",
                         help="the lesson is proposed in the cluster, not in the registry of the machine")
    propose.add_argument("--title", required=True)
    propose.add_argument("--lesson", required=True,
                         help="the sentence that is kept")
    propose.add_argument("--id")
    propose.add_argument("--by", help="who proposes it")
    propose.add_argument("--applies-to", nargs="*", action="extend")
    propose.add_argument("--checklist", nargs="*", action="extend")
    propose.add_argument("--rules", nargs="*", action="extend")
    propose.add_argument("--script", help="configure a project check together with --rules after approval")
    llist = lesson_sub.add_parser("list", help="the candidates and the confirmed lessons")
    llist.add_argument("--json", action="store_true")
    lshow = lesson_sub.add_parser("show", help="one lesson")
    lshow.add_argument("id")
    approve = lesson_sub.add_parser("approve", help="a person confirms the lesson")
    approve.add_argument("id")
    approve.add_argument("--by", required=True, help="the person who confirms it")
    approve.add_argument("--in-cluster", action="store_true",
                         help="the lesson lives in the cluster, not in the registry of the machine")
    reject = lesson_sub.add_parser("reject", help="a person refuses the lesson")
    reject.add_argument("id")
    reject.add_argument("--by", required=True)
    reject.add_argument("--reason", required=True)

    rules = sub.add_parser("rules", help="the checklists of the machine")
    rules_sub = rules.add_subparsers(dest="action", required=True)
    rshow = rules_sub.add_parser("show", help="the checklists")
    rshow.add_argument("--json", action="store_true")

    plan_parser = sub.add_parser("plan", help="the order of the work, with the forecast")
    plan_parser.add_argument("--json", action="store_true")

    return parser



def github_issue(number: str) -> dict:
    """Read an issue of the project on GitHub.

    The issue is read with the command line of GitHub, and the token of
    the person is the token that the command line already has. The
    issue is data, and the data is not a command.
    """
    try:
        raw = subprocess.run(
            ["gh", "issue", "view", str(number), "--json",
             "number,title,body,labels,state,assignees"],
            capture_output=True, text=True, check=False,
        )
    except FileNotFoundError:
        die("the command line of GitHub is not here — the issue cannot be read")
    if raw.returncode != 0:
        die(f"the issue {number} cannot be read: {raw.stderr.strip()}")
    try:
        return json.loads(raw.stdout)
    except json.JSONDecodeError:
        die(f"the answer about the issue {number} is not JSON")


def marked_lines(text: str, mark: str = "- [ ] ") -> list:
    """The lines of the text that begin with the mark.

    The mark is the way the source says "this has to be true": the lines
    that begin with it are the acceptance of the task, and the lines that
    do not are the prose of the source.
    """
    out = []
    for line in (text or "").splitlines():
        stripped = line.strip()
        if not stripped.startswith(mark):
            continue
        cleaned = stripped[len(mark):].strip()
        if cleaned:
            out.append(cleaned)
    return out




# approve_in_cluster confirms a lesson that lives in the cluster.
#
# The state of a thing of the cluster is written through the subresource
# of the status, and not as a part of the thing: the cluster holds the
# state apart, and the subresource is the way into it.
def approve_in_cluster(args: argparse.Namespace) -> int:
    kubectl = os.environ.get("AIPDLC_KUBECTL", "kubectl")
    namespace = os.environ.get("AIPDLC_NAMESPACE", "aipdlc")

    name = str(args.id).lower()
    payload = json.dumps({
        "status": {
            "phase": "approved",
            "approvedBy": args.by,
            "approvedAt": now(),
        }
    })

    # The command line of the cluster may be a program of the machine,
    # or the command line of the node of the cluster: the command is
    # written with spaces, and the spaces are the words of the command.
    prefix = kubectl.split()

    context = os.environ.get("AIPDLC_KIND_CONTEXT", "")
    if context:
        prefix += ["--context", context]
    command = prefix + ["patch", "lesson", name, "-n", namespace,
                        "--subresource=status", "--type=merge", "-p", payload]

    result = subprocess.run(command, capture_output=True, text=True, check=False)
    if result.returncode != 0:
        die(f"the lesson {args.id} cannot be confirmed in the cluster: {result.stderr.strip()}")

    # The incident that gave the lesson remembers it.
    #
    # The lesson is confirmed, and the incident is resolved: the incident
    # of the cluster is the incident of the machine, and an incident
    # that gave a confirmed lesson is not an incident that is open.
    incident_ref = ""
    automation = "check configuration unknown"
    read = subprocess.run(prefix + ["get", "lesson", name, "-n", namespace, "-o", "json"],
                          capture_output=True, text=True, check=False)
    if read.returncode == 0:
        try:
            spec = json.loads(read.stdout).get("spec") or {}
            incident_ref = spec.get("incidentRef") or ""
            automation = lesson_automation({**spec, "status": "approved"})
        except json.JSONDecodeError:
            incident_ref = ""

    if incident_ref:
        incident_name = incident_ref.lower().replace("_", "-")
        refs = []
        read_incident = subprocess.run(
            prefix + ["get", "incident", incident_name, "-n", namespace, "-o", "json"],
            capture_output=True, text=True, check=False)
        if read_incident.returncode == 0:
            try:
                refs = list(((json.loads(read_incident.stdout).get("status") or {}).get("lessonRefs") or []))
            except json.JSONDecodeError:
                refs = []
        if name not in refs:
            refs.append(name)
        incident_payload = json.dumps({"status": {"phase": "resolved", "lessonRefs": refs}})
        patch_incident = subprocess.run(
            prefix + ["patch", "incident", incident_name, "-n", namespace,
                            "--subresource=status", "--type=merge", "-p", incident_payload],
            capture_output=True, text=True, check=False)
        if patch_incident.returncode != 0:
            print(f"the incident {incident_ref} is not marked resolved: {patch_incident.stderr.strip()}")

    print(f"{args.id} approved in the cluster by {args.by}")
    print(f"  {automation}")
    return 0




# propose_in_cluster proposes a lesson in the cluster.
#
# The lesson is a guess until a person confirms it, and a guess in the
# cluster is a guess in the cluster: the state of the lesson is not
# written here, and the person confirms it where it was written down.
def propose_in_cluster(args: argparse.Namespace) -> int:
    kubectl = os.environ.get("AIPDLC_KUBECTL", "kubectl")
    namespace = os.environ.get("AIPDLC_NAMESPACE", "aipdlc")

    # The name of the lesson is free in the cluster.
    #
    # The name that is free on the machine may be taken in the cluster,
    # and a lesson that is written over a lesson that a person confirmed
    # is a lesson that was lost.
    taken = {lesson["id"] for lesson in cluster_lessons()}
    if args.id:
        name = str(args.id).lower().replace("_", "-")
        if name in taken:
            die(f"the lesson {name} is already in the cluster — a lesson that was confirmed is not written over")
    else:
        number = 1
        while f"l-{number:03d}" in taken:
            number += 1
        name = f"l-{number:03d}"

    # A lesson comes from an incident.
    #
    # The incident of the cluster is the incident of the machine: the
    # lesson names it, and a lesson that names an incident that is not
    # there is a lesson from nowhere.
    if args.incident:
        known = {incident["id"] for incident in cluster_incidents()}
        if args.incident not in known:
            die(f"no incident {args.incident} in the cluster — a lesson comes from an incident; "
                f"write it with: aipdlc incident add <title> --in-cluster")
    manifest = {
        "apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1",
        "kind": "Lesson",
        "metadata": {
            "name": name,
            "namespace": namespace,
            "labels": {"aipdlc/lesson": name},
        },
        "spec": {
            "title": args.title,
            "lesson": args.lesson,
            "incidentRef": args.incident or "",
            "appliesTo": list(args.applies_to or []),
            "checklist": list(args.checklist or []),
            "rules": list(args.rules or []),
            "script": args.script or "",
        },
    }

    command = kubectl.split()
    context = os.environ.get("AIPDLC_KIND_CONTEXT", "")
    if context:
        command += ["--context", context]
    command += ["apply", "-f", "-"]

    result = subprocess.run(command, input=json.dumps(manifest),
                            capture_output=True, text=True, check=False)
    if result.returncode != 0:
        die(f"the lesson cannot be proposed in the cluster: {result.stderr.strip()}")
    print(f"{name} proposed in the cluster — it waits for a person")
    print(f"  Confirm it with: aipdlc lesson approve {name} --by <person> --in-cluster")
    return 0



# cluster_lessons reads the lessons of the cluster.
#
# The lessons are read through the plain client of the cluster. The
# cluster that is not there is not a failure: the machine says what it
# holds and says nothing about the cluster.
# cluster_incidents reads the incidents of the cluster.
# cluster_tasks reads the tasks of the cluster.
def cluster_tasks() -> list:
    kubectl = os.environ.get("AIPDLC_KUBECTL", "kubectl")
    namespace = os.environ.get("AIPDLC_NAMESPACE", "aipdlc")

    args = kubectl.split()
    context = os.environ.get("AIPDLC_KIND_CONTEXT", "")
    if context:
        args += ["--context", context]
    args += ["get", "tasks", "-n", namespace, "-o", "json"]

    try:
        raw = subprocess.run(args, capture_output=True, text=True, check=False)
    except FileNotFoundError:
        return []
    if raw.returncode != 0:
        return []

    try:
        data = json.loads(raw.stdout)
    except json.JSONDecodeError:
        return []

    out = []
    for item in data.get("items", []) or []:
        spec = item.get("spec") or {}
        status = item.get("status") or {}
        out.append({
            "id": (item.get("metadata") or {}).get("name", ""),
            "title": spec.get("title", ""),
            "description": spec.get("description", ""),
            "priority": spec.get("priority", 0),
            "status": status.get("phase", ""),
            "owner": spec.get("owner", ""),
            "depends_on": spec.get("dependsOn") or [],
            "acceptance": spec.get("acceptance") or [],
            "checks": spec.get("checks") or [],
            "artifacts": spec.get("artifacts") or [],
        })
    return out



def cluster_incidents() -> list:
    kubectl = os.environ.get("AIPDLC_KUBECTL", "kubectl")
    namespace = os.environ.get("AIPDLC_NAMESPACE", "aipdlc")

    args = kubectl.split()
    context = os.environ.get("AIPDLC_KIND_CONTEXT", "")
    if context:
        args += ["--context", context]
    args += ["get", "incidents", "-n", namespace, "-o", "json"]

    try:
        raw = subprocess.run(args, capture_output=True, text=True, check=False)
    except FileNotFoundError:
        return []
    if raw.returncode != 0:
        return []

    try:
        data = json.loads(raw.stdout)
    except json.JSONDecodeError:
        return []

    out = []
    for item in data.get("items", []) or []:
        spec = item.get("spec") or {}
        status = item.get("status") or {}
        meta = item.get("metadata") or {}
        # The name of the resource is written in lower case, and the
        # incident of the machine is not: the label of the incident of
        # the cluster carries the name of the machine.
        ident = (meta.get("labels") or {}).get("aipdlc/incident") or meta.get("name", "")
        out.append({
            "id": ident,
            "title": spec.get("title", ""),
            "severity": spec.get("severity", "?"),
            "status": status.get("phase", "open"),
            "scenario": spec.get("scenario", ""),
            "source": spec.get("source", ""),
        })
    return out



def cluster_lessons() -> list:
    kubectl = os.environ.get("AIPDLC_KUBECTL", "kubectl")
    namespace = os.environ.get("AIPDLC_NAMESPACE", "aipdlc")

    args = kubectl.split()
    context = os.environ.get("AIPDLC_KIND_CONTEXT", "")
    if context:
        args += ["--context", context]
    args += ["get", "lessons", "-n", namespace, "-o", "json"]

    try:
        raw = subprocess.run(args, capture_output=True, text=True, check=False)
    except FileNotFoundError:
        return []
    if raw.returncode != 0:
        return []

    try:
        data = json.loads(raw.stdout)
    except json.JSONDecodeError:
        return []

    out = []
    for item in data.get("items", []) or []:
        spec = item.get("spec") or {}
        status = item.get("status") or {}
        meta = item.get("metadata") or {}
        ident = (meta.get("labels") or {}).get("aipdlc/lesson") or meta.get("name", "")
        out.append({
            "id": ident,
            "title": spec.get("title", ""),
            "lesson": spec.get("lesson", ""),
            "incident_ref": spec.get("incidentRef", ""),
            "status": status.get("phase", "candidate"),
            "approved_by": status.get("approvedBy", ""),
            "rules": spec.get("rules") or [],
            "script": spec.get("script") or "",
        })
    return out




# incident_add_in_cluster writes an incident in the cluster.
#
# The incident is what went wrong, and the cluster holds the incidents
# that went wrong there. The incident of the cluster is the incident of
# the machine: the label carries the name that the machine gives it.
def incident_add_in_cluster(args: argparse.Namespace) -> int:
    kubectl = os.environ.get("AIPDLC_KUBECTL", "kubectl")
    namespace = os.environ.get("AIPDLC_NAMESPACE", "aipdlc")

    fields = incident_fields(args)
    if not fields["title"]:
        die("the incident needs a title")

    ident = args.id or next_id(cluster_incidents(), "INC")
    name = ident.lower().replace("_", "-")

    manifest = {
        "apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1",
        "kind": "Incident",
        "metadata": {
            "name": name,
            "namespace": namespace,
            "labels": {"aipdlc/incident": ident},
        },
        "spec": {
            "title": fields["title"],
            "severity": args.severity,
            "source": fields["source"] or "",
            "symptom": fields["symptom"] or "",
            "analysis": args.analysis or "",
            "scenario": fields["scenario"] or "",
        },
    }

    command = kubectl.split()
    context = os.environ.get("AIPDLC_KIND_CONTEXT", "")
    if context:
        command += ["--context", context]
    command += ["apply", "-f", "-"]

    result = subprocess.run(command, input=json.dumps(manifest),
                            capture_output=True, text=True, check=False)
    if result.returncode != 0:
        die(f"the incident cannot be written in the cluster: {result.stderr.strip()}")
    print(f"{ident} {fields['title']} ({args.severity})")
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)

    if args.group == "task":
        return {
            "add": task_add,
            "list": task_list,
            "show": task_show,
            "prioritize": task_prioritize,
        }[args.action](args)
    if args.group == "incident":
        return {
            "add": incident_add,
            "list": incident_list,
            "show": incident_show,
        }[args.action](args)
    if args.group == "lesson":
        return {
            "propose": lesson_propose,
            "list": lesson_list,
            "show": lesson_show,
            "approve": lesson_approve,
            "reject": lesson_reject,
        }[args.action](args)
    if args.group == "rules":
        return rules_show(args)
    if args.group == "plan":
        return plan(args)
    parser.error("unknown group")
    return 1


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError) as error:
        die(str(error))


