"""Exercise the broker offline, without reading a key or making a request."""
import copy
import json
from pathlib import Path
import runpy
import tempfile

here = Path(__file__).resolve().parent
module = runpy.run_path(str(here / "w8.py"))
broker = module["study"]
validate = module["validate_study"]
report = json.loads((here.parents[1] / "knowledge/route-study.json").read_text())
validate(report)
for key, value in (("input_sha256", "0"*64), ("surcharge_usd", 0.01), ("human_accepted", True),
                   ("session", report["attempts"][1]["session"]), ("arm", "adaptive")):
    changed = copy.deepcopy(report)
    changed["attempts"][0][key] = value
    try:
        validate(changed)
    except ValueError:
        continue
    raise SystemExit(f"accepted a changed {key}")
with tempfile.TemporaryFile(mode="w+") as stream:
    for i in range(broker["LIMIT"]):
        broker["reserve"](stream, {"task": str(i), "arm": "fixed"})
    try:
        broker["reserve"](stream, {"task": "extra", "arm": "fixed"})
    except SystemExit:
        pass
    else:
        raise SystemExit("accepted an additional request")
for text, expected, passed in (("[true]",[True],True), ("[1]",[True],False), ("not JSON",[],False)):
    if broker["assess"](text, expected) != passed:
        raise SystemExit("incorrect answer verification")
print("PASS: study controls")
