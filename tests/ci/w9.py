"""Bind W9 task acceptance to independently executed host trials."""
import hashlib
import json
from pathlib import Path
import re
import sys

root = Path(__file__).resolve().parents[2]
proof = json.loads((root / 'knowledge/execution-proof.json').read_text())
registry = json.loads((root / 'knowledge/readiness.json').read_text())
groups = {'team': [16, 17], 'release': [5, 6, 7, 10], 'context': [11, 12],
          'interop': [14, 22], 'changes': [13, 24], 'pilot': [1, 9]}
name = sys.argv[1]


def require(ok, reason):
    if not ok:
        raise SystemExit(reason)


def output(job):
    run = proof['checks'][job]
    require(run['exit'] == 0 and run['output'], job)
    return run['output']


for n in groups[name]:
    row = registry['criteria'][n-1]
    require(row['id'] == f'C{n}' and row['gap'] and row['local'], f'missing scope C{n}')
    for check in row['local']:
        job, _, test = check.partition('::')
        lines = output(job)
        require(not test or test in lines, f'no proof for {check}')
pilot = output('pilot')
if name in ('team', 'release', 'context', 'interop'):
    require('PASS: pilot ' + name in pilot, 'missing disposable trial')
if name == 'team':
    require('PASS: PostgreSQL full history restored, reader denied and writer resumed at the next revision' in pilot,
            'missing PostgreSQL recovery')
if name == 'context':
    for where in ('local', 'k8s'):
        require(any(s.startswith(f'PASS {where} offline fixture') for s in pilot), 'missing steps')
if name == 'release':
    require('PASS: operator metrics include runs, phases and both verdicts' in output('kind'), 'missing metrics')
if name == 'changes':
    require('PASS: offline review identity, browser export and CLI parity' in pilot, 'missing browser check')
    require(len(output('replay')) == 12 and len(output('reference')) == 3, 'incomplete replay')
    require('PASS: code change boundary and outcome controls' in pilot, 'missing outcome controls')
if name == 'interop':
    tracker = json.loads((root / 'knowledge/tracker-study.json').read_text())
    require(tracker['adapter_sha256'] == hashlib.sha256((root / 'core/cmd/aipdlc/source.go').read_bytes()).hexdigest(),
            'tracker source changed')
    observations = tracker['observations']
    require(any(r['received'] > 0 for r in observations) and all(
        r['history_preserved'] and r['received'] == r['inserted'] for r in observations), 'tracker trial failed')
if name == 'pilot':
    require('PASS: verified distribution, bilingual start, offline browser, baseline and damage controls' in pilot,
            'missing distribution checks')
    require('PASS: portable C1 evidence and negative controls' in pilot, 'missing field checks')
    require('PASS: independent C1 site decisions and reuse refusal' in pilot, 'missing owner decision controls')
    require('PASS: scanner diagnostics and nested input' in output('privacy'), 'missing privacy checks')
    workflow = (root / '.github/workflows/test.yml').read_text()
    require(re.search(r'^  push: \{\}$', workflow, re.M) and 'github.run_id' in workflow and
            'bash tests/ci/run_aipdlc_kind.sh' in workflow and 'bash tests/ci/pilot.sh' in workflow,
            'missing push coverage')
    require('PASS: portable pilot, private review, safe feedback and integrity check' in pilot and
            'PASS: bilingual comparison and reviewed sources' in pilot, 'incomplete pilot')
    for page in ('corporate-pilot', 'aipdlc-team', 'aipdlc-context', 'integrations', 'aipdlc-release', 'ai-evaluation'):
        snippets = [re.findall(r'^```bash\n(.*?)^```', (root / f'docs/guides/{page}.{lang}.md').read_text(),
                               re.M | re.S) for lang in ('en', 'ru')]
        require(snippets[0] and snippets[0] == snippets[1], f'different localized commands in {page}')
print('W9', name, 'verified')
