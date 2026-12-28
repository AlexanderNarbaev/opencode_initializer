#!/usr/bin/env python3
"""Exercise the exact W9 parity scenario locally. Never infer a real site from a profile name."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import secrets
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
KIT = HERE.parent
PROFILES = ('local', 'corporate', 'cloud')
TABLES = {'tasks': 'task', 'runs': 'run', 'operations': 'operation', 'verdicts': 'verdict', 'evidence': 'evidence'}
SOURCES = ('parity.py', 'scenario/harness.sh', 'scenario/scripts/check-answer.sh')


def require(ok, message):
    if not ok:
        raise SystemExit('C1: ' + message)


def read(path, limit=1024*1024):
    require(path.is_file() and not path.is_symlink() and path.stat().st_size <= limit, 'unexpected file')
    return path.read_bytes()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def setup():
    try:
        import jsonschema
    except ImportError:
        raise SystemExit('C1: use an approved Python 3.10+ environment with jsonschema 4.19 or newer.')
    manifest = read(KIT / 'SHA256SUMS')
    reject = 'kit or fixture changed'
    members = set()
    for line in manifest.decode().splitlines():
        expected, name = line.split('  ', 1)
        path = KIT / name
        require(path.resolve().is_relative_to(KIT) and name not in members, reject)
        require(digest(read(path, 64*1024*1024)) == expected, reject)
        members.add(name)
    require({p.name for p in (KIT / 'contracts').iterdir()} ==
            {Path(k).name for k in members if k.startswith('contracts/')}, reject)
    require({'aipdlc', 'pilot.py', 'c1/field.py'} | {'c1/' + k for k in SOURCES} <= members, reject)
    validators = {}
    for table, kind in TABLES.items():
        schema = json.loads(read(KIT / 'contracts' / (kind + '.schema.json')))
        cls = jsonschema.validators.validator_for(schema)
        cls.check_schema(schema)
        validators[table] = cls(schema, format_checker=jsonschema.FormatChecker())
    return runpy.run_path(str(HERE / 'parity.py')), validators, digest(manifest)


def collect(out, parity):
    env = dict(PATH='/usr/bin:/bin', ISOLATED_CIRCUIT='true', AIPDLC_VALIDATE_CONTRACTS='1')
    os.environ.clear()
    os.environ.update(env)
    subprocess.run([sys.executable, '-I', '-B', KIT / 'pilot.py', 'check'], env=env,
                   check=True, stdout=subprocess.DEVNULL, timeout=30)
    out.mkdir(mode=0o700)
    with tempfile.TemporaryDirectory(prefix='c1-', dir='/tmp') as temp:
        work = Path(temp)
        project = work / 'image/project'
        (project / 'knowledge').mkdir(parents=True)
        (project / 'scripts').mkdir()
        for name in SOURCES:
            if name.startswith('scenario/'):
                shutil.copy(HERE / name, project / name.split('/', 1)[1])
        shutil.copytree(KIT / 'contracts', project / 'contracts')
        shutil.copy(KIT / 'aipdlc', work / 'image/aipdlc')
        tag = secrets.token_hex(10)
        for number in (41, 40):
            task = f'T-parity-{tag}-{number}'
            for profile in PROFILES:
                parity['local'](work, profile, task, number)
                folder = f'{profile}-{number}'
                root = work / folder / 'project'
                record = out / folder
                record.mkdir()
                for table in TABLES:
                    shutil.copyfile(root / 'knowledge' / (table + '.jsonl'), record / (table + '.jsonl'))
                run = parity['read_one'](root / 'knowledge', 'runs')
                shutil.copyfile(Path(run['workspace']) / 'answer.txt', record / 'answer.txt')
                if number == 41:
                    shutil.copyfile(root / 'answer.txt', record / 'delivered.txt')
                shutil.copyfile(root / '.aipdlc/context' / (run['context_digest'] + '.json'), record / 'context.json')
    return tag


def records(record, validators):
    tables = {}
    for table, validator in validators.items():
        rows = [json.loads(line) for line in read(record / (table+'.jsonl')).splitlines()]
        require(len(rows) == (7 if table == 'evidence' else 1), 'missing or extra record')
        for row in rows:
            require(validator.is_valid(row), 'record violates its contract')
        tables[table] = rows if table == 'evidence' else rows[0]
    return tables


def check_case(record, profile, number, task, validators, parity):
    tables = records(record, validators)
    state, run, op, verdict, evidence = (tables[k] for k in TABLES)
    same = parity['expect']
    for field, value in parity['SCENARIO'].items():
        same(state[field], value, 'scenario')
    same(state['id'], task, 'task')
    parity['measurement'](run, 'local', task)
    same(run['environment'], profile, 'profile')
    same(run['id'], 'R-'+task, 'run identity')
    same(run['operation_ref'], op['id'], 'operation')
    same(run['verdict_ref'], verdict['id'], 'verdict')
    same(op['run_ref'], run['id'], 'operation run')
    same(verdict['run_ref'], run['id'], 'verdict run')
    for field in ('environment', 'executor', 'status', 'context_digest', 'tokens_in', 'tokens_out', 'usage_measured'):
        same(op[field], run[field], 'operation data')
    same(digest(read(record / 'context.json')), run['context_digest'], 'trace')
    same([e['id'] for e in evidence], run['evidence_refs'], 'evidence sequence')
    same(len(set(run['evidence_refs'])), len(evidence), 'unique evidence')
    same(verdict['evidence_refs'], run['evidence_refs'], 'verdict evidence')
    for e in evidence:
        same(e['run_ref'], run['id'], 'evidence run')
    same([e['kind'] for e in evidence],
         ['artifact', 'test-result', 'test-result', 'test-result', 'evaluation', 'diff', 'log'], 'evidence kinds')
    for e in evidence[:-1]:
        same(e['trust'], 'verified', 'evidence trust')
    for e, check in zip(evidence[1:5], verdict['checks'] + [verdict['checks'][-1]], strict=True):
        same(e['source'], check['name'], 'evidence source')
        same(e['detail'], check['status'] + ': ' + check['detail'], 'evidence outcome')
    sha = digest(read(record / 'answer.txt'))
    same(evidence[0]['digest'], sha[:16], 'artifact evidence')
    same(evidence[0]['path'], 'answer.txt', 'artifact name')
    same(evidence[5]['digest'], run['diff_digest'], 'diff')
    same(run['changed_files'], ['answer.txt'], 'output scope')
    if number == 41:
        same(digest(read(record / 'delivered.txt')), sha, 'delivered content')
    else:
        require(not os.path.lexists(record / 'delivered.txt'), 'invalid delivery')
    return parity['observation'](state['status'], verdict['status'], verdict['checks'], verdict['artifacts'], sha, number)


def manifest(out):
    entries = {}
    for p in sorted(out.rglob('*')):
        require(not p.is_symlink(), 'symbolic link in private evidence')
        if not p.is_dir() and p != out / 'index.json':
            entries[p.relative_to(out).as_posix()] = digest(read(p))
    return entries


def verify(out, parity, validators, kit_digest):
    index = json.loads(read(out / 'index.json'))
    require(index['kit_sha256'] == kit_digest, 'unrelated trial')
    require(re.fullmatch('[0-9a-f]{20}', index['tag']), 'invalid scenario identity')
    require(manifest(out) == index['files'], 'private evidence changed')
    names = {k + '.jsonl' for k in TABLES} | {'answer.txt', 'context.json'}
    expected = {f'{profile}-{number}/{name}' for profile in PROFILES for number in (40, 41)
                for name in names | ({'delivered.txt'} if number == 41 else set())}
    require(set(index['files']) == expected, 'unexpected evidence files')
    controls = []
    for n in (41, 40):
        results = [check_case(out / f'{p}-{n}', p, n, f"T-parity-{index['tag']}-{n}", validators, parity)
                   for p in PROFILES]
        require(results[0] == results[1] == results[2], 'profile mismatch')
        controls.append(results[0]['verdict'] + ' ' + results[0]['phase'])
    # Only explicit, fixed public fields leave the private review directory.
    # Bind the anonymous marker to this run, never to a host, a person or a project path.
    trial = digest(('c1-v1/' + kit_digest + '/' + index['tag']).encode())[:40]
    return dict(kit_sha256=kit_digest, trial_id=trial, executor='local', profiles=PROFILES,
                controls=controls, schema_check='passed', environment_verified=False)


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('command', choices=['run', 'verify', 'summary'])
    parser.add_argument('directory', type=Path)
    args = parser.parse_args()
    require(not args.directory.is_symlink(), 'choose a real directory')
    out = args.directory.resolve()
    require(not out.is_relative_to(HERE.parent), 'store private records outside the distribution')
    parity, validators, kit_digest = setup()
    if args.command == 'run':
        require(not out.exists(), 'destination exists, choose a new directory')
        tag = collect(out, parity)
        (out / 'index.json').write_text(json.dumps(dict(kit_sha256=kit_digest, tag=tag,
                                                        files=manifest(out)), indent=2)+'\n')
    result = verify(out, parity, validators, kit_digest)
    if args.command == 'summary':
        print(json.dumps(result, sort_keys=True))
    else:
        print('PASS: C1 local execution, schemas, correct output pending review and rejected control')


if __name__ == '__main__':
    try:
        main()
    except (AssertionError, KeyError, IndexError, TypeError, ValueError, OSError, subprocess.SubprocessError) as err:
        sys.exit('C1 stopped. Inspect the private records locally (' + type(err).__name__ + ').')
