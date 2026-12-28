#!/usr/bin/env python3
"""Rebuild public Go functions and evaluate the returned edits offline."""
import argparse
from datetime import datetime, timezone
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import secrets
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
PREPAID = runpy.run_path(str(ROOT / 'scripts/aipdlc-study.py'))
REV = '524909ca809809b3bbdd4bd6d944d98e5f6271b2'
LIMIT = 12
CASES = [
    ('T-W2-001', 'cycle', 'func riskFloorOf(request Request) int {',
     'Return the highest floor from request.Task.Labels. production, security, secrets require 70, '
     'infra requires 50, otherwise zero. Order must never reduce the risk.',
     'if riskFloorOf(Request{})!=0 {t.Fatal()}'),
    ('T-W3-001', 'measure', 'func Elapsed(from, to string) *int {',
     'Parse RFC3339 timestamps using time. Return elapsed whole seconds by pointer. '
     'Malformed or reversed intervals return nil. Equal times produce a pointer to zero.',
     '''a:="2026-01-02T00:00:00Z"; b:="2026-01-02T00:00:01.9Z"
 if Elapsed(a,"bad")!=nil||Elapsed("bad",a)!=nil||Elapsed(b,a)!=nil||*Elapsed(a,b)!=1||*Elapsed(a,a)!=0{t.Fatal()}'''),
    ('T-W8-003', 'measure', 'func median(values []int) *float64 {',
     'Compute the median, including zero and fractional halves. Empty input gives nil. '
     'Use sort.Ints. Avoid overflow adding the middle two integers.',
     '''if median(nil)!=nil||*median([]int{8,0,1})!=1||*median([]int{5,0})!=2.5||*median([]int{1<<62,1<<62})!=float64(1<<62){t.Fatal()}''')
]


def git(*cmd):
    return subprocess.check_output(['/usr/bin/git', '--no-replace-objects', *cmd], cwd=ROOT,
                                   env={'PATH': '/usr/bin:/bin'}, text=True)


def split(source, signature):
    start = source.index(signature) + len(signature)
    end = source.index('\n}', start)
    return source[:start], source[end:]


def patch(source, signature, answer):
    content = json.loads(answer)
    if not isinstance(content, dict) or set(content) != {'body'}:
        raise ValueError('expected just the function body')
    body = content['body']
    if not isinstance(body, str) or not 0 < len(body) <= 3000 or re.search(
            r'\b(?:func|go|import|package|unsafe|init|defer|panic|recover|os|exec)\b|//|/\*|\*/|[`\\]', body):
        raise ValueError('unsupported construct')
    # Braces inside literals are forbidden too, so lexical scope is unambiguous.
    level = 0
    for line in body.splitlines():
        for literal in re.findall(r'"[^"]*"|\x27[^\x27]*\x27', line):
            if '{' in literal or '}' in literal:
                raise ValueError('ambiguous literal')
        for c in line:
            level += int(c == '{') - int(c == '}')
            if level < 0:
                raise ValueError('outside function')
    if level:
        raise ValueError('incomplete edit')
    left, right = split(source, signature)
    return left + '\n' + body.strip() + right


def digest(s):
    return hashlib.sha256(s.encode()).hexdigest()


def jobs(*, live=False):
    tasks = {r['id']: r['title'] for r in map(json.loads, git('show', REV + ':knowledge/tasks.jsonl').splitlines())}
    for i, (task, pkg, sig, goal, control) in enumerate(CASES):
        path = f'core/{pkg}/{pkg}.go'
        source = git('show', REV + ':' + path)
        left, right = split(source, sig)
        prefix = left[:-len(sig)]
        decision = PREPAID['select'](task) if live else {'way': PREPAID['DEFAULT']}
        arms = [('fixed', PREPAID['FIXED']), ('adaptive', decision['way'])]
        for j, mode in enumerate(('full', 'focused') if i % 2 == 0 else ('focused', 'full')):
            excerpt = (prefix[-1250:] + sig + '\n /* TODO */' + right[:950]) if mode == 'full' else sig
            prompt = (f'{task} {tasks[task]}\n{path}\n{excerpt}\nImplement only {sig}\n{goal}\n'
                      'Return exactly one JSON object with key "body", a Go function body as a string. '
                      'No signature, enclosing braces, comments, imports, extra functions or Markdown.')
            for arm, model in (arms if (i + j) % 2 == 0 else arms[::-1]):
                yield dict(task=task, context=mode, arm=arm, model=model, input_sha256=digest(prompt),
                           file=path, source_sha256=digest(source)), prompt, source, sig, control


def verify(tree, path, source, control):
    pkg = path.split('/')[1]
    (tree / path).write_text(source)
    (tree / 'core' / pkg / 'change_test.go').write_text(
        f'package {pkg}\nimport "testing"\nfunc TestChange(t *testing.T){{{control}}}\n')
    goroot = subprocess.check_output(['go', 'env', 'GOROOT'], text=True).strip()
    cmd = ['prlimit', '--cpu=80', '--fsize=134217728', '--nofile=1024', '--',
           'bwrap', '--unshare-all', '--unshare-user', '--disable-userns', '--die-with-parent', '--new-session',
           '--clearenv', '--ro-bind', goroot, '/go', '--ro-bind', str(tree / 'core'), '/src',
           '--tmpfs', '/tmp', '--proc', '/proc', '--dev', '/dev',
           '--setenv', 'GOROOT', '/go', '--setenv', 'HOME', '/tmp', '--setenv', 'GOPROXY', 'off',
           '--setenv', 'CGO_ENABLED', '0', '--setenv', 'GOMAXPROCS', '3',
           '--chdir', '/src', '--', '/go/bin/go', 'test', '-count=1', '-run',
           '^Test(Change|InfraCannotLowerSensitiveRisk)$' if pkg == 'cycle' else '^Test', './' + pkg]
    with tempfile.TemporaryFile() as output:
        result = subprocess.run(cmd, stdout=output, stderr=subprocess.STDOUT, timeout=110)
        output.seek(0)
        return result.returncode == 0, output.read(1024)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    mode = cli.add_mutually_exclusive_group()
    mode.add_argument('--run-prepaid', action='store_true')
    mode.add_argument('--controls', action='store_true')
    mode.add_argument('--replay', action='store_true', help='verify recorded edits offline on the pinned Git object')
    args = cli.parse_args()
    plan = list(jobs(live=args.run_prepaid))
    if len(plan) != LIMIT:
        raise SystemExit('unexpected allowance')
    if not args.run_prepaid and not args.controls and not args.replay:
        print(json.dumps([r for r, *_ in plan], indent=2))
        return
    os.umask(0o077)
    state = Path.home() / '.local/state/aipdlc' / ('W9-' + REV)
    with tempfile.TemporaryDirectory() as tmp:
        tree = Path(tmp)
        for path in git('ls-tree', '-r', '--name-only', REV, 'core').splitlines():
            if path.endswith(('.go', 'go.mod')):
                (tree / path).parent.mkdir(exist_ok=True, parents=True)
                (tree / path).write_text(git('show', REV + ':' + path))
        if args.replay:
            rows = json.loads((ROOT / 'knowledge/change-study.json').read_text())['attempts']
            for (row, _, src, sig, control), recorded in zip(plan, rows, strict=True):
                if not all(recorded[k] == v for k, v in row.items()):
                    raise SystemExit('different inputs')
                edited = patch(src, sig, recorded['answer'])
                if digest(edited) != recorded['edited_sha256'] or digest(recorded['answer']) != recorded['answer_sha256']:
                    raise SystemExit('different edit')
                passed, msg = verify(tree, row['file'], edited, control)
                (tree / row['file']).write_text(src)
                if passed != recorded['verified'] or (not passed and b'mismatched types' not in msg and
                                                      b'cannot convert' not in msg and b'invalid case' not in msg):
                    raise SystemExit('different verification or infrastructure failure')
                print('PASS: replay', row['task'], row['context'], row['arm'], passed, flush=True)
            return
        if args.controls:
            for row, _, src, sig, control in plan[::4]:
                ok, msg = verify(tree, row['file'], src, control)
                if not ok:
                    raise SystemExit(msg)
                if verify(tree, row['file'], patch(src, sig, '{"body":"return nil"}' if '*' in sig
                          else '{"body":"return 42"}'), control)[0]:
                    raise SystemExit('bad reference passed')
                print('PASS:', row['task'], 'published implementation and adverse control', flush=True)
                (tree / row['file']).write_text(src)
            return
        key = os.environ.get('MINIMAX_TOKEN_PLAN_KEY', '')
        if not key.startswith('sk-cp-'):
            raise SystemExit('prepaid key required')
        state.mkdir(mode=0o700, parents=True, exist_ok=True)
        with (state / 'reserved.jsonl').open('a+') as ledger, (state / 'results.jsonl').open('a+') as results:
            fcntl.flock(ledger, fcntl.LOCK_EX)
            ledger.seek(0)
            results.seek(0)
            prior = [json.loads(line) for line in ledger]
            done = [json.loads(line) for line in results]
            if len(prior) != len(done) or len(prior) > LIMIT or any('error' in r for r in done):
                raise SystemExit('Incomplete reservation or transport failure. No retries.')
            for n, item in enumerate(prior):
                if not all(item[k] == v for k, v in plan[n][0].items()) or item['session'] != done[n]['session']:
                    raise SystemExit('study inputs changed')
            for row, prompt, src, sig, control in plan[len(prior):]:
                row.update(session=secrets.token_hex(16), started_at=datetime.now(timezone.utc).isoformat(),
                           surcharge_usd=0, human_accepted=None)
                PREPAID['append'](ledger, row)
                start = time.monotonic()
                try:
                    result = PREPAID['request'](key, row['model'], prompt)
                except Exception as exc:
                    result = {'error': type(exc).__name__}
                row['duration_ms'] = round((time.monotonic() - start) * 1000)
                answer = result.pop('answer', '')
                row.update(result)
                if 'error' not in result:
                    row['answer_sha256'] = digest(answer)
                    (state / (row['session'] + '.txt')).write_text(answer)
                    try:
                        edited = patch(src, sig, answer)
                        row['edited_sha256'] = digest(edited)
                        row['verified'], _ = verify(tree, row['file'], edited, control)
                    except (ValueError, RecursionError):
                        row['verified'] = False
                    finally:
                        (tree / row['file']).write_text(src)
                PREPAID['append'](results, row)
                print(row['task'], row['context'], row['arm'], row.get('verified'), flush=True)
                if 'error' in row:
                    raise SystemExit('Transport failure. No retries.')


if __name__ == '__main__':
    main()
