"""Compare persisted local attempts with the operator's actual jobs and verdict."""

import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import signal
import subprocess
import sys
import time
from contextlib import contextmanager


CHECK = "scripts/check-answer.sh"
SCENARIO = {
    "title": "Increment the input",
    "priority": 1000000,
    "acceptance": ["The answer must be 42 followed by a newline"],
    "checks": [CHECK],
    "criteria": [{"id": "AC-PARITY", "text": "The answer must be 42 followed by a newline",
                  "required": True, "check": CHECK, "expected": hashlib.sha256(b"42\n").hexdigest()}],
    "artifacts": ["answer.txt"],
}
TASK = "tasks.aipdlc.opencode-initializer.dev"


def expect(actual, expected, what):
    if actual != expected:
        raise AssertionError(f"{what}: expected {expected!r}, got {actual!r}")


def read_one(registry, table):
    rows = (registry / f"{table}.jsonl").read_text(encoding="utf-8").splitlines()
    expect(len(rows), 1, table)
    return json.loads(rows[0])


def digest(content):
    return hashlib.sha256(content).hexdigest()


def observation(phase, verdict, checks, artifacts, sha, number):
    expected = "pass" if number == 41 else "fail"
    expect(sha, digest(f"{number+1}\n".encode()), "artifact bytes")
    expect(artifacts, SCENARIO["artifacts"], "artifact names")
    expect(verdict, expected, "verdict")
    expect(phase, "awaiting_approval" if expected == "pass" else "failed", "task phase")
    expect([c["name"] for c in checks], [CHECK, "acceptance", "AC-PARITY"], "executed checks")
    expect(checks[0]["status"], expected, "content check")
    expect(checks[0]["detail"], sha, "digest read by the verifier")
    expect(checks[1]["status"], "pass", "file present even in the negative control")
    expect(checks[2]["status"], expected, "explicit acceptance criterion")
    expect(checks[2]["detail"], sha, "criterion digest")
    return dict(phase=phase, verdict=verdict, checks=checks, artifacts=artifacts, sha256=sha)


def measurement(run, executor, task_id):
    expect(run["task_ref"], task_id, "measurement task")
    expect(run["executor"], executor, "measurement executor")
    expect(run["status"], "succeeded", "agent status")
    expect(run["usage_measured"], "estimated", "offline usage")
    if not re.fullmatch(r"[0-9a-f]{64}", run["context_digest"]):
        raise AssertionError("missing context digest")
    if run["tokens_in"] <= 0 or run["tokens_out"] <= 0 or run["finished_at"] < run["started_at"]:
        raise AssertionError("missing or invalid counters")


def local(work, profile, task_id, number):
    home = work / f"{profile}-{number}"
    root = home / "project"
    shutil.copytree(work / "image/project", root)
    registry = root / "knowledge"
    task = dict(SCENARIO, id=task_id, status="proposed", version="1.0.0")
    (registry / "tasks.jsonl").write_text(json.dumps(task) + "\n", encoding="utf-8")
    (root / "input.txt").write_text(f"{number}\n", encoding="utf-8")
    env = dict(PATH="/usr/bin:/bin", HOME=str(home), TMPDIR=str(home),
               AIPDLC_ROOT=str(root), AIPDLC_HARNESS=str(root / "harness.sh"))
    subprocess.run(["git", "init", "-q"], cwd=root, env=env, check=True)
    result = subprocess.run([work / "image/aipdlc", "cycle", "--environment", profile,
                             "--task", task_id, "--timeout", "30"], cwd=root, env=env, timeout=60)
    expect(result.returncode, 0 if number == 41 else 1, "cycle exit code")
    run = read_one(registry, "runs")
    if os.environ.get("AIPDLC_PARITY_REQUIRED") == "1" or os.environ.get("AIPDLC_VALIDATE_CONTRACTS") == "1":
        import jsonschema
        for name in ("task", "run", "operation", "verdict", "evidence"):
            schema = json.loads((root / "contracts" / f"{name}.schema.json").read_text())
            rows = (registry / f"{name}s.jsonl").read_text().splitlines() if name != "evidence" else (
                registry / "evidence.jsonl").read_text().splitlines()
            if not rows:
                raise AssertionError(f"no {name} evidence")
            for line in rows:
                jsonschema.validate(json.loads(line), schema, format_checker=jsonschema.FormatChecker())
    measurement(run, "local", task_id)
    trace = root / ".aipdlc/context" / (run["context_digest"] + ".json")
    expect(digest(trace.read_bytes()), run["context_digest"], "private trace bytes")
    operation = read_one(registry, "operations")
    verdict = read_one(registry, "verdicts")
    state = read_one(registry, "tasks")
    expect((run["environment"], run["executor"], run["task_ref"]), (profile, "local", task_id), "run")
    expect(run["status"], "succeeded", "harness exit")
    expect((operation["environment"], operation["run_ref"]), (profile, run["id"]), "operation")
    expect(verdict["run_ref"], run["id"], "verdict belongs to this run")
    workspace = Path(run["workspace"]).resolve()
    if workspace == root or home not in workspace.parents:
        raise AssertionError(f"unexpected workspace {workspace}")
    sha = digest((workspace / "answer.txt").read_bytes())
    if number == 41:
        expect(digest((root / "answer.txt").read_bytes()), sha, "delivered artifact")
    else:
        expect((root / "answer.txt").exists(), False, "rejected artifact must stay in its workspace")
    print(f"profile={profile} executor=local run={run['id']} sha256={sha}", flush=True)
    return observation(state["status"], verdict["status"], verdict["checks"], verdict["artifacts"], sha, number)


def output(*args, data=None):
    return subprocess.run(args, input=data, text=True, stdout=subprocess.PIPE,
                          check=True, timeout=60).stdout.strip()


def kind_node():
    required = os.environ.get("AIPDLC_PARITY_REQUIRED", "0")
    if required not in ("0", "1"):
        raise ValueError("AIPDLC_PARITY_REQUIRED must be 0 or 1")
    context = os.environ.get("AIPDLC_KIND_CONTEXT", "kind-aipdlc")
    if not re.fullmatch("kind-[a-z0-9][a-z0-9-]*", context):
        raise ValueError("AIPDLC_KIND_CONTEXT must name a Docker kind cluster")
    cluster = context[5:]
    node = cluster + "-control-plane"
    try:
        nodes = output("docker", "ps", "--filter", "label=io.x-k8s.kind.cluster=" + cluster,
                       "--format", "{{.Names}}").splitlines()
    except (FileNotFoundError, subprocess.CalledProcessError):
        nodes = []
    if not nodes and required == "0":
        print(f"SKIP: Docker kind {context} is unavailable. Only local profiles were exercised.")
        return None
    expect(nodes, [node], f"required single-node kind {context}")
    return node


def kube(node, *args, data=None):
    return output("docker", "exec", "-i", node, "kubectl", "--request-timeout=45s",
                  "--namespace=aipdlc", *args, data=data)


@contextmanager
def loaded_image(work, node, tag):
    # The test never overwrites the agent image or sends the project tree to Docker.
    image = "docker.io/library/aipdlc-parity:" + tag
    context = work / "image"
    subprocess.run(["docker", "build", "--network=none", "-q", "-t", image,
                    "-f", Path(__file__).with_name("Dockerfile.parity"), context], check=True, timeout=120)
    try:
        archive = work / "image.tar"
        subprocess.run(["docker", "save", "-o", archive, image], check=True, timeout=90)
        ctr = ["docker", "exec", "-i", node, "ctr", "-n", "k8s.io", "images"]
        with archive.open("rb") as stream:
            subprocess.run([*ctr, "import", "-"], stdin=stream, check=True, timeout=90)
        try:
            yield image
        finally:
            output(*ctr, "rm", image)
    finally:
        output("docker", "image", "rm", image)


@contextmanager
def created_task(node, name, manifest):
    # An old job or claim with this name could otherwise be adopted by the operator.
    resources = [f"job/{name}", f"job/{name}-verdict", f"pvc/{name}-work"]
    expect(kube(node, "get", *resources, "--ignore-not-found", "-o", "name"), "", "unused resource names")
    uid = kube(node, "create", "-f", "-", "-o", "jsonpath={.metadata.uid}", data=json.dumps(manifest))
    if not uid:
        raise AssertionError("API returned no task UID")
    try:
        yield uid
    finally:
        # Have the API enforce the UID atomically, even if a task was replaced during teardown.
        path = f"/apis/{manifest['apiVersion']}/namespaces/aipdlc/tasks/{name}"
        options = dict(apiVersion="v1", kind="DeleteOptions", preconditions={"uid": uid})
        kube(node, "delete", "--raw", path, "-f", "-", data=json.dumps(options))
        kube(node, "wait", "--for=delete", f"{TASK}/{name}", "--timeout=35s")


def cluster(node, image, core_sha, task_id, number):
    name = task_id.lower()
    command = ["bash", "-ec", 'sha256sum /aipdlc/aipdlc; cd /tmp; echo "$1" > input.txt; exec /scenario/harness.sh',
               "parity", str(number)]
    manifest = {
        "apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1", "kind": "Task",
        "metadata": {"name": name, "namespace": "aipdlc"},
        "spec": dict(SCENARIO, image=image, executor="k8s", command=command, timeoutSeconds=60),
    }
    with created_task(node, name, manifest) as uid:
        deadline = time.monotonic() + 150
        while time.monotonic() < deadline:
            task = json.loads(kube(node, "get", TASK, name, "-o", "json"))
            expect(task["metadata"]["uid"], uid, "task UID")
            status = task.get("status", {})
            if status.get("phase") in ("awaiting_approval", "failed", "done", "cancelled"):
                break
            time.sleep(1)
        else:
            raise TimeoutError(f"{name} did not finish: {status}")

        for suffix in ("", "-verdict"):
            job = json.loads(kube(node, "get", "job", name + suffix, "-o", "json"))
            owners = [r["uid"] for r in job["metadata"]["ownerReferences"] if r.get("controller")]
            expect(owners, [uid], "job owner")
            expect(job["spec"]["template"]["spec"]["containers"][0]["image"], image, "job image")
            outcome = "failed" if suffix and number != 41 else "succeeded"
            expect(job["status"].get(outcome), 1, f"{name}{suffix} {outcome}")
        # Read what the agent actually wrote independently from what the check read on the PVC.
        logs = kube(node, "logs", f"job/{name}", "-c", "agent")
        body, marker, payload = logs.rpartition("AIPDLC_MEASUREMENT=")
        expect(marker, "AIPDLC_MEASUREMENT=", "operator measurement")
        measurement(json.loads(payload), "k8s", name)
        binary_sha, binary, sha, artifact = body.split()
        expect((binary_sha, binary), (core_sha, "/aipdlc/aipdlc"), "same core binary")
        expect(artifact, "answer.txt", "agent output")
        print(f"environment=kind executor=k8s uid={uid} sha256={sha}", flush=True)
        return observation(status["phase"], status["verdict"], status["checks"], status["artifacts"], sha, number)


def main(work):
    local_only = os.environ.get("AIPDLC_PARITY_LOCAL_ONLY", "0")
    if local_only not in ("0", "1"):
        raise ValueError("AIPDLC_PARITY_LOCAL_ONLY must be 0 or 1")
    if local_only == "1" and os.environ.get("AIPDLC_PARITY_REQUIRED", "0") != "0":
        raise ValueError("local profiles alone cannot satisfy required kind parity")
    print("Cloud and corporate are isolated local profiles. No external installations are used.", flush=True)
    core_sha = digest((work / "image/aipdlc").read_bytes())
    print(f"core sha256={core_sha}", flush=True)
    tag = secrets.token_hex(10)
    scenarios = {}
    for number in (41, 40):
        task_id = f"T-parity-{tag}-{number}"
        baseline = local(work, "local", task_id, number)
        for profile in ("corporate", "cloud"):
            expect(local(work, profile, task_id, number), baseline, profile)
        scenarios[number] = (task_id, baseline)
        if local_only == "1":
            print(f"PASS: local/corporate/cloud {baseline['verdict']} {baseline['phase']}", flush=True)
    if local_only == "1":
        return 0
    node = kind_node()
    if node is None:
        return 77  # Explicit optional skip for the master test runner.
    kube(node, "rollout", "status", "deployment/aipdlc-operator", "--timeout=35s")
    with loaded_image(work, node, tag) as image:
        for number, (task_id, baseline) in scenarios.items():
            expect(cluster(node, image, core_sha, task_id, number), baseline, "kind parity")
            print(f"PASS: local/corporate/cloud/kind {baseline['verdict']} {baseline['phase']}", flush=True)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    sys.exit(main(Path(sys.argv[1]).resolve()))
