#!/usr/bin/env python3
"""Export an offline Linux trial. Run it without a provider, installer, cluster or root."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import runpy
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
TRIAL = HERE / 'trial'


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build(args):
    dest = args.directory.resolve()
    if dest == ROOT or ROOT in dest.parents:
        raise SystemExit('Create the kit outside the project')
    dest.mkdir(mode=0o700)
    if args.binary:
        shutil.copyfile(args.binary, dest / 'aipdlc')
    else:
        subprocess.run(['go', 'build', '-buildvcs=false', '-trimpath', '-o', dest / 'aipdlc', './cmd/aipdlc'],
                       cwd=ROOT / 'core', env=dict(os.environ, CGO_ENABLED='0', GOPROXY='off'), check=True)
    shutil.copyfile(__file__, dest / 'pilot.py')
    for name in ('LICENSE', 'scripts/aipdlc.py', 'scripts/aipdlc-value.py', 'deploy/aipdlc/team.sql',
                 'knowledge/change-study.json', 'src/data/alarms.json', 'src/data/task-sources.json',
                 'src/data/aipdlc-extensions.json'):
        target = dest / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / name, target)
    study = json.loads((dest / 'knowledge/change-study.json').read_text())
    runpy.run_path(str(dest / 'scripts/aipdlc-value.py'))['template'](study['attempts'])
    form = (ROOT / 'deploy/aipdlc/review.html').read_text()
    if form.count('__PUBLIC_STUDY__') != 1:
        raise SystemExit('Review template incomplete')
    sample = json.dumps({'attempts': study['attempts']}).replace('<', r'\u003c')
    (dest / 'Review.html').write_text(form.replace('__PUBLIC_STUDY__', sample))
    for source, name in (
        ('deploy/aipdlc/field.py', 'c1/field.py'),
        ('tests/integration/aipdlc_parity.py', 'c1/parity.py'),
        ('tests/fixtures/aipdlc-parity/harness.sh', 'c1/scenario/harness.sh'),
        ('tests/fixtures/aipdlc-parity/scripts/check-answer.sh', 'c1/scenario/scripts/check-answer.sh'),
        ('tests/ci/team.sh', 'tests/ci/team.sh'),
        ('tests/ci/team_load.py', 'tests/ci/team_load.py'),
    ):
        target = dest / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(ROOT / source, target)
    for path in (ROOT / 'contracts').glob('*.schema.json'):
        (dest / 'contracts').mkdir(exist_ok=True)
        shutil.copyfile(path, dest / 'contracts' / path.name)
    for lang in ('en', 'ru'):
        guide = ROOT / f'docs/guides/corporate-pilot.{lang}.md'
        shutil.copyfile(guide, dest / f'README.{lang}.md')
        shutil.copyfile(guide.with_name(f'outcomes.{lang}.md'), dest / f'outcomes.{lang}.md')
    (dest / 'worker').write_text("""#!/bin/bash
set -euo pipefail
test ! -e knowledge/tasks.jsonl
printf '%s\\n' ready > result.txt
""")
    for name in ('aipdlc', 'worker', 'pilot.py'):
        (dest / name).chmod(0o700)
    manifest = ''.join(f'{sha(p)}  {p.relative_to(dest)}\n' for p in sorted(dest.rglob('*')) if p.is_file())
    (dest / 'SHA256SUMS').write_text(manifest)
    print('SHA256SUMS', sha(dest / 'SHA256SUMS'))


def verify():
    for line in (HERE / 'SHA256SUMS').read_text().splitlines():
        expected, name = line.split('  ', 1)
        path = HERE / name
        if not path.resolve().is_relative_to(HERE) or path.is_symlink() or sha(path) != expected:
            raise SystemExit('Kit integrity check failed')
    for name in ('bash', 'bwrap', 'prlimit', 'git'):
        if not shutil.which(name):
            raise SystemExit(f'Missing prerequisite: {name}')
    subprocess.run(['bwrap', '--unshare-all', '--unshare-user', '--disable-userns', '--die-with-parent',
                    '--ro-bind', '/usr', '/usr', '--symlink', 'usr/bin', '/bin', '--symlink', 'usr/lib', '/lib',
                    '--symlink', 'usr/lib64', '/lib64', '--proc', '/proc', '--dev', '/dev', '--', '/bin/true'],
                   check=True, timeout=10)


def invoke(*cmd):
    env = dict(PATH='/usr/local/bin:/usr/bin:/bin', HOME=str(HERE), ISOLATED_CIRCUIT='true',
               AIPDLC_ROOT=str(TRIAL), AIPDLC_HARNESS=str(HERE / 'worker'), AIPDLC_KUBECTL='/bin/false')
    subprocess.run([HERE / 'aipdlc', *cmd], env=env, cwd=TRIAL, timeout=120, check=True)


def run():
    TRIAL.mkdir()
    (TRIAL / 'knowledge').mkdir()
    shutil.copytree(HERE / 'contracts', TRIAL / 'contracts')
    shutil.copytree(HERE / 'src/data', TRIAL / 'src/data')
    (TRIAL / 'scripts').mkdir()
    gate = TRIAL / 'scripts/check.sh'
    gate.write_text('#!/bin/bash\nset -euo pipefail\ntest "$(cat result.txt)" = ready\necho checked\n')
    gate.chmod(0o700)
    task = dict(id='T-PILOT', priority=10, title='Produce the readiness marker', status='proposed',
                artifacts=['result.txt'], checks=['scripts/check.sh'], acceptance=['Return ready'],
                criteria=[dict(id='AC-PILOT', text='Return ready', check='scripts/check.sh',
                               expected='checked', required=True)])
    (TRIAL / 'knowledge/tasks.jsonl').write_text(json.dumps(task) + '\n')
    invoke('extension', 'check')
    invoke('cycle', '--task', 'T-PILOT', '--timeout', '60')


def feedback(args):
    # Only explicitly enumerated, bounded values can leave this private directory.
    task = json.loads((TRIAL / 'knowledge/tasks.jsonl').read_text())
    if task['id'] != 'T-PILOT' or task['status'] not in ('failed', 'awaiting_approval', 'done', 'rejected'):
        raise SystemExit('No completed trial')
    print(json.dumps(dict(scope='offline-pilot', review=task['status'], area=args.area, rating=args.rating)))


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='action', required=True)
    if Path(__file__).name == 'aipdlc-pilot.py':
        pack = commands.add_parser('build')
        pack.add_argument('directory', type=Path)
        pack.add_argument('--binary', type=Path, help='use an existing build of this revision')
    else:
        commands.add_parser('check')
        commands.add_parser('run')
        commands.add_parser('inspect')
        commands.add_parser('accept').add_argument('--by', required=True)
        report = commands.add_parser('feedback')
        report.add_argument('--rating', type=int, choices=range(1, 6))
        report.add_argument('--area', choices=('setup', 'execution', 'review', 'value', 'integration'))
    args = parser.parse_args()
    if args.action == 'build':
        build(args)
        return
    if args.action == 'feedback':
        feedback(args)
        return
    verify()
    if args.action == 'check':
        print('PASS: offline Linux preflight')
    elif args.action == 'run':
        run()
    elif args.action == 'inspect':
        invoke('tasks', '--json')
        invoke('measure', '--json')
    elif args.action == 'accept':
        invoke('approve', '--task', 'T-PILOT', '--by', args.by)


if __name__ == '__main__':
    try:
        main()
    except (OSError, subprocess.SubprocessError, ValueError, KeyError) as err:
        sys.exit(f'Pilot stopped: {err}')
