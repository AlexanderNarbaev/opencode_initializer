#!/usr/bin/env python3
"""Owner-side, single-study broker. No arbitrary prompt, executable, URL or retry."""
import argparse
from datetime import datetime, timezone
import fcntl
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
REVISION = "e94a1059b936e14e13c4f8e43157d4c622bc03a6"
FIXED, DEFAULT = "MiniMax-M3.1-Flash", "MiniMax-M3"
LIMIT = 6
CASES = (
    ("T-W2-001", "core/cycle/cycle.go", 524, 535,
     "Compute the current risk floors for labels [production,infra] and [infra,production] "
     "in this order. Which reduction (min, max, sum) preserves every applicable risk floor? "
     'Return a JSON array [first_number, second_number, "reduction"].', [50, 70, "max"]),
    ("T-W5-002", "core/watch/watch.go", 68, 73,
     'For Expected="200ms" and Observed="150ms", "200ms", "201ms", report the three current '
     'Degraded() booleans. Then the three correct booleans for an inclusive upper latency limit. '
     'Return one flat JSON array of six booleans in that order.', [True, False, True, False, False, True]),
    ("T-W6-002", "core/cmd/aipdlc/mcpserver.go", 114, 146,
     "For the successful tools/call response in this code, give the current JSON Pointer to the first "
     "content text and the correct MCP JSON-RPC 2.0 pointer. Also give the pointer to the method-not-found "
     "error code in a correct response. Return a JSON array of the three strings in order.",
     ["/content/0/text", "/result/content/0/text", "/error/code"]),
)


def public_file(name):
    return subprocess.check_output(["/usr/bin/git", "--no-replace-objects", "show", f"{REVISION}:{name}"],
                                   cwd=ROOT, env={"PATH": "/usr/bin:/bin"}, text=True)


def prompts():
    tasks = {t["id"]: t["title"] for t in map(json.loads, public_file("knowledge/tasks.jsonl").splitlines())}
    for task, path, start, end, question, expected in CASES:
        source = "\n".join(public_file(path).splitlines()[start-1:end])
        prompt = f"{task} {tasks[task]}\n{path}\n{source}\n{question} Output only JSON."
        yield task, prompt, expected


def select(task):
    # Ask W7 for its decision only. This policy grants no execution or network authority.
    policy = {"project": str(ROOT), "default": DEFAULT, "risk_bound": 69, "min_samples": 3,
              "noise": 0.1, "compare": False, "ways": [
                  {"id": model, "model": model, "route": "minimax-coding-plan",
                   "harness": "/usr/bin/false"} for model in (DEFAULT, FIXED)]}
    with tempfile.NamedTemporaryFile("w", dir="/tmp") as config:
        json.dump(policy, config)
        config.flush()
        decision = json.loads(subprocess.check_output(
            [ROOT / "core/bin/aipdlc", "choose", "--task", task, "--json"], cwd=ROOT,
            env={"PATH": "/usr/bin:/bin", "AIPDLC_EXECUTION_POLICY": config.name}, text=True))
    if decision["way"] not in (DEFAULT, FIXED):
        raise ValueError("unexpected selection")
    return decision


def schedule():
    for index, (task, prompt, expected) in enumerate(prompts()):
        selection = select(task)
        arms = [("fixed", FIXED), ("adaptive", selection["way"])]
        for arm, model in arms[::-1] if index % 2 else arms:
            yield {"task": task, "arm": arm, "model": model,
                   "reason": selection["reason"] if arm == "adaptive" else "fixed baseline",
                   "input_sha256": hashlib.sha256(prompt.encode()).hexdigest()}, prompt, expected


def append(stream, record):
    stream.write(json.dumps(record, sort_keys=True) + "\n")
    stream.flush()
    os.fsync(stream.fileno())


def reserve(stream, entry):
    fcntl.flock(stream, fcntl.LOCK_EX)
    stream.seek(0)
    rows = [json.loads(line) for line in stream]
    if len(rows) >= LIMIT or any((r["task"], r["arm"]) == (entry["task"], entry["arm"]) for r in rows):
        raise SystemExit("Reservation refused. The study cannot replay or exceed its owner limit.")
    append(stream, entry)


def request(key, model, prompt):
    if not key.startswith("sk-cp-") or model not in (DEFAULT, FIXED):
        raise SystemExit("Only the authorized subscription is permitted.")
    body = json.dumps({"model": model, "max_tokens": 1800,
                       "messages": [{"role": "user", "content": prompt}]})
    client = http.client.HTTPSConnection("api.minimax.io", timeout=60)
    try:
        client.request("POST", "/anthropic/v1/messages", body, headers={
            "x-api-key": key, "anthropic-version": "2023-06-01", "Content-Type": "application/json"})
        response = client.getresponse()
        if response.status != 200:
            return {"error": f"HTTP {response.status}"}
        msg = json.loads(response.read(1024 * 1024))
        if msg.get("type") != "message" or msg.get("model") != model:
            return {"error": "unexpected provider response or model"}
        usage = msg["usage"]
        answer = "".join(c["text"] for c in msg["content"] if c["type"] == "text")
        return {"tokens_in": int(usage["input_tokens"]), "tokens_out": int(usage["output_tokens"]),
                "answer": answer}
    finally:
        client.close()


def assess(text, expected):
    text = text.strip()
    if text.startswith("```") and text.endswith("```"):
        text = text[3:-3].removeprefix("json").strip()
    try:
        answer = json.loads(text)
    except (ValueError, RecursionError):
        return False
    return json.dumps(answer) == json.dumps(expected)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-prepaid", action="store_true", help="consume the approved W8 allowance once")
    args = parser.parse_args()
    plan = list(schedule())
    if not args.run_prepaid:
        print(json.dumps([row for row, _, _ in plan], indent=2))
        return
    key = os.environ.get("MINIMAX_TOKEN_PLAN_KEY", "")
    if not key.startswith("sk-cp-") or len(plan) != LIMIT:
        raise SystemExit("Subscription credential or plan missing.")
    os.umask(0o077)
    state = Path.home() / ".local/state/aipdlc" / ("W8-" + REVISION)
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    with (state / "reserved.jsonl").open("a+") as ledger, (state / "results.jsonl").open("a") as results:
        for row, prompt, expected in plan:
            row.update(session=secrets.token_hex(16), started_at=datetime.now(timezone.utc).isoformat(),
                       surcharge_usd=0, human_accepted=None, rework=None)
            reserve(ledger, row)
            start = time.monotonic()
            try:
                response = request(key, row["model"], prompt)
                if "answer" in response:
                    answer = response.pop("answer")
                    response["verified"] = assess(answer, expected)
                    response["answer_sha256"] = hashlib.sha256(answer.encode()).hexdigest()
            except (OSError, http.client.HTTPException, ValueError, KeyError, TypeError) as error:
                response = {"error": type(error).__name__}
            row.update(response, duration_ms=round(1000 * (time.monotonic() - start)))
            append(results, row)
            print(row["task"], row["arm"], row.get("error", row.get("verified")), flush=True)
            if "error" in row:
                raise SystemExit("Study stopped. No retries or fallback.")


if __name__ == "__main__":
    main()
