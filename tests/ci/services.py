"""Run the same mandatory service cases and report validation as the CI Python job."""
from pathlib import Path
import subprocess
import sys
import tempfile

with tempfile.TemporaryDirectory() as temp:
    report = Path(temp) / "pytest.xml"
    subprocess.run([sys.executable, "-m", "pytest", "-q", "tests/integration/test_infra_containers.py",
                    f"--junitxml={report}"], check=True)
    subprocess.run([sys.executable, "tests/check_pytest.py", report], check=True)
print("PASS: required service cases")
