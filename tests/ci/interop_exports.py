#!/usr/bin/env python3
"""Exercise the offline exports against a disposable project and a real core binary."""
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
from hashlib import sha256
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time


SOURCE = Path(__file__).resolve().parents[2]
BINARY = Path(sys.argv[1]).resolve(strict=True)


def timestamp(seconds=0):
    return (datetime.now(timezone.utc) + timedelta(seconds=seconds)).isoformat()


def rows(name):
    path = knowledge / (name + '.jsonl')
    return [json.loads(line) for line in path.read_text().splitlines()] if path.is_file() else []


def snapshot():
    return {p.name: p.read_bytes() for p in knowledge.glob('*.jsonl')}


def run(*args, rc=0, grant='', data=None):
    result = subprocess.run(args, cwd=root, env=dict(env, AIPDLC_INTEROP_ALLOW=grant),
                            text=True, input=data, capture_output=True, timeout=15)
    assert result.returncode == rc, (args, result.returncode, result.stdout, result.stderr)
    assert 'PRIVATE-DIAGNOSTIC' not in result.stdout + result.stderr
    return result


def bundle(kind, payload, event, **fields):
    raw = payload if isinstance(payload, str) else json.dumps(payload)
    report.write_text(raw)
    metadata = dict(version='1.0.0', project='OPS', kind=kind, revision=revision, event=event,
                    exported_at=timestamp(), sha256=sha256(report.read_bytes()).hexdigest())
    metadata.update(fields)
    manifest.write_text(json.dumps(metadata))
    return [BINARY, 'interop', kind, '--manifest', manifest,
            '--sha256', sha256(manifest.read_bytes()).hexdigest(), '--input', report]


def check(cmd, status, inserted, apply=True):
    rc = 3 if status in ('fail', 'incomplete', 'degraded') else 0
    result = run(*cmd, *(['--apply'] if apply else []), rc=rc, grant='OPS:' + cmd[2])
    info = json.loads(result.stdout)
    assert (info['status'], info['inserted']) == (status, inserted), info
    return info


def refuse(cmd, grant=None):
    before = snapshot()
    result = run(*cmd, '--apply', rc=1, grant='OPS:' + cmd[2] if grant is None else grant)
    assert not result.stdout and result.stderr and snapshot() == before


def blocked(task_id):
    result = run(BINARY, 'cycle', '--task', task_id, rc=1)
    assert 'approved requirement' in result.stderr and not rows('runs')


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp).resolve()
    env = dict(PATH=os.environ['PATH'], HOME=tmp, AIPDLC_ROOT=tmp, ISOLATED_CIRCUIT='true',
               GIT_CONFIG_NOSYSTEM='1', GIT_ALLOW_PROTOCOL='', AIPDLC_KUBECTL='/bin/false')
    knowledge = root / 'knowledge'
    knowledge.mkdir()
    config = root / 'src/data'
    config.mkdir(parents=True)
    shutil.copytree(SOURCE / 'contracts', root / 'contracts')
    for name in ('task-sources.json', 'aipdlc-extensions.json', 'alarms.json'):
        shutil.copyfile(SOURCE / 'src/data' / name, config / name)
    report, manifest = root / 'export', root / 'manifest.json'
    run('git', 'init', '-q', '-b', 'trial')
    run('git', 'config', '--local', 'aipdlc.project', 'OPS')
    # Construct an isolated repository without using the host tree, hooks or author.
    run('git', 'fast-import', '--quiet', data=(
        'commit refs/heads/trial\ncommitter Fixture <fixture@example.invalid> 1700000000 +0000\n'
        'data 5\ntrial\nM 100644 inline build.txt\ndata 5\nbuild\n\ndone\n'))
    revision = run('git', 'rev-parse', 'HEAD').stdout.strip()
    artifact = root / 'build.txt'
    artifact.write_text('build')

    issue = {'key': 'OPS-41', 'fields': {'summary': 'Inspect export', 'project': {'key': 'OPS'},
             'description': 'PRIVATE-DIAGNOSTIC', 'status': {'name': 'Done'}},
             'owner': 'admin', 'command': ['false'], 'checks': ['false'], 'approval_ref': 'AP-1'}
    jira = {'startAt': 0, 'total': 1, 'issues': [issue]}
    cmd = bundle('jira', jira, 'page1')
    checked = check(cmd, 'proposed', 0, apply=False)
    assert not snapshot() and checked['task_refs'] == ['T-TS-WORK-jira-OPS-41']
    for scope in ('', 'WEB:jira', 'OPS:junit'):
        refuse(cmd, scope)
    run('git', 'config', '--local', 'aipdlc.project', 'WEB')
    refuse(cmd)
    run('git', 'config', '--local', 'aipdlc.project', 'OPS')
    rights = config / 'rights.json'
    rights.write_text(json.dumps({'version': 1, 'rules': [
        {'capability': 'specify', 'labels': ['jira'], 'decision': 'refuse'}]}))
    refuse(cmd)
    rights.unlink()
    manifest.write_text(manifest.read_text() + ' ')
    refuse(cmd)
    cmd = bundle('jira', jira, 'page1')
    report.write_text('[]')
    refuse(cmd)
    for change in ({'revision': 'a' * 40}, {'exported_at': timestamp(-90000)},
                   {'exported_at': timestamp(60)}, {'project': 'WEB'}, {'approve': True}):
        refuse(bundle('jira', jira, 'page1', **change))
    for bad in (dict(jira, total=2), dict(jira, startAt=1), dict(jira, isLast=False),
                {'issues': [issue, dict(issue, key='WEB-3')]}, {'issues': [issue, issue]},
                {'issues': [dict(issue, fields={'summary': 'line\nbreak'})]},
                '{"issues":[],"issues":[' + json.dumps(issue) + ']}'):
        refuse(bundle('jira', bad, 'page1'))
    refuse(bundle('jira', ' ' * (2 << 20) + json.dumps(jira), 'page1'))
    cmd = bundle('jira', jira, 'page1')
    report.rename(root / 'real')
    report.symlink_to(root / 'real')
    refuse(cmd)
    report.unlink()
    (root / 'real').rename(report)
    def apply_jira(_):
        return json.loads(run(*cmd, '--apply', grant='OPS:jira').stdout)['inserted']

    with ThreadPoolExecutor(max_workers=3) as pool:
        assert sorted(pool.map(apply_jira, range(3))) == [0, 0, 1]
    saved = snapshot()
    check(cmd, 'proposed', 0)
    assert saved == snapshot()
    task, = json.loads(run(BINARY, 'tasks', '--json').stdout)
    assert task['status'] == 'proposed' and task['title'] == 'Inspect export'
    assert not {'owner', 'checks', 'command', 'approval_ref', 'requirement_ref'}.intersection(task)
    blocked(task['id'])
    task['title'] = 'Local revision'
    (knowledge / 'tasks.jsonl').write_text(json.dumps(task) + '\n')
    issue['fields']['summary'] = 'Remote revision'
    refuse(bundle('jira', jira, 'page1'))
    check(bundle('jira', jira, 'page2'), 'proposed', 0)
    assert rows('tasks')[0]['title'] == 'Local revision'
    youtrack = [{'idReadable': 'OPS-41', 'summary': 'Inspect backup', 'project': {'shortName': 'OPS'}}]
    refuse(bundle('youtrack', [dict(youtrack[0], project={'shortName': 'WEB'})], 'batch'))
    check(bundle('youtrack', youtrack, 'batch'), 'proposed', 1)
    assert rows('tasks')[1]['id'] == 'T-TS-WORK-youtrack-OPS-41'

    def junit(xml, event='build', **fields):
        return bundle('junit', xml, event, task_ref=task['id'], **fields)

    good = '<testsuite tests="1"><testcase name="smoke"/></testsuite>'
    refuse(bundle('junit', good, 'unknown', task_ref='T-MISSING'))
    rights.write_text('{"version":1,"rules":[{"capability":"test","decision":"ask"}]}')
    refuse(junit(good))
    rights.unlink()
    for invalid in ('<testsuite/>', good + good, '<!DOCTYPE foo>' + good,
                    good.replace('tests="1"', 'tests="2"'), good.replace('tests="1"', 'errors="1"'),
                    good.replace('smoke"', 'smoke" status="notrun"'),
                    good.replace('smoke"', 'smoke" skipped="true"'),
                    good.replace('tests="1"', 'tests="1" status="failed"'),
                    '<testsuite><testcase name="x"><failed/></testcase></testsuite>'):
        refuse(junit(invalid))
    passed = check(junit('<testsuites tests="1">' + good + '</testsuites>'), 'pass', 0)
    assert passed['tests'] == 1
    bad = ('<testsuite tests="3" failures="1" errors="1" skipped="1">'
           '<testcase name="x"><failure>PRIVATE-DIAGNOSTIC</failure></testcase>'
           '<testcase name="y"><error/></testcase><testcase name="z"><skipped/></testcase></testsuite>')
    refuse(junit(bad, 'delayed', exported_at=timestamp(-60)))
    cmd = junit(bad, 'build2')
    fail = check(cmd, 'fail', 1)
    assert [fail[k] for k in ('tests', 'failures', 'errors', 'skipped')] == [3, 1, 1, 1]
    blocked(fail['task_refs'][0])
    check(cmd, 'fail', 0)
    check(junit('<testsuite><testcase name="x"><skipped/></testcase></testsuite>', 'build3'), 'incomplete', 1)
    assert not rows('verdicts') and not rows('approvals')

    # Only the fixture owner approves a synthetic registry release. No deployment runs.
    release = json.loads(run(BINARY, 'release', 'prepare', '--title', 'Trial', '--version', '1',
                             '--artifacts', 'build.txt', '--rollback-method', 'revert', '--json').stdout)
    labels = dict(__name__='http_error_rate', project='OPS', revision=revision,
                  release=release['id'], unit='percent')

    def sample(value='1', event='s1', age=0, **changes):
        vector = [{'metric': dict(labels, **changes), 'value': [time.time() - age, value]}]
        data = {'status': 'success', 'data': {'resultType': 'vector', 'result': vector}}
        return bundle('prometheus', data, event, release_ref=release['id'],
                      release_digest=release['attestation']['subject_digest'])

    refuse(sample())
    run(BINARY, 'release', 'approve', '--id', release['id'], '--by', 'fixture-owner')
    approvals = rows('approvals')
    rights.write_text('{"version":1,"rules":[{"capability":"research","decision":"refuse"}]}')
    refuse(sample())
    rights.unlink()
    for change in ({'release': 'REL-wrong'}, {'project': 'WEB'}, {'revision': 'f' * 40},
                   {'unit': 'seconds'}, {'__name__': 'pilot_http'}, {'__name__': 'unknown'},
                   {'age': 400}, {'age': -60}, {'value': 'NaN'}, {'value': '120'}):
        refuse(sample(**change))
    cmd = sample('0.99')
    check(cmd, 'healthy', 0)
    refuse(bundle('prometheus', report.read_text(), 'alias', release_ref=release['id'],
                  release_digest=release['attestation']['subject_digest']))
    alarms = config / 'alarms.json'
    original = alarms.read_text()
    modified = json.loads(original)
    rule = next(rule for rule in modified['alarms'] if rule['signal'] == 'http_error_rate')
    rule['threshold'] = 'broken%'
    alarms.write_text(json.dumps(modified))
    refuse(sample(event='bad-rule'))
    alarms.write_text(original)
    check(sample('200', 'latency', __name__='http_latency_p99', unit='milliseconds'), 'healthy', 0, apply=False)
    cmd = sample(event='s2')
    degraded = check(cmd, 'degraded', 1)
    assert degraded['signal'] == 'http_error_rate'
    check(cmd, 'degraded', 0)
    blocked(degraded['task_refs'][0])
    assert rows('tasks')[-1]['release_ref'] == release['id']
    artifact.write_text('changed')
    refuse(sample(event='s3'))
    artifact.write_text('build')
    run(BINARY, 'release', 'rollback', '--id', release['id'], '--by', 'fixture-owner')
    refuse(sample(event='s4'))
    assert rows('approvals') == approvals and not rows('incidents') and not rows('observations')
    assert not rows('runs') and not rows('verdicts') and not rows('deployments')
    plan = json.loads(run(BINARY, 'plan', '--json').stdout)
    assert {p['task']['id'] for p in plan['positions']} == {t['id'] for t in rows('tasks')}
    assert len(rows('imports')) == 8 and all(r['revision'] == revision for r in rows('imports'))
    assert all(b'PRIVATE-DIAGNOSTIC' not in data for data in snapshot().values())

print('PASS: local Jira, YouTrack, JUnit and Prometheus imports with revision and permission controls')
