"""Parity must reject a missing required cluster and mismatched evidence."""

import importlib.util
import json
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch


script = Path(__file__).resolve().parents[1] / "integration/aipdlc_parity.py"
spec = importlib.util.spec_from_file_location("aipdlc_parity", script)
parity = importlib.util.module_from_spec(spec)
spec.loader.exec_module(parity)


class ParityTest(unittest.TestCase):
    @patch.object(parity, "output", return_value="")
    def test_missing_kind(self, _output):
        with patch.dict("os.environ", {}, clear=True), patch("builtins.print") as report:
            self.assertIsNone(parity.kind_node())
            self.assertTrue(report.call_args.args[0].startswith("SKIP: "))
        with patch.dict("os.environ", {"AIPDLC_PARITY_REQUIRED": "1"}, clear=True):
            with self.assertRaisesRegex(AssertionError, "required single-node"):
                parity.kind_node()

    @patch.object(parity, "kube")
    def test_no_cleanup_on_name_collision(self, kube):
        kube.side_effect = ["", subprocess.CalledProcessError(1, ["kubectl", "create"])]
        with self.assertRaises(subprocess.CalledProcessError):
            with parity.created_task("node", "name", {}):
                self.fail("a failed create is not a test-owned task")
        self.assertEqual([call.args[1] for call in kube.call_args_list], ["get", "create"])

    @patch.object(parity, "kube")
    def test_cleanup_after_failed_comparison_is_uid_scoped(self, kube):
        kube.side_effect = ["", "our-uid", "", ""]
        with self.assertRaisesRegex(AssertionError, "bad comparison"):
            with parity.created_task("node", "name", {"apiVersion": "group/v1"}):
                raise AssertionError("bad comparison")
        delete = kube.call_args_list[2]
        self.assertEqual(delete.args[1:4], ("delete", "--raw", "/apis/group/v1/namespaces/aipdlc/tasks/name"))
        self.assertEqual(json.loads(delete.kwargs["data"])["preconditions"], {"uid": "our-uid"})

    def test_artifact_name_and_passing_verdict_are_insufficient(self):
        sha = parity.digest(b"42\n")
        checks = [{"name": parity.CHECK, "status": "pass", "detail": "wrong content"},
                  {"name": "acceptance", "status": "pass"},
                  {"name": "AC-PARITY", "status": "pass", "detail": sha}]
        with self.assertRaisesRegex(AssertionError, "digest read"):
            parity.observation("awaiting_approval", "pass", checks, ["answer.txt"], sha, 41)
        checks[0]["detail"] = sha
        with self.assertRaisesRegex(AssertionError, "executed checks"):
            parity.observation("awaiting_approval", "pass", checks[:-1], ["answer.txt"], sha, 41)
        with self.assertRaisesRegex(AssertionError, "task phase"):
            parity.observation("done", "pass", checks, ["answer.txt"], sha, 41)


if __name__ == "__main__":
    unittest.main()
