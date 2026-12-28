"""Race independent CLI processes against the disposable database owned by team.sh."""
from concurrent.futures import ThreadPoolExecutor
import json
import math
import os
from pathlib import Path
import shutil
import subprocess
import sys
from time import monotonic_ns


WRITERS = ("alice", "bob", "carol")
CLIENTS = len(WRITERS) + 2
ROUNDS = 5
TASKS = Path("knowledge/tasks.jsonl")


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def client(binary, root, login, *args):
    errors = root / "psql.err"
    env = dict(os.environ, AIPDLC_ROOT=str(root), PGUSER=login, TEST_DB_ERRORS=str(errors))
    start = monotonic_ns()
    result = subprocess.run([binary, "team", *args], env=env, capture_output=True, timeout=25)
    duration = monotonic_ns() - start
    if result.returncode == 0:
        return args[0], result.stdout.decode().strip(), duration
    if (args[0] == "push" and result.returncode == 1 and not result.stdout and
            errors.is_file() and "Revision conflict" in errors.read_text()):
        return "conflict", "", duration
    raise SystemExit(f"{login} {args[0]} failed outside the conflict path")


def latest():
    query = "SELECT jsonb_build_object('revision',revision,'author',author,'principal',principal) " \
            "FROM aipdlc.history ORDER BY revision DESC LIMIT 1"
    return json.loads(subprocess.check_output(["psql", "-XAtw", "-v", "ON_ERROR_STOP=1", "-c", query],
                                              timeout=10))


def race(pool, binary, folder, parent, baseline, metrics):
    copies = {}
    for name in (*WRITERS, "history", "pull"):
        root = copies[name] = folder / name
        shutil.copytree("contracts", root / "contracts")
    updates = {}
    pulls = {name: pool.submit(client, binary, copies[name], name, "pull") for name in WRITERS}
    for name, future in pulls.items():
        _, reply, ns = future.result()
        metrics["pull"].append(ns)
        path = copies[name] / TASKS
        require(reply == f"revision {parent}" and path.read_bytes() == baseline, "incomplete parent")
        row = dict(id=f"T-load-{parent}-{name}", title=f"Change by {name}", priority=10, status="proposed")
        updates[name] = baseline + (json.dumps(row) + "\n").encode()
        path.write_bytes(updates[name])

    jobs = {name: pool.submit(client, binary, copies[name], name, "push", "--revision", str(parent))
            for name in WRITERS}
    for verb in ("history", "pull"):
        jobs[verb] = pool.submit(client, binary, copies[verb], "viewer", verb)
    replies, winners = {}, []
    for name, future in jobs.items():
        action, replies[name], ns = future.result()
        metrics[action].append(ns)
        if action == "push":
            require(replies[name] == f"revision {parent + 1}", "writer acknowledged wrong revision")
            winners.append(name)
    require(len(winners) == 1, "concurrent writers did not produce one commit")
    for name in WRITERS:
        require((copies[name] / TASKS).read_bytes() == updates[name], "writer lost its local edit")
    winner = winners[0]
    expected = dict(role=winner, issuer="test-directory", subject="staff-" + winner, writer=True)
    require(latest() == dict(revision=parent + 1, author=winner, principal=expected), "wrong durable author")
    tip = json.loads(replies["history"].splitlines()[0])["revision"]
    require(tip in (parent, parent + 1), "reader saw an invalid history tip")
    versions = {f"revision {parent}": baseline, f"revision {parent + 1}": updates[winner]}
    require((copies["pull"] / TASKS).read_bytes() == versions.get(replies["pull"]), "torn concurrent pull")
    return updates[winner]


def latency(samples):
    ordered = sorted(samples)
    return {"count": len(samples), **{f"p{p}_ms": round(ordered[math.ceil(p * len(samples) / 100) - 1] / 1e6, 3)
                                    for p in (50, 95, 100)}}


def main(binary, directory, phase, *timestamps):
    base = Path(directory)
    # Only run under the private psql wrapper provisioned by the shell fixture.
    require(phase in ("before", "after") and os.environ.get("TEAM_DB_CONTAINER") and
            shutil.which("psql") == str(base / "psql"), "team.sh must start the load test")
    record = base / "durable.jsonl"
    timings = base / "timings.json"
    if phase == "before":
        parent = 3
        baseline = (base / "check" / TASKS).read_bytes()
        metrics = {k: [] for k in ("pull", "history", "push", "conflict")}
    else:
        parent = 3 + ROUNDS
        baseline = record.read_bytes()
        metrics = json.loads(timings.read_text())
    with ThreadPoolExecutor(max_workers=CLIENTS) as pool:
        for step in range(ROUNDS):
            baseline = race(pool, binary, base / ("load-" + phase) / str(step), parent, baseline, metrics)
            parent += 1
    final = base / ("load-" + phase) / "check"
    shutil.copytree("contracts", final / "contracts")
    _, revision, _ = client(binary, final, "viewer", "pull")
    require(revision == f"revision {parent}" and (final / TASKS).read_bytes() == baseline, "lost commit")
    if phase == "before":
        record.write_bytes(baseline)
        timings.write_text(json.dumps(metrics))
        return
    started, readable = map(int, timestamps)
    require(started < readable and len(metrics["conflict"]) == 2 * ROUNDS * (len(WRITERS) - 1),
            "missing recovery time or expected conflicts")
    report = dict(clients=CLIENTS, rounds=2 * ROUNDS, blocked_at_crash=len(WRITERS), revision=parent,
                  kill_to_read_ms=round((readable - started) / 1e6, 3),
                  latency={kind: latency(values) for kind, values in metrics.items()})
    print("TEAM_METRICS", json.dumps(report, sort_keys=True))


if __name__ == "__main__":
    main(*sys.argv[1:])
