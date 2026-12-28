"""Verify task-specific W10 host observations without network access."""
import json
from pathlib import Path
import re
import sys

root = Path(__file__).resolve().parents[2]
proof = json.loads((root / 'knowledge/execution-proof.json').read_text())
registry = json.loads((root / 'knowledge/readiness.json').read_text())
groups = {'team': [2, 16, 17], 'context': [11, 12, 13], 'interop': [5, 6, 7, 10, 14, 22],
          'outcomes': [4, 8, 12, 24], 'risk': [18, 19, 20, 21], 'pilot': [1, 3, 9, 15, 23]}
name = sys.argv[1]


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def output(job):
    result = proof['checks'][job]
    require(result['exit'] == 0 and result['output'], job)
    return result['output']


require({x for group in groups.values() for x in group} == set(range(1, 25)), 'incomplete W10 coverage')
for n in groups[name]:
    row = registry['criteria'][n-1]
    require(row['id'] == f'C{n}' and row['gap'] and row['local'], f'missing evidence C{n}')
    for check in row['local']:
        job, _, test = check.partition('::')
        lines = output(job)
        require(not test or test in lines, f'missing result {check}')

pilot = output('pilot')
if name == 'team':
    metrics = [json.loads(x.split(' ', 1)[1]) for x in pilot if x.startswith('TEAM_METRICS ')]
    require(len(metrics) == 1, 'missing team trial')
    result = metrics[0]
    require(result['clients'] == 5 and result['rounds'] == 10 and result['blocked_at_crash'] == 3 and
            result['revision'] == 13 and result['kill_to_read_ms'] > 0, 'wrong load or incomplete recovery')
    for action, count in {'pull': 40, 'push': 10, 'history': 10, 'conflict': 20}.items():
        stats = result['latency'][action]
        require(stats['count'] == count and 0 < stats['p50_ms'] <= stats['p95_ms'] <= stats['p100_ms'],
                'inconsistent latency for ' + action)
elif name == 'context':
    require(len(output('replay')) == 12 and len(output('reference')) == 3, 'missing replay or controls')
    require('TestReplayRequiresHumanGainOverBothFixedRoutes' in output('core'), 'missing decision control')
elif name == 'interop':
    require('PASS: pilot interop' in pilot and 'PASS: pilot release' in pilot, 'missing local integration')
elif name == 'outcomes':
    require('TestImpactKeepsFailedCostsAndRefusesOffsettingQualityLoss' in output('core'), 'quality regression')
    require('PASS: offline review identity, browser export and CLI parity' in pilot, 'review identity')
elif name == 'risk':
    require('TestAllOutputRisksSurviveClassification' in output('core'), 'overlapping permissions')
    require('TestUndeclaredSensitiveChangeStopsWholeDelivery' in output('core'), 'partial delivery')
elif name == 'pilot':
    require(registry['criteria'][0]['scope'] == 'partial' and proof['external_installations'] is False,
            'local checks cannot certify a site')
    for topic in ('corporate-pilot', 'outcomes', 'aipdlc-team', 'aipdlc-context', 'integrations'):
        blocks = [re.findall(r'^`{3}bash\n(.*?)^`{3}', (root / f'docs/guides/{topic}.{lang}.md').read_text(),
                             re.M | re.S) for lang in ('en', 'ru')]
        require(blocks[0] and blocks[0] == blocks[1], 'different commands in ' + topic)
    require('aipdlc-w10-linux-amd64' in (root / '.github/workflows/test.yml').read_text() and
            'scripts/check-w10-*.sh' in (root / '.github/workflows/lint.yml').read_text(), 'missing W10 workflow')
print('W10', name, 'verified')
