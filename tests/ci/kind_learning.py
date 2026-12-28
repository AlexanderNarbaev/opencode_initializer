"""Exercise the shared planner and a synthetic lesson in the freshly created CI cluster."""
from contextlib import ExitStack
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import secrets
import shutil
import subprocess
import sys
import time


ROOT = Path(__file__).resolve().parents[2]
PARITY = runpy.run_path(str(ROOT / "tests/integration/aipdlc_parity.py"))
kube, expect = PARITY["kube"], PARITY["expect"]
RULE = "Check the exact answer"
PRESENT = "scripts/check-present.sh"


def task(node, name, **spec):
    return PARITY["created_task"](node, name, {
        "apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1", "kind": "Task",
        "metadata": {"name": name, "namespace": "aipdlc"}, "spec": dict(title=name, **spec),
    })


def resource(node, kind, name):
    return json.loads(kube(node, "get", kind, name, "-o", "json"))


def priorities(node, binary, env, image):
    path = Path(env["AIPDLC_ROOT"]) / "knowledge/tasks.jsonl"
    rows = [dict(id="early", priority=10), dict(id="late", priority=20),
            dict(id="blocked", priority=1, depends_on=["early"])]

    def check(order):
        path.write_text("".join(json.dumps(dict(row, title=row["id"], status="proposed")) + "\n" for row in rows))
        # Read the independent local registry and the live API with the same binary.
        for source in ("local", "cluster"):
            args = [binary, "plan", "--json"]
            local = dict(env, AIPDLC_KUBECTL="/bin/false")
            if source == "cluster":
                args.append("--from-cluster")
                local = env
            plan = json.loads(subprocess.check_output(args, env=local, timeout=25))["positions"]
            expect([row["task"]["id"] for row in plan], order, source + " plan")
            expect([row.get("waiting_for", []) for row in plan], [[], [], ["early"]], source + " dependencies")

        deadline = time.monotonic() + 40
        while time.monotonic() < deadline:
            tasks = json.loads(kube(node, "get", PARITY["TASK"], "-o", "json"))["items"]
            states = {t["metadata"]["name"]: t.get("status", {}) for t in tasks}
            if all(states[name].get("position") == i and states[name].get("phase") == "pending"
                   for i, name in enumerate(order, 1)) and states["blocked"].get("waitsFor") == ["early"]:
                break
            time.sleep(0.3)
        else:
            raise TimeoutError(f"operator did not replan: {states}")
        expect(kube(node, "get", "job/blocked", "--ignore-not-found", "-o", "name"), "", "blocked job")

    with ExitStack() as stack:
        for row in rows[:2]:
            stack.enter_context(task(node, row["id"], executor="local", priority=row["priority"]))
        stack.enter_context(task(node, "blocked", executor="k8s", priority=1, image=image, dependsOn=["early"]))
        check(["early", "late", "blocked"])
        kube(node, "patch", "task", "late", "--type=merge", "-p", '{"spec":{"priority":3}}')
        rows[1]["priority"] = 3
        check(["late", "early", "blocked"])
    path.unlink()
    print("PASS: kind priority change matches local and cluster plans and preserves dependencies", flush=True)


def verify_task(node, image, approved):
    name = "lesson-after" if approved else "lesson-before"
    # Both agents produce an identical, non-empty but incorrect answer.
    command = ["bash", "-ec", "cd /tmp; echo 40 > input.txt; exec /scenario/harness.sh"]
    with task(node, name, priority=1, image=image, executor="k8s", command=command, timeoutSeconds=60,
              checks=[PRESENT], artifacts=["answer.txt"]) as uid:
        deadline = time.monotonic() + 150
        while time.monotonic() < deadline:
            trial = resource(node, PARITY["TASK"], name)
            expect(trial["metadata"]["uid"], uid, "task identity")
            result = trial.get("status", {})
            if result.get("phase") in ("awaiting_approval", "failed", "done", "cancelled"):
                break
            time.sleep(1)
        else:
            raise TimeoutError(f"lesson trial did not finish: {result}")
        checks = [(PRESENT, "pass")]
        if approved:
            checks.append((RULE, "fail"))
        checks.append(("acceptance", "pass"))
        expect([(c["name"], c["status"]) for c in result["checks"]], checks, "executed checks")
        expect((result["phase"], result["verdict"]), ("failed", "fail") if approved else
               ("awaiting_approval", "pass"), "lesson impact")
        digest = hashlib.sha256(b"41\n").hexdigest()
        expect(kube(node, "logs", "job/" + name, "-c", "agent").split()[0], digest, "agent output")
        if approved:
            expect(digest in result["checks"][1]["detail"], True, "lesson observed the exact artifact")
        for suffix in ("", "-verdict"):
            job = resource(node, "job", name + suffix)
            owners = [ref["uid"] for ref in job["metadata"]["ownerReferences"] if ref.get("controller")]
            expect(owners, [uid], "job owner")
            container = job["spec"]["template"]["spec"]["containers"][0]
            expect(container["image"], image, "same image")
            rules = [v.get("value", "") for v in container["env"] if v["name"] == "AIPDLC_RULES"]
            expect(rules, [RULE + " | " + PARITY["CHECK"] if approved else ""], "lesson delivery")


def lesson(node, image, env):
    def change(*args):
        subprocess.run([sys.executable, "-I", "-B", ROOT / "scripts/aipdlc.py", *args, "--in-cluster"],
                       env=env, check=True, timeout=40)

    change("incident", "add", "Wrong answer accepted", "--id", "INC-001", "--source", "local",
           "--scenario", "A nonempty answer can be incorrect")
    change("lesson", "propose", "--id", "l-001", "--incident", "INC-001", "--title", RULE,
           "--lesson", "Inspect the result, including its newline", "--rules", RULE, "--script", PARITY["CHECK"])
    candidate = resource(node, "lesson", "l-001")
    expect(candidate.get("status", {}).get("phase", "candidate"), "candidate", "unconfirmed lesson")
    verify_task(node, image, False)
    change("lesson", "approve", "l-001", "--by", "synthetic-kind-reviewer")
    approved = resource(node, "lesson", "l-001")
    expect(approved["metadata"]["uid"], candidate["metadata"]["uid"], "lesson identity")
    expect(approved["spec"], candidate["spec"], "unchanged lesson")
    expect(approved["status"]["approvedBy"], "synthetic-kind-reviewer", "fixture reviewer")
    expect(approved["status"]["phase"], "approved", "lesson approval")
    incident = resource(node, "incident", "inc-001")["status"]
    expect((incident["phase"], incident["lessonRefs"]), ("resolved", ["l-001"]), "incident link")
    verify_task(node, image, True)
    print("PASS: kind candidate is inactive and an approved training lesson changes the next verdict", flush=True)


def main(work):
    node = PARITY["kind_node"]()
    if not node or not re.fullmatch(r"aipdlc-[0-9a-f]{16}-control-plane", node):
        raise SystemExit("run only from the disposable kind gate")
    if not (work / "kubeconfig").is_file() or "kind-" + node.removesuffix("-control-plane") not in (
            work / "kubeconfig").read_text():
        raise SystemExit("temporary kind configuration does not match the test node")
    binary = work / "image/aipdlc"
    project = work / "image/project"
    shutil.copytree(ROOT / "tests/fixtures/aipdlc-parity", project)
    shutil.copytree(ROOT / "contracts", project / "contracts")
    (project / "knowledge").mkdir()
    (project / PRESENT).write_text("#!/usr/bin/env bash\nset -euo pipefail\ntest -s /tmp/answer.txt\n")
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-o", binary, "./cmd/aipdlc"],
                   cwd=ROOT / "core", env=dict(os.environ, CGO_ENABLED="0"), check=True, timeout=180)
    env = dict(os.environ, AIPDLC_ROOT=str(project), AIPDLC_KUBECTL=f"docker exec -i {node} kubectl",
               AIPDLC_KIND_CONTEXT="", AIPDLC_NAMESPACE="aipdlc")
    with PARITY["loaded_image"](work, node, secrets.token_hex(10)) as image:
        priorities(node, binary, env, image)
        lesson(node, image, env)


if __name__ == "__main__":
    main(Path(sys.argv[1]).resolve())
