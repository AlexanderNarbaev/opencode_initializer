"""Replay a training incident, a human decision fixture and a corrected retry on a private copy."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

binary = Path(sys.argv[1]).resolve(strict=True)
base = Path(__file__).resolve().parents[2]
if not (base / 'scripts/aipdlc.py').exists():
    base = binary.parent


def run(*args, fails=False):
    proc = subprocess.run(args, cwd=project, env=env, capture_output=True, text=True, timeout=60)
    if (proc.returncode != 0) != fails:
        raise RuntimeError((args, proc.returncode, proc.stderr[:300]))
    return proc.stdout


def registry(*args):
    return run(sys.executable, '-I', '-B', base / 'scripts/aipdlc.py', *args)


def cycle(word, fails=False):
    worker.write_text('#!/bin/bash\nset -eu\necho ' + word + ' > result.txt\n')
    worker.chmod(0o700)
    return json.loads(run(binary, 'cycle', '--task', 'T-LEARN', '--json', fails=fails))


with tempfile.TemporaryDirectory(prefix='aipdlc-learning-') as work:
    home = Path(work)
    project = home / 'project'
    worker = home / 'worker'
    env = dict(PATH=os.environ['PATH'], HOME=work, USER='fixture', ISOLATED_CIRCUIT='true',
               AIPDLC_KUBECTL='/bin/false', AIPDLC_ROOT=str(project), AIPDLC_HARNESS=str(worker))
    (project / 'knowledge').mkdir(parents=True)
    (project / 'scripts').mkdir()
    shutil.copytree(base / 'contracts', project / 'contracts')
    run('git', 'init', '-q')
    for name, body in [('exists', 'test -s result.txt'), ('correct', 'grep -Fxq ready result.txt')]:
        check = project / 'scripts' / (name + '.sh')
        check.write_text('#!/bin/bash\nset -eu\n' + body + '\necho verified\n')
        check.chmod(0o700)
    snapshot = hashlib.sha256(check.read_bytes()).hexdigest()
    run(binary, 'requirement', 'add', 'Report', '--by', 'fixture', '--criterion', 'File exists',
        '--check', 'scripts/exists.sh', '--expected', 'verified')
    registry('task', 'add', 'Report', '--id', 'T-LEARN', '--requirement', 'REQ-001', '--artifacts', 'result.txt')
    registry('incident', 'add', 'Incorrect result', '--severity', 'high', '--source', 'local',
             '--symptom', 'Wrong word', '--scenario', 'Check output')
    registry('lesson', 'propose', '--incident', 'INC-001', '--title', 'Check output',
             '--lesson', 'Verify the value', '--rules', 'Validate output', '--script', 'scripts/correct.sh',
             '--checklist', 'Check content')
    # A mere proposal cannot block work.
    assert cycle('wrong')['status'] == 'awaiting_approval'
    run(binary, 'approve', '--task', 'T-LEARN', '--by', 'fixture-reviewer', '--refuse', '--reason', 'wrong')
    registry('lesson', 'approve', 'L-001', '--by', 'fixture-reviewer')
    bad = cycle('wrong', fails=True)
    assert any(c['name'] == 'Validate output' and c['status'] == 'fail' for c in bad['verdict']['checks'])
    good = cycle('ready')
    assert good['status'] == 'awaiting_approval'
    assert any(c['name'] == 'Validate output' and c['status'] == 'pass' for c in good['verdict']['checks'])
    private = home / 'private.json'
    private.write_text(run(binary, 'outcomes', '--template'))
    run(binary, 'approve', '--task', 'T-LEARN', '--by', 'fixture-reviewer')
    run(binary, 'outcomes', '--assessment', private, '--json', fails=True)
    summary = json.loads(run(binary, 'outcomes', '--json'))
    assert summary['attempts'] == 3 and summary['confirmed_lessons'] == 1 and summary['accepted_first_attempt'] == 0
    assert summary['impact'] is None and summary['reworked'] == 1 and summary['rules'] == 1
    sheet = json.loads(run(binary, 'outcomes', '--template'))
    sheet['currency'] = 'USD'
    item = sheet['cases'][0]
    item.update(control_accepted=True, same_checks=True)
    for key in ('work', 'without_ai'):
        item[key].update(source_sha256=snapshot, author_minutes=10 if key=='work' else 20, review_minutes=5,
                         mentor_minutes=5, rework_minutes=0, hourly_minor=6000, provider_minor=0,
                         allocated_minor=50, defect_minor=0, value_minor=5000, escaped_defects=0,
                         independent_repeat=True)
    private.write_text(json.dumps(sheet))
    result = json.loads(run(binary, 'outcomes', '--assessment', private, '--json'))
    assert result['impact']['net_delta_minor'] == 1000 and result['impact']['decision'] == 'review'
    assert 'fixture-reviewer' not in str(result) and 'T-LEARN' not in str(result)
    item['work']['independent_repeat'] = False
    private.write_text(json.dumps(sheet))
    assert json.loads(run(binary, 'outcomes', '--assessment', private, '--json'))['impact']['decision'] == 'do_not_expand'
print('PASS: private learning cycle, enforced rule, paired effort and independent follow-up')
