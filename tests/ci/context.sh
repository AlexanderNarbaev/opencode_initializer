#!/usr/bin/env bash
# Compare a deterministic long task with and without compaction, entirely offline.
set -euo pipefail
bin="$(realpath "$1")"
dir="$(mktemp -d /tmp/ct.XXXXXXXX)"
trap 'rm -rf "$dir"' EXIT
python3 -I -B - "$bin" "$dir" <<'PY'
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

binary, base = Path(sys.argv[1]), Path(sys.argv[2])
harness = base / "harness"
harness.write_text("""#!/usr/bin/env bash
set -euo pipefail
prompt="${AIPDLC_CONTEXT_PROMPT:-${!#}}"
[[ "$prompt" == *'Keep  exactly Ω.'* && "$prompt" == *'Approved lesson.'* ]]
[[ "$prompt" == *'Never skip the check.'* && "$prompt" == *'scripts/check.sh'* && "$prompt" != *'Candidate.'* ]]
[[ "$prompt" == *'Highest floor wins.'* && "$prompt" == *'Labels []string'* ]]
[[ "$prompt" == *'for _, label := range request.Task.Labels'* ]]
[[ "$prompt" =~ STEP=([0-9]+) ]]
step="${BASH_REMATCH[1]}"
[[ "$prompt" == *"ITEM=$step."* ]]
printf '%s\\n' "$step" >> answer.txt
echo '{"type":"usage","tokens":{"input":1,"output":1}}'
""")
harness.chmod(0o700)
steps = list(range(1, 17))
expected = "".join(f"{n}\n" for n in steps).encode()
sha = hashlib.sha256(expected).hexdigest()
noise = "λ unrelated text\r\n" * 4000
parts = [
    {"id": "noise", "text": noise},
    {"id": "floor", "text": "Highest floor wins.", "required": True},
    {"id": "type", "text": "Labels []string"},
    {"id": "example", "text": "for _, label := range request.Task.Labels", "requires": ["type"]},
] + [{"id": str(n), "text": f"ITEM={n}.", "requires": ["example"]} for n in steps]
instructions = [{"id": str(n), "text": f"STEP={n}", "refs": [str(n)]} for n in steps]
task = dict(id="T-LONG", title="Write the ordered list", priority=1, status="proposed",
            checks=["scripts/check.sh"], artifacts=["answer.txt"],
            criteria=[dict(id="AC-LONG", text="Complete ordered output", required=True,
                           check="scripts/check.sh", expected=sha)])
totals = {}
for executor in ("local", "k8s"):
    for full in (False, True):
        root = base / (executor + str(int(full)))
        registry = root / "knowledge"
        (registry / "rules").mkdir(parents=True)
        shutil.copytree("contracts", root / "contracts")
        (root / "scripts").mkdir()
        check = root / "scripts/check.sh"
        check.write_text(f'#!/usr/bin/env bash\nset -euo pipefail\nhash="$(sha256sum answer.txt)"\necho "${{hash%% *}}"\n[[ "${{hash%% *}}" = {sha} ]]\n')
        check.chmod(0o700)
        (registry / "tasks.jsonl").write_text(json.dumps(task)+"\n")
        (registry / "rules/default.checklist.json").write_text(json.dumps(dict(name="default", items=["Keep  exactly Ω."])))
        (registry / "entries.jsonl").write_text(json.dumps(dict(id="L-1", status="approved", approved_by="fixture",
                                                               lesson="Approved lesson.", rules=["Never skip the check."]))+"\n")
        (registry / "candidates.jsonl").write_text('{"id":"L-2","lesson":"Candidate.","status":"candidate"}\n')
        plan = base / "plan.json"
        plan.write_text(json.dumps(dict(budget_bytes=100000 if full else 1000, full=full, parts=parts, steps=instructions)))
        env = dict(PATH="/usr/bin:/bin", HOME=str(base), TMPDIR=str(base), AIPDLC_ROOT=str(root),
                   AIPDLC_CONTEXT_PLAN=str(plan), AIPDLC_HARNESS=str(harness))

        def call(*args, ok=True):
            result = subprocess.run([binary, *args], cwd=root, env=env, stdout=subprocess.PIPE, timeout=45)
            if (result.returncode == 0) != ok:
                raise AssertionError((args, result.returncode, result.stdout[:500]))
            return result.stdout

        if executor == "local":
            preview = json.loads(call("context", "preview", "--task", task["id"], "--json"))
            assert not (registry / "runs.jsonl").exists() and not (registry / "manifests.jsonl").exists()
            assert not (root / ".aipdlc/context").exists() and not (root / "answer.txt").exists()
            assert preview["budget_bytes"] == (100000 if full else 1000)
            out = json.loads(call("cycle", "--task", task["id"], "--json"))
            run, verdict = out["run"], out["verdict"]
            assert verdict["status"] == "pass"
            assert any(c["name"] == "AC-LONG" and c["detail"] == sha for c in verdict["checks"])
            trace = json.loads(call("context", "restore", "--digest", run["context_digest"]))
            keys = ("id", "bytes", "full_bytes", "relevant_bytes", "taken", "omitted")
            assert preview["steps"] == [{k: s[k] for k in keys if k in s} for s in trace["steps"]]
            assert call("context", "restore", "--digest", run["context_digest"], "--part", "noise") == noise.encode()
        else:
            env.update(AIPDLC_TASK_ID=task["id"], AIPDLC_TASK_TITLE=task["title"], AIPDLC_TASK_CHECKS=task["checks"][0],
                       AIPDLC_TASK_CRITERIA=json.dumps(task["criteria"]))
            run = json.loads(call("context", "pod", "--", str(harness)).split(b"AIPDLC_MEASUREMENT=")[1])
            data = (base / ".aipdlc/context" / (run["context_digest"] + ".json")).read_bytes()
            assert hashlib.sha256(data).hexdigest() == run["context_digest"]
            trace = json.loads(data)
        assert run["executor"] == executor and run["status"] == "succeeded"
        assert run["usage_measured"] == "estimated" and run["tokens_in"] > 1
        assert trace["plan"]["parts"] == parts and len(trace["steps"]) == len(steps)
        assert sum(s["tokens_in"] for s in trace["steps"]) == run["tokens_in"]
        for n, s in zip(steps, trace["steps"]):
            assert s["id"] == str(n) and s["exit_code"] == 0
            assert s["bytes"] == len(s["prompt"].encode()) <= trace["plan"]["budget_bytes"]
            assert s["full_bytes"] >= s["bytes"] >= s["relevant_bytes"]
            assert (noise in s["prompt"]) == full
            if not full:
                assert s["taken"] == ["floor", "type", "example", str(n)]
                assert s["bytes"] == s["relevant_bytes"]
        assert subprocess.check_output([check], cwd=root, env=env).strip().decode() == sha
        assert (root / "answer.txt").read_bytes() == expected
        totals[executor, full] = run["tokens_in"]
        if executor == "local":
            path = root / ".aipdlc/context" / (run["context_digest"] + ".json")
            path.unlink()
            call("approve", "--task", task["id"], "--by", "fixture", ok=False)
            call("context", "restore", "--digest", run["context_digest"], ok=False)
    assert totals[executor, False] < totals[executor, True]
    print(f"PASS {executor} offline fixture, {len(steps)} steps, estimated input tokens "
          f"{totals[executor, True]} full / {totals[executor, False]} compact, identical checks and SHA-256 {sha}")

# A later dependency that cannot fit or cannot be found stops every step.
for ref in ("noise", "missing"):
    extra = dict(id="last", text="last", refs=[ref])
    plan.write_text(json.dumps(dict(budget_bytes=1000, parts=parts, steps=[instructions[0], extra])))
    call("context", "pod", "--", "/usr/bin/touch", "unexpected", ok=False)
    assert not (root / "unexpected").exists()

# The portable checks directory sits alongside the original, immutable pilot.
study = Path("knowledge/change-study.json")
if not study.is_file():
    study = Path("../aipdlc-pilot/knowledge/change-study.json")
study = study.resolve(strict=True)
raw = study.read_bytes()
data = json.loads(raw)
args = ["choose", "replay", "--study", str(study), "--json"]
report = json.loads(call(*args, "--serial"))
checks, human = report["checks"], report["human"]
assert [d["prior_pairs"] for d in checks["decisions"]] == [0, 0, 1, 1, 2, 2]
assert [d["model"] for d in checks["decisions"]] == [data["fixed"]] * 4 + [data["default"]] * 2
for arm, passed, tokens in (("fixed", 5, 7617), ("unchanged_default", 6, 3804), ("adaptive", 5, 5830)):
    result = checks[arm]
    assert result["verified"] == passed and result["tokens_in"] + result["tokens_out"] == tokens
    assert result["attempts"] == 6 and result["accepted"] is None
assert checks["winner"] is None and human["winner"] is None
assert human["after_warmup"] == 0 and human["reason"] == "missing timed human reviews"
assert json.loads(call(*args))["checks"]["after_warmup"] == 0
call(*args, "--allow", data["fixed"], ok=False)
assert study.read_bytes() == raw
print("PASS: required context, byte limits and chronological route replay")
PY
