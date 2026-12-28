"""Ensure diagnostics never echo matched values from a scanner input."""
import json
from pathlib import Path
import subprocess
import sys

SCANNER = Path(__file__).resolve().parents[2] / 'scripts/pii-guard.py'


def scan(raw, status=1):
    p = subprocess.run([sys.executable, '-I', SCANNER], input=raw, text=True, capture_output=True, check=False)
    assert p.returncode == status and 'private@example.org' not in p.stdout + p.stderr
    return json.loads(p.stdout)


def test_diagnostics_only_report_kinds_and_counts():
    sample = 'private@example.org'
    for raw in (sample, json.dumps({'outer': [sample, {'message': sample}]})):
        result = scan(raw)
        assert all(set(x) == {'type', 'count'} for x in result['details'])
    assert scan('clean', 0)['redacted'] == 'clean'


def test_key_and_nested_strings_are_redacted():
    result = scan('{"private@example.org": ["private\\u0040example.org", 5]}')
    assert result['redacted'] == {'[REDACTED:email]': ['[REDACTED:email]', 5]}
    assert result['pii_found'] == 2
