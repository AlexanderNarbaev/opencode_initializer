"""Run acceptance on the host. Sandboxed checks validate the resulting receipt offline."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
from datetime import datetime, timezone


ROOT = Path(__file__).resolve().parents[2]
COMMANDS = {
    "core": ("core", ["go", "test", "-race", "-count=1", "./..."]),
    "operator": ("operator", ["go", "test", "-count=1", "./..."]),
    "policy": ("core", ["go", "test", "-count=1", "-run", "TestSelectionUses|TestComparisonReservations",
                        "-v", "./cmd/aipdlc"]),
    "writers": (".", ["bash", "tests/integration/test_aipdlc_writers.sh"]),
    "standalone": (".", ["bash", "tests/integration/test_aipdlc_standalone.sh"]),
    "git-cycle": (".", ["bash", "tests/e2e/test_aipdlc.sh"]),
    "kind": (".", ["bash", "tests/ci/run_aipdlc_kind.sh"]),
}


def inputs():
    patterns = ("core/**/*.go", "core/go.mod", "operator/**/*.go", "operator/go.*",
                "operator/config/**/*.yaml", "operator/Dockerfile*", "contracts/*.schema.json",
                "scripts/aipdlc.py", "dev.sh", "scripts/check-aipdlc-evidence.sh",
                "tests/ci/*", "tests/integration/*aipdlc*", "tests/integration/Dockerfile.parity",
                "tests/e2e/test_aipdlc.sh", "tests/fixtures/aipdlc-parity/**/*")
    paths = sorted({p for pattern in patterns for p in ROOT.glob(pattern) if p.is_file()})
    return {str(path.relative_to(ROOT)): hashlib.sha256(path.read_bytes()).hexdigest() for path in paths}


def main():
    files = inputs()
    results = {}
    for name, (cwd, command) in COMMANDS.items():
        print(f"Running {name}", flush=True)
        result = subprocess.run(command, cwd=ROOT / cwd, stdout=subprocess.PIPE,
                                stderr=subprocess.STDOUT, text=True, timeout=1200)
        if result.returncode:
            print(result.stdout[-2000:])
            raise SystemExit(result.returncode)
        # Record stable result lines only. All other output stays off the registry.
        lines = [line.strip() for line in result.stdout.splitlines()
                 if line.startswith(("ok\t", "ok  ", "--- PASS: Test", "PASS: local/", "Public Git lifecycle",
                                     "Offline CLI", "PASS:", "RESULTS:", "PASS "))]
        if not lines:
            raise SystemExit(f"missing test result for {name}")
        results[name] = {"command": command, "cwd": cwd, "exit": result.returncode, "output": lines}
    if files != inputs():
        raise SystemExit("implementation changed during verification")
    receipt = {"version": "1.0.0", "checked_at": datetime.now(timezone.utc).isoformat(),
               "checks": results, "files": files, "external_installations": False}
    dest = ROOT / "knowledge/execution-proof.json"
    with tempfile.NamedTemporaryFile("w", dir=dest.parent, delete=False) as stream:
        json.dump(receipt, stream, indent=2)
        stream.write("\n")
    os.replace(stream.name, dest)
    subprocess.run(["bash", "scripts/check-aipdlc-evidence.sh"], cwd=ROOT, check=True)


if __name__ == "__main__":
    main()
