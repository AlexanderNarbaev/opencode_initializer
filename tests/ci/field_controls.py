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
                                   'schema_check', 'environment_verified'})
        self.assertIs(row['environment_verified'], False)
        self.assertEqual(row['controls'], ['pass awaiting_approval', 'fail failed'])
        self.assertEqual(row['profiles'], ['local', 'corporate', 'cloud'])
        self.assertNotIn('/private', summary)
        self.assertNotIn('T-parity-', summary)
        self.assertNotIn(str(self.private), summary)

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
