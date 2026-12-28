"""Use the exported Linux product in a private directory without a source checkout."""
import json
import os
import re
import shutil
from pathlib import Path
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[2]
with tempfile.TemporaryDirectory() as tmp:
    kit = Path(tmp) / 'pilot'
    env = dict(HOME=tmp, PATH=os.environ['PATH'], AIPDLC_GITHUB_REPOSITORY='do-not-export',
               AIPDLC_ROOT='/nonexistent', AIPDLC_EXECUTION_POLICY='/nonexistent')
    tool = root / 'scripts/aipdlc-pilot.py'
    subprocess.run([sys.executable, '-I', tool, 'build', kit, '--binary', sys.argv[1]], env=env, check=True)
    def run(*args, success=True):
        p = subprocess.run([sys.executable, '-I', kit / 'pilot.py', *args], env=env, cwd=tmp,
                           capture_output=True, text=True, timeout=60)
        if (p.returncode == 0) != success:
            raise AssertionError((args, p.returncode, p.stderr[:320]))
        return p.stdout
    subprocess.run([sys.executable, '-I', root / 'tests/ci/review.py', kit], check=True, timeout=105)
    python = sys.executable
    if subprocess.run([python, '-I', '-c', 'import jsonschema'], stderr=subprocess.DEVNULL).returncode:
        python = '/usr/bin/python3'
    subprocess.run([python, '-I', '-B', root / 'tests/ci/field_controls.py', kit], check=True, timeout=120)
    print('PASS: portable C1 evidence and negative controls')
    print('PASS: independent C1 site decisions and reuse refusal')
    run('check')
    run('run')
    run('inspect')
    assert (kit / 'trial/result.txt').read_text().strip() == 'ready'
    assert json.loads(run('feedback'))['review'] == 'awaiting_approval'
    run('run', success=False)
    run('accept', '--by', 'local-reviewer')
    data = run('feedback', '--rating', '4', '--area', 'setup')
    assert json.loads(data)['review'] == 'done' and 'local-reviewer' not in data and tmp not in data
    run('feedback', '--area', 'do-not-export', success=False)
    # Execute the documented project workflow in an unrelated Git repository.
    project = Path(tmp) / 'review-copy'
    gate = project / 'scripts/check.sh'
    gate.parent.mkdir(parents=True)
    gate.write_text('#!/bin/bash\nset -euo pipefail\ntest "$(cat result.txt)" = ready\necho verified\n')
    gate.chmod(0o700)
    shutil.copy(kit / 'worker', Path(tmp) / 'approved-worker')
    subprocess.run(['git', 'init', '-q', project], check=True, env=env)
    guide = (kit / 'README.en.md').read_text()
    commands = re.findall(r'^```bash\n(.*?)^```', guide, re.M | re.S)[-1]
    subprocess.run(['bash', '-euc', commands], cwd=kit, env=dict(env, USER='tester'),
                   check=True, timeout=90, stdout=subprocess.DEVNULL)
    assert json.loads((project / 'knowledge/tasks.jsonl').read_text())['status'] == 'awaiting_approval'
    (kit / 'worker').write_text('exit 0')
    run('check', success=False)
print('PASS: portable pilot, private review, safe feedback and integrity check')
