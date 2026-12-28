#!/usr/bin/env python3
"""Compare delivery outcomes, retaining failures, missing observations and owner costs."""
import argparse
import collections
import hashlib
import json
import re
from pathlib import Path

STUDY = Path(__file__).resolve().parents[1] / 'knowledge/change-study.json'
FIELDS = ('author_minutes', 'review_minutes', 'rework_minutes', 'hourly_cost',
          'provider_cost', 'allocated_cost', 'defect_cost', 'delivered_value')
CAUSES = ('prompt', 'missing_context', 'tooling', 'model', 'project', 'other', 'unknown')
IDENTITY = ('task', 'source_sha256', 'input_sha256', 'answer_sha256', 'model', 'context', 'arm',
            'verified', 'tokens_in', 'tokens_out', 'duration_ms', 'edited_sha256', 'started_at')


def identity(a):
    if not isinstance(a, dict) or any(not isinstance(a.get(k), str) or not a[k].strip() or len(a[k]) > 250
                                      for k in ('task', 'arm', 'model', 'context')):
        raise ValueError('invalid attempt label')
    if type(a.get('verified')) is not bool or any(
            type(a.get(k)) is not int or not 0 <= a[k] < 2**53 for k in ('tokens_in', 'tokens_out', 'duration_ms')):
        raise ValueError('invalid attempt measurement')
    for k in ('source_sha256', 'input_sha256', 'answer_sha256', 'edited_sha256'):
        if k == 'edited_sha256' and a.get(k) is None:
            continue
        if not isinstance(a.get(k), str) or not re.fullmatch('[0-9a-f]{64}', a[k]):
            raise ValueError('invalid attempt digest')
    if a.get('started_at') is not None and (not isinstance(a['started_at'], str) or not a['started_at'].strip()):
        raise ValueError('invalid attempt start')
    if 'answer' in a and (not isinstance(a['answer'], str) or
                          hashlib.sha256(a['answer'].encode('utf-8')).hexdigest() != a['answer_sha256']):
        raise ValueError('answer digest mismatch')
    return [a.get(k) for k in IDENTITY]


def template(attempts):
    if not isinstance(attempts, list) or not attempts:
        raise ValueError('expected a nonempty attempt list')
    identities = [identity(a) for a in attempts]
    cases = sorted({(a['task'], a['source_sha256']) for a in attempts})
    return {'currency': 'USD', 'baseline': {'cost': None, 'value': None, 'defects': None,
            'cases': [dict(task=task, source_sha256=digest) for task, digest in cases]},
            'reviews': {r['answer_sha256'] + '-' + str(i): {
                'identity': identities[i],
                **dict.fromkeys(FIELDS), 'accepted': None, 'escaped_defects': None, 'cause': 'unknown'
            } for i, r in enumerate(attempts)}}


def number(value):
    return type(value) in (int, float) and 0 <= value <= 1e12


def group(rows):
    reviewed = [r for _, r in rows if r['accepted'] is not None]
    accepted = sum(r['accepted'] for r in reviewed)
    complete = len(reviewed) == len(rows)
    failed = [(a, r) for a, r in rows if not a['verified'] or r['accepted'] is False]
    tokens = lambda pair: pair[0]['tokens_in'] + pair[0]['tokens_out']
    result = {'attempts': len(rows), 'verified': sum(a['verified'] for a, _ in rows),
              'reviewed': len(reviewed), 'accepted': accepted if reviewed else None,
              'input_tokens': sum(a['tokens_in'] for a, _ in rows),
              'output_tokens': sum(a['tokens_out'] for a, _ in rows),
              'unsuccessful_tokens': sum(map(tokens, failed)),
              'failed_by_cause': dict(collections.Counter(r['cause'] for _, r in failed)),
              'elapsed_ms': sum(a['duration_ms'] for a, _ in rows),
              'tokens_per_accepted': round(sum(map(tokens, rows)) / accepted, 2) if complete and accepted else None}
    for name in FIELDS + ('escaped_defects',):
        values = [r[name] for _, r in rows]
        result[name] = sum(values) if all(map(number, values)) else None
    result.update(total_cost=None, cost_per_accepted=None, net=None, return_ratio=None)
    if all(number(r[k]) for _, r in rows for k in FIELDS[:-1]):
        total = sum((r['author_minutes'] + r['review_minutes'] + r['rework_minutes']) * r['hourly_cost'] / 60
                    + r['provider_cost'] + r['allocated_cost'] + r['defect_cost'] for _, r in rows)
        result.update(total_cost=round(total, 4),
                      cost_per_accepted=round(total / accepted, 4) if complete and accepted else None)
        if complete and result['delivered_value'] is not None:
            net = result['delivered_value'] - total
            result.update(net=round(net, 4), return_ratio=round(net / total, 4) if total else None)
    result.pop('hourly_cost')
    return result


def assess(attempts, owner):
    expected = template(attempts)
    if not isinstance(owner, dict) or not isinstance(owner.get('reviews'), dict) or (
            owner['reviews'].keys() != expected['reviews'].keys()):
        raise ValueError('every attempt needs its matching review record')
    if not isinstance(owner.get('currency'), str) or not re.fullmatch('[A-Z]{3}', owner['currency']):
        raise ValueError('expected a currency code')
    base = owner.get('baseline')
    if not isinstance(base, dict):
        raise ValueError('expected a baseline')
    for k in ('cost', 'value', 'defects'):
        if base.get(k) is not None and (not number(base[k]) or k == 'defects' and type(base[k]) is not int):
            raise ValueError('invalid baseline')
    baseline_complete = all(base.get(k) is not None for k in ('cost', 'value', 'defects'))
    arms = collections.defaultdict(list)
    for i, a in enumerate(attempts):
        key = a['answer_sha256'] + '-' + str(i)
        r = owner['reviews'][key]
        actual = r.get('identity') if isinstance(r, dict) else None
        target = expected['reviews'][key]['identity']
        if actual != target or any(type(x) is not type(y) for x, y in zip(actual, target)):
            raise ValueError('review does not match the attempt; regenerate the template and review again')
        r = {**expected['reviews'][key], **r}
        if r['accepted'] is not None and type(r['accepted']) is not bool or r['cause'] not in CAUSES:
            raise ValueError('invalid review or cause')
        if any(r[k] is not None and not number(r[k]) for k in FIELDS + ('escaped_defects',)):
            raise ValueError('invalid cost, duration or result')
        if r['escaped_defects'] is not None and type(r['escaped_defects']) is not int:
            raise ValueError('invalid defect count')
        if r['accepted'] and not a['verified'] or r['delivered_value'] and not r['accepted']:
            raise ValueError('only accepted, verified work can have delivered value')
        arms[a['arm'], a['model'], a['context']].append((a, r))
    # Compare the exact task snapshots, and only identical prompts within a context.
    expected_cases = expected['baseline']['cases']
    matched = base.get('cases') == expected_cases
    inputs = {}
    for (_, _, context), rows in arms.items():
        cases = sorted((a['task'], a['source_sha256']) for a, _ in rows)
        if cases != [(row['task'], row['source_sha256']) for row in expected_cases]:
            matched = False
        for a, _ in rows:
            key = context, a['task'], a['source_sha256']
            if inputs.setdefault(key, a['input_sha256']) != a['input_sha256']:
                matched = False
    report = []
    for (arm, model, context), rows in arms.items():
        stats = group(rows)
        decision = 'unknown'
        if matched and baseline_complete and stats['net'] is not None and stats['escaped_defects'] is not None:
            if stats['net'] <= 0 or not stats['accepted']:
                decision = 'do not expand'
            else:
                decision = 'review expansion' if (stats['net'] > base['value'] - base['cost']
                          and stats['escaped_defects'] <= base['defects']) else 'do not expand'
        report.append(dict(arm=arm, model=model, context=context, **stats, decision=decision))
    return {'currency': owner['currency'], 'matched_cases': matched, 'groups': report}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--study', type=Path, default=STUDY)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--review', type=Path, help='local owner review file')
    mode.add_argument('--template', action='store_true')
    args = parser.parse_args()
    try:
        attempts = json.loads(args.study.read_text(encoding='utf-8'))['attempts']
        data = json.loads(args.review.read_text(encoding='utf-8')) if args.review else template(attempts)
        print(json.dumps(data if args.template else assess(attempts, data), indent=2, allow_nan=False))
    except (OSError, TypeError, KeyError, UnicodeError, json.JSONDecodeError, RecursionError):
        parser.error('cannot read a valid study or review')
    except ValueError as error:
        parser.error(str(error))


if __name__ == '__main__':
    main()
