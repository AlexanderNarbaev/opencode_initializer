"""Run with python3 -I test_baseline.py /path/to/aipdlc-pilot."""
from pathlib import Path
import copy
import json
import subprocess
import sys
import tempfile
import unittest

PILOT=Path(sys.argv.pop(1)).resolve()
TOOL=Path(__file__).with_name("baseline.py").resolve()
VALUE=PILOT/"scripts/aipdlc-value.py"
PY=[sys.executable,"-I","-B"]

class Baseline(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.review=Path(self.tmp.name)/"review.json"
        self.control=Path(self.tmp.name)/"control.json"
        self.review.write_bytes(subprocess.check_output([*PY,VALUE,"--template"]))
        self.base=json.loads(subprocess.check_output([*PY,TOOL,self.review,"--template"]))
        for row in self.base["cases"]:
            row.update(author_minutes=45,review_minutes=5,rework_minutes=10,hourly_cost=60,
                       allocated_cost=2,defect_cost=3,escaped_defects=1,delivered_value=100,accepted=True)

    def calc(self,valid=True):
        self.control.write_text(json.dumps(self.base))
        result=subprocess.run([*PY,TOOL,self.review,"--control",self.control],capture_output=True)
        if not valid:
            self.assertNotEqual(result.returncode,0)
            self.assertEqual(result.stdout,b"")
            return
        self.assertEqual(result.returncode,0,result.stderr)
        return json.loads(result.stdout)

    def test_rejected_work_still_costs_money(self):
        self.base["cases"][0].update(accepted=False,delivered_value=0)
        enriched=self.calc()
        self.assertEqual(enriched["reviews"],json.loads(self.review.read_text())["reviews"])
        self.assertEqual([enriched["baseline"][k] for k in ("cost","value","defects")],[195,200,3])
        self.review.write_text(json.dumps(enriched))
        report=json.loads(subprocess.check_output([*PY,VALUE,"--review",self.review]))
        self.assertTrue(report["matched_cases"])
        self.assertTrue(all(row["decision"]=="unknown" for row in report["groups"]))
        self.calc(False)

    def test_unknown_cost_is_not_zero(self):
        self.base["cases"][1]["rework_minutes"]=None
        self.assertIsNone(self.calc()["baseline"]["cost"])

    def test_no_invented_acceptance(self):
        self.base["cases"][0].update(accepted=None,delivered_value=None)
        self.assertIsNone(self.calc()["baseline"]["value"])

    def test_refuse_mismatch_or_malformed_inputs(self):
        valid=copy.deepcopy(self.base)
        for bad in [dict(source_sha256="0"*64),dict(hourly_cost=True),dict(accepted=False),
                    dict(escaped_defects=0.5),dict(defect_cost=-1),dict(author_minutes=float("nan")),
                    dict(accepted=1),dict(allocated_cost=float("inf")),dict(extra=10)]:
            self.base=copy.deepcopy(valid)
            self.base["cases"][0].update(bad)
            self.calc(False)
        self.base=copy.deepcopy(valid)
        self.base["currency"]="EUR"
        self.calc(False)
        self.base=copy.deepcopy(valid)
        self.base["cases"].pop()
        self.calc(False)
        self.base=copy.deepcopy(valid)
        self.base["cases"].reverse()
        self.calc(False)

if __name__=="__main__":
    unittest.main()
