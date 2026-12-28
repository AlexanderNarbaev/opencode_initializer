"""Check the actual HTTP API against CLI JSON. Keep all external integrations off."""
import json
import os
from pathlib import Path
import socket
import shutil
import subprocess
import tempfile
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
core = ROOT / "core/bin/aipdlc"
with tempfile.TemporaryDirectory() as home:
    env = dict(PATH=os.environ["PATH"], HOME=home, AIPDLC_ROOT=str(ROOT), AIPDLC_KUBECTL="/bin/false")
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    server = subprocess.Popen(["node", "src/gui/server.js"], cwd=ROOT, env=dict(env, GUI_PORT=str(port)))
    try:
        for _ in range(100):
            try:
                with socket.create_connection(("127.0.0.1", port), timeout=1):
                    break
            except OSError:
                time.sleep(0.05)
        client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        for cmd, endpoint in (("outcomes", "outcomes"), ("readiness", "whereabouts"), ("measure", "measure"), ("plan", "plan")):
            result = json.loads(subprocess.check_output([core, cmd, "--json"], cwd=ROOT, env=env))
            with client.open(f"http://127.0.0.1:{port}/api/aipdlc/{endpoint}", timeout=20) as response:
                actual = json.load(response)
            if actual != ({"plan": result} if cmd == "plan" else result):
                raise SystemExit(f"CLI and API disagree on {cmd}")
        for profile, code in (("demo", 0), ("pilot", 0), ("production", 1)):
            rc = subprocess.run([core, "readiness", "--profile", profile, "--require"],
                                cwd=ROOT, env=env, stdout=subprocess.DEVNULL).returncode
            if rc != code:
                raise SystemExit(f"unexpected {profile} status")
        # Run the real HTTP API against a separate append-only release history.
        history = Path(home) / "knowledge"
        history.mkdir()
        (history / "releases.jsonl").write_text(
            '{"id":"REL-a","status":"planned"}\n{"id":"REL-a","status":"released"}\n')
        deployment = {"id": "a" * 64, "candidate": {"release_ref": "REL-a", "artifact": {"digest": "b" * 64}}}
        (history / "deployments.jsonl").write_text(json.dumps(deployment) + "\n" +
            json.dumps(dict(deployment, rolled_back_at="2026-12-28T00:00:00Z")) + "\n")
        gui = Path(home) / "src/gui"
        gui.mkdir(parents=True)
        shutil.copy(ROOT / "src/gui/server.js", gui)
        server.terminate()
        server.wait(timeout=10)
        server = subprocess.Popen(["node", "src/gui/server.js"], cwd=home, env=dict(env, GUI_PORT=str(port)))
        for _ in range(100):
            try:
                with client.open(f"http://127.0.0.1:{port}/api/aipdlc/cycle", timeout=2) as response:
                    releases = json.load(response)["releases"]
                break
            except OSError:
                time.sleep(0.05)
        else:
            raise SystemExit("release API unavailable")
        assert len(releases) == 1 and releases[0]["status"] == "released"
        assert releases[0]["deployment"]["rolled_back_at"] and releases[0]["deployment"]["digest"] == "b" * 64
    finally:
        server.terminate()
        server.wait(timeout=10)
print("PASS: CLI and panel agree")
