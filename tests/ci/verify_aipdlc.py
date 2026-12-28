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
    "core": ("core", ["go", "test", "-json", "-race", "-count=1", "./..."]),
    "operator": ("operator", ["go", "test", "-json", "-count=1", "./..."]),
    "policy": ("core", ["go", "test", "-count=1", "-run", "TestSelectionUses|TestComparisonReservations",
                        "-v", "./cmd/aipdlc"]),
    "writers": (".", ["bash", "tests/integration/test_aipdlc_writers.sh"]),
    "standalone": (".", ["bash", "tests/integration/test_aipdlc_standalone.sh"]),
    "git-cycle": (".", ["bash", "tests/e2e/test_aipdlc.sh"]),
    "coverage": (".", ["bash", "tests/unit/test_ci_coverage.sh"]),
    "privacy": (".", ["python3", "-m", "pytest", "-q", "tests/unit/test_pii_output.py"]),
    "services": (".", ["python3", "tests/ci/services.py"]),
    "study": (".", ["python3", "-I", "tests/ci/study_controls.py"]),
    "lifecycle": (".", ["bash", "tests/unit/test_aipdlc_cycle.sh"]),
    "lesson": (".", ["bash", "tests/unit/test_aipdlc.sh"]),
    "pilot": (".", ["bash", "tests/ci/pilot.sh"]),
    "replay": (".", ["python3", "-I", "scripts/aipdlc-changes.py", "--replay"]),
    "reference": (".", ["python3", "-I", "scripts/aipdlc-changes.py", "--controls"]),
    "kind": (".", ["bash", "tests/ci/run_aipdlc_kind.sh"]),
}


def inputs():
    patterns = ("core/**/*.go", "core/go.mod", "operator/**/*.go", "operator/go.*",
                "operator/config/**/*.yaml", "operator/Dockerfile*", "contracts/*.schema.json",
                ".github/workflows/lint.yml", ".github/workflows/release.yml",
                "scripts/build-release-archive.sh", "scripts/release-notes.sh", "mkdocs.yml", "scripts/pii-guard.py", "tests/unit/test_pii_output.py", "docs/guides/ai-evaluation.*.md",
                "scripts/aipdlc.py", "dev.sh", "scripts/check-aipdlc-evidence.sh",
                "scripts/check-w8-*.sh", "scripts/check-w9-*.sh", "scripts/check-w10-*.sh", "scripts/aipdlc-*.py",
                "knowledge/change-study.json", "knowledge/tracker-study.json", "deploy/aipdlc/*", "deploy/aipdlc/w9/**/*", "deploy/aipdlc/w10/**/*", "docs/guides/outcomes.*.md", "docs/requirements/aipdlc-w10.*.md", "LICENSE",
                "src/data/landscape.json", "src/data/task-sources.json", "src/data/aipdlc-extensions.json",
                "src/data/alarms.json", "scripts/landscape.py", ".github/workflows/landscape.yml",
                "docs/guides/aipdlc-context.*.md", "docs/guides/aipdlc-team.*.md", "docs/guides/aipdlc-release.*.md",
                "docs/guides/integrations.*.md", "docs/comparison.*.md", "docs/guides/corporate-pilot.*.md", "knowledge/readiness.json", "knowledge/route-study.json",
                "scripts/aipdlc-study.py", "src/gui/server.js", "src/gui/index.html",
                "tests/unit/test_aipdlc*.sh", "tests/unit/test_aipdlc_parity.py", "tests/unit/test_ci_coverage.sh", "tests/check_pytest.py",
                "tests/integration/test_infra_containers.py", "tests/run_tests.sh", ".github/workflows/test.yml",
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
                 if line.startswith(("TEAM_METRICS ", "ok\t", "ok  ", "--- PASS: Test", "PASS: local/", "Public Git lifecycle",
                                     "Offline CLI", "PASS:", "RESULTS:", "Results:", "PASS "))]
        if name == "kind":
            # Compare actual compiler output across the exported pilot and kind jobs on this host.
            digests = [line.split("=", 1)[1] for line in result.stdout.splitlines() if line.startswith("core sha256=")]
            if len(digests) != 1 or "PASS: pilot binary " + digests[0] not in results["pilot"]["output"]:
                raise SystemExit("kind and pilot binary digests differ")
            lines.append("PASS: kind binary " + digests[0])
        if name == "privacy":
            lines = ["PASS: scanner diagnostics and nested input"] if any(
                line.startswith("2 passed in ") for line in result.stdout.splitlines()
            ) else []
        if name in ("core", "operator"):
            events = [json.loads(line) for line in result.stdout.splitlines() if line.startswith("{")]
            if any(e["Action"] == "skip" and e.get("Test") for e in events):
                raise SystemExit(f"skipped test in {name}")
            lines = sorted(e["Test"] for e in events if e["Action"] == "pass" and e.get("Test"))
        if not lines:
            raise SystemExit(f"missing test result for {name}")
        results[name] = {"command": command, "cwd": cwd, "exit": result.returncode, "output": lines}
    after = inputs()
    if files != after:
        changed = sorted(k for k in set(files) | set(after) if files.get(k) != after.get(k))
        raise SystemExit(f"implementation changed during verification: {changed}")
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
