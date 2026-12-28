"""Rehearse the offline evidence handoff with the actual exported binary."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(sys.argv.pop(1)).resolve()


class Trial(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory(prefix="c1-test-")
        cls.root = Path(cls.tmp.name) / 'package'
        shutil.copytree(ROOT, cls.root, symlinks=True,
                        ignore=shutil.ignore_patterns('trial', '__pycache__', '.aipdlc'))
        cls.private = Path(cls.tmp.name) / "private"
        cls.execute("run", cls.private)

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    @classmethod
    def execute(cls, *args, fail=False):
        env = dict(os.environ, AIPDLC_EXECUTION_POLICY='/invalid', AIPDLC_GITHUB_REPOSITORY='do/not-use',
                   AIPDLC_ROOT='/invalid', HOME='/private/never-share', AIPDLC_CONTEXT_PLAN='/invalid')
        p = subprocess.run([sys.executable, '-I', '-B', cls.root / 'c1' / 'field.py', *args],
                           env=env, text=True, capture_output=True, timeout=100)
        if (p.returncode == 0) == fail:
            raise AssertionError((args[0], p.returncode, p.stderr[:250]))
        return p.stdout

    def test_existing_folder_is_protected(self):
        self.execute('run', self.private, fail=True)
        self.execute('verify', self.private)

    def test_summary_has_fixed_fields_and_no_private_paths(self):
        summary = self.execute('summary', self.private)
        row = json.loads(summary)
        self.assertEqual(set(row), {'kit_sha256', 'executor', 'profiles', 'controls',
                                   'schema_check', 'environment_verified', 'trial_id'})
        self.assertIs(row['environment_verified'], False)
        self.assertEqual(row['controls'], ['pass awaiting_approval', 'fail failed'])
        self.assertEqual(row['profiles'], ['local', 'corporate', 'cloud'])
        self.assertNotIn('/private', summary)
        self.assertNotIn('T-parity-', summary)
        self.assertNotIn(str(self.private), summary)

    def test_site_decisions_are_explicit_scoped_and_reversible(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            (base / 'knowledge').mkdir()
            shutil.copytree(self.root / 'contracts', base / 'contracts')
            path = base / 'knowledge/site-reviews.jsonl'
            summary = base / 'private-input.json'
            raw = self.execute('summary', self.private)
            first = json.loads(raw)
            kit = first['kit_sha256']
            other = '0' * 64
            env = dict(AIPDLC_ROOT=tmp, PATH='/usr/bin:/bin')
            def call(*args, fail=False):
                before = path.read_bytes() if path.exists() else None
                r = subprocess.run([self.root / 'aipdlc', 'site', *args], env=env,
                                   capture_output=True, text=True, timeout=15)
                self.assertEqual(r.returncode == 0, not fail, (args[0], r.stderr[:160]))
                self.assertNotIn('secret-site-name', r.stderr + r.stdout)
                if fail:
                    self.assertEqual(before, path.read_bytes() if path.exists() else None)
                return r.stdout

            def record(site, decision='approve', digest=kit, flags=('--owner-confirmed','--publish-summary'), fail=False):
                call('record', '--site', site, '--summary', summary, '--kit-sha256', digest,
                     '--decision', decision, *flags, fail=fail)

            def check(corporate, cloud, digest=kit):
                status = json.loads(call('status', '--kit-sha256', digest, '--json'))
                self.assertEqual(status['kit_sha256'], digest)
                self.assertEqual([status['corporate'], status['cloud']], [corporate, cloud])
                self.assertEqual(status['both_approved'], corporate == cloud == 'approved')

            check('pending','pending')
            summary.write_text(raw)
            for flags in [(), ('--owner-confirmed',), ('--publish-summary',)]:
                record('corporate', flags=flags, fail=True)
            record('corporate', digest=other, fail=True)
            record('staging', fail=True)
            record('corporate', 'automatic', fail=True)
            for change in [dict(environment_verified=True), dict(executor='k8s'), dict(controls=['pass']),
                           dict(host='secret-site-name'), dict(schema_check='skipped'), dict(trial_id='unknown'),
                           dict(profiles=['cloud']), dict(environment_verified=None)]:
                summary.write_text(json.dumps(dict(first, **change)))
                record('corporate', fail=True)
            for bad in [raw + raw, raw.replace('{', '{"executor":"local",', 1),
                        raw.replace('executor', 'Executor'), raw.replace('false','0')]:
                summary.write_text(bad)
                record('corporate', fail=True)
            summary.write_text(raw)
            record('corporate')
            check('approved','pending')
            record('cloud', fail=True)
            record('corporate', fail=True)
            second = base / 'separate'
            self.execute('run', second)
            again = self.execute('summary', second)
            self.assertNotEqual(first['trial_id'], json.loads(again)['trial_id'])
            summary.write_text(again)
            record('cloud')
            check('approved','approved')
            check('pending','pending', other)
            record('cloud', 'reject')
            check('approved','rejected')
            record('cloud', fail=True)
            self.assertNotIn(tmp, path.read_text())
            import jsonschema
            schema = json.loads((self.root / 'contracts/site-review.schema.json').read_text())
            for line in path.read_text().splitlines():
                jsonschema.validate(json.loads(line), schema)
            path.write_text(path.read_text() + '{"host":"secret-site-name"}\n')
            call('status', '--kit-sha256', kit, '--json', fail=True)
            record('cloud', fail=True)

    def test_rejects_tampering(self):
        for rel in ('local-41/tasks.jsonl', 'corporate-41/answer.txt', 'cloud-40/verdicts.jsonl',
                    'local-40/operations.jsonl', 'cloud-41/context.json', 'corporate-40/evidence.jsonl',
                    'local-41/delivered.txt', 'cloud-40/runs.jsonl'):
            p = self.private / rel
            saved = p.read_bytes()
            try:
                p.write_bytes(b'{}\n')
                self.execute('summary', self.private, fail=True)
            finally:
                p.write_bytes(saved)
        wrong = self.private / 'corporate-40/delivered.txt'
        wrong.write_bytes(b'41\n')
        try:
            self.execute('verify', self.private, fail=True)
        finally:
            wrong.unlink()

    def test_edited_index_cannot_mask_semantic_changes(self):
        index = self.private / 'index.json'
        original = index.read_bytes()
        for rel, change in (
            ('cloud-40/verdicts.jsonl', {'status': 'pass'}),
            ('local-41/runs.jsonl', {'executor': 'k8s'}),
            ('corporate-41/operations.jsonl', {'run_ref': 'R-T-unrelated'}),
            ('corporate-40/tasks.jsonl', {'priority': None}),
            ('corporate-41/tasks.jsonl', {'status': 'done'}),
        ):
            path = self.private / rel
            data = path.read_bytes()
            try:
                path.write_text(json.dumps(dict(json.loads(data), **change))+'\n')
                row = json.loads(original)
                row['files'][rel] = hashlib.sha256(path.read_bytes()).hexdigest()
                index.write_text(json.dumps(row))
                self.execute('summary', self.private, fail=True)
            finally:
                path.write_bytes(data)
                index.write_bytes(original)

    def test_missing_negative_case_and_new_delivery_are_detected(self):
        index = self.private / 'index.json'
        original = index.read_bytes()
        wrong = self.private / 'local-40/delivered.txt'
        wrong.write_bytes(b'41\n')
        try:
            row = json.loads(original)
            row['files']['local-40/delivered.txt'] = hashlib.sha256(wrong.read_bytes()).hexdigest()
            index.write_text(json.dumps(row))
            self.execute('summary', self.private, fail=True)
        finally:
            index.write_bytes(original)
            wrong.unlink()
        case = self.private / 'corporate-40'
        case.rename(self.private.parent / 'missing')
        try:
            self.execute('verify', self.private, fail=True)
        finally:
            (self.private.parent / 'missing').rename(case)

    def test_modified_kit_and_extra_schema_fail(self):
        new_schema = self.root / 'contracts/surprise.schema.json'
        new_schema.write_bytes(b'{}')
        try:
            self.execute('verify', self.private, fail=True)
        finally:
            new_schema.unlink()
        core = self.root / 'aipdlc'
        data = core.read_bytes()
        try:
            core.write_bytes(data+b'changed')
            self.execute('verify', self.private, fail=True)
        finally:
            core.write_bytes(data)


if __name__ == '__main__':
    unittest.main()
