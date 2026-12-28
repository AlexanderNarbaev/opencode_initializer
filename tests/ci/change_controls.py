"""Fail closed on unsafe edits and unjustified economic claims."""
from copy import deepcopy
import hashlib
import json
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
from unittest.mock import Mock, patch

root = Path(__file__).resolve().parents[2]
broker = runpy.run_path(str(root / 'scripts/aipdlc-changes.py'))
# A fresh CI checkout has no installed selector. No offline mode may call it.
with patch.dict(broker['PREPAID'], select=Mock(side_effect=AssertionError('live selection'))):
    assert len(list(broker['jobs']())) == broker['LIMIT']
for body in ('}\nfunc init(){', '//go:generate other', 'package main', 'return 1\n}\nfunc extra() {'):
    try:
        broker['patch']('func f() int {\n return 0\n}', 'func f() int {', json.dumps({'body': body}))
    except ValueError:
        continue
    raise AssertionError('out-of-scope edit accepted')
value = runpy.run_path(str(root / 'scripts/aipdlc-value.py'))
study = json.loads(value['STUDY'].read_text())
rows = study['attempts']
assert len(rows) == study['limit'] == broker['LIMIT'] and study['revision'] == broker['REV']
assert len(study['reference']) == len(broker['CASES'])
for n, (task, pkg, signature, *_rest) in enumerate(broker['CASES']):
    group = rows[4*n:4*n+4]
    ref = study['reference'][n]
    assert ref['task'] == task and ref['verified'] and not ref['adverse_verified']
    assert {(a['context'], a['arm']) for a in group} == {
        (c, a) for c in ('full', 'focused') for a in ('fixed', 'adaptive')}
    for i, a in enumerate(group):
        assert a['task'] == task and a['source_sha256'] == ref['source_sha256']
        assert a['surcharge_usd'] == 0 and a['human_accepted'] is None
        assert a['input_sha256'] == group[i ^ 1]['input_sha256']
        assert a['model'] == (study['fixed'] if a['arm'] == 'fixed' else study['default'])
        assert a['tokens_in'] > 0 and a['duration_ms'] > 0 and a['tokens_out'] > 0
        assert hashlib.sha256(a['answer'].encode()).hexdigest() == a['answer_sha256']
        broker['patch'](signature + '\n}', signature, a['answer'])
owner = value['template'](rows)
report = value['assess'](rows, owner)['groups']
assert all(r['decision'] == 'unknown' and r['cost_per_accepted'] is None for r in report)
assert sum(r['unsuccessful_tokens'] for r in report) == 1236
owner['baseline'].update(cost=3, value=8, defects=0)
for r, a in zip(owner['reviews'].values(), rows):
    r.update(dict.fromkeys(value['FIELDS'], 0))
    r.update(review_minutes=3, rework_minutes=2, hourly_cost=60, delivered_value=10 if a['verified'] else 0,
             accepted=a['verified'], escaped_defects=0, cause='unknown')
report = value['assess'](rows, owner)['groups']
assert any(r['cost_per_accepted'] == 7.5 and r['decision'] == 'do not expand' for r in report)
assert any(r['cost_per_accepted'] == 5 and r['decision'] == 'review expansion' for r in report)


def refuse(attempts, review):
    try:
        value['assess'](attempts, review)
    except ValueError:
        return
    raise AssertionError('invalid review accepted')


# The same response appears in the public study with two different inputs.
assert rows[1]['answer_sha256'] == rows[2]['answer_sha256'] and rows[1]['context'] != rows[2]['context']
reordered = rows.copy()
reordered[1], reordered[2] = reordered[2], reordered[1]
refuse(reordered, owner)
for field, replacement in {
    'task': 'T-OTHER', 'source_sha256': 'b'*64, 'input_sha256': 'c'*64, 'answer_sha256': 'd'*64,
    'model': 'other-model', 'context': 'other-context', 'arm': 'other-arm', 'verified': False,
    'tokens_in': 0, 'tokens_out': 0, 'duration_ms': 0, 'edited_sha256': None, 'started_at': None,
    'answer': 'different answer',
}.items():
    refuse([dict(rows[0], **{field: replacement}), *rows[1:]], owner)
for field, bad in (('verified', 1), ('tokens_in', True), ('tokens_out', -1), ('duration_ms', 2**53),
                   ('source_sha256', 'a'*63), ('model', ' '), ('answer', None), ('answer', 'wrong')):
    try:
        value['template']([dict(rows[0], **{field: bad})])
    except ValueError:
        continue
    raise AssertionError('invalid attempt in template: ' + field)
old = deepcopy(owner)
first = next(iter(old['reviews'].values()))
first['identity'][7] = 1  # JSON true must not compare equal to a number.
refuse(rows, old)
del first['identity']
refuse(rows, old)
with tempfile.TemporaryDirectory() as tmp:
    review = Path(tmp) / 'old.json'
    review.write_text(json.dumps(old))
    cli = subprocess.run([sys.executable, '-I', root / 'scripts/aipdlc-value.py', '--review', review],
                         capture_output=True, timeout=10)
    assert cli.returncode != 0 and not cli.stdout and cli.stderr and b'Traceback' not in cli.stderr
for field in ('cost', 'value', 'defects'):
    incomplete = deepcopy(owner)
    del incomplete['baseline'][field]
    assert all(r['decision'] == 'unknown' for r in value['assess'](rows, incomplete)['groups'])
    for bad in (True, -1, '0', float('nan')):
        incomplete['baseline'][field] = bad
        refuse(rows, incomplete)
incomplete = deepcopy(owner)
del next(iter(incomplete['reviews'].values()))['review_minutes']
assert value['assess'](rows, incomplete)['groups'][0]['decision'] == 'unknown'
# A strong score on an easier or mismatched sample must not influence rollout.
for field in ('task', 'source_sha256', 'input_sha256'):
    mismatched = [dict(a) for a in rows]
    mismatched[0][field] = 'a' * 64
    matched_owner = deepcopy(owner)
    fresh = value['template'](mismatched)
    for key, review in matched_owner['reviews'].items():
        review['identity'] = fresh['reviews'][key]['identity']
    matched_owner['baseline']['cases'] = fresh['baseline']['cases']
    result = value['assess'](mismatched, matched_owner)
    assert not result['matched_cases'] and all(r['decision'] == 'unknown' for r in result['groups']), field
owner['baseline']['cases'] = []
assert all(r['decision'] == 'unknown' for r in value['assess'](rows, owner)['groups'])
print('PASS: code change boundary and outcome controls')
