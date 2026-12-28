"""Offline checks for each W8 task. Network calls are never part of validation."""
import json
import re
import runpy
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
study = runpy.run_path(str(ROOT / "scripts/aipdlc-study.py"))


def require(value, reason):
    if not value:
        raise ValueError(reason)


def validate_study(report):
    rows = report["attempts"]
    require(report["revision"] == study["REVISION"] and report["provider"] == "minimax-coding-plan"
            and report["max_requests"] == study["LIMIT"] and report["surcharge_usd"] == 0, "unauthorized study")
    require(len(rows) == study["LIMIT"] and report["winner"] is None, "incomplete or unsupported conclusion")
    require(len({row["session"] for row in rows}) == len(rows), "session reused")
    for i, (task, _, _, _, _, _) in enumerate(study["CASES"]):
        pair = rows[i*2:i*2+2]
        require(pair[0]["input_sha256"] == pair[1]["input_sha256"], "different paired inputs")
        order = ["adaptive", "fixed"] if i % 2 else ["fixed", "adaptive"]
        for row, arm in zip(pair, order):
            require(row["arm"] == arm and row["task"] == task and
                    row["model"] == (study["FIXED"] if arm == "fixed" else study["DEFAULT"]), "wrong arm")
            require(row["surcharge_usd"] == 0 and row["human_accepted"] is None and row["rework"] is None,
                    "unsupported price or human decision")
            require(type(row.get("verified")) is bool and row["tokens_in"] > 0 and row["tokens_out"] >= 0
                    and row["duration_ms"] > 0 and "error" not in row, "missing measurement")
            for key in ("input_sha256", "answer_sha256"):
                require(re.fullmatch("[0-9a-f]{64}", row[key]), "invalid digest")


def main(section):
    proof = json.loads((ROOT / "knowledge/execution-proof.json").read_text())
    checks = proof["checks"]
    registry = json.loads((ROOT / "knowledge/readiness.json").read_text())
    if section == "readiness":
        records = registry["criteria"]
        spec = (ROOT / "docs/requirements/aipdlc-requirements.md").read_text()
        ids = re.findall(r"^\| (C\d+) \| (.*?) \| (FR-\d+) \|", spec, re.M)
        require(len(records) == 24 and [(c["id"], c["title"], c["requirement"]) for c in records] == ids,
                "criteria diverge from the requirements")
        for c in records:
            require(c["local"] and c["gap"] and c["finding"], "missing evidence or gap")
            for item in c["local"]:
                suite, _, name = item.partition("::")
                require(checks[suite]["exit"] == 0 and (not name or name in checks[suite]["output"]), item)
        require("TestReadinessRejectsStaleOrMissingEvidence" in checks["core"]["output"], "missing control")
    elif section == "ci":
        require("PASS: required pytest cases" in checks["coverage"]["output"], "skip control")
        require(len(checks["kind"]["output"]) >= 2, "missing kind controls")
        require("PASS: required service cases" in checks["services"]["output"], "service tests")
    elif section == "measurement":
        for name in ("TestMeasureJoinsDecisionsAndAllAttempts", "TestMeasureRejectsDamagedRunData",
                     "TestInfraCannotLowerSensitiveRisk", "TestUnboundAcceptanceBlocksGreenScript",
                     "TestMCPResultIncludesCompletedPlan", "TestReleaseListAndRollbackUseLatestRevision",
                     "TestNumericAlarmThresholds", "TestHistoricalProofRequiresRecordedMeasurements"):
            require(name in checks["core"]["output"], name)
        require(checks["git-cycle"]["exit"] == checks["lifecycle"]["exit"] == 0, "missing cycle")
    elif section == "routing":
        validate_study(json.loads((ROOT / "knowledge/route-study.json").read_text()))
        require("TestUnmatchedCasesNeverChooseAWinner" in checks["core"]["output"], "unpaired control")
        require("PASS: study controls" in checks["study"]["output"], "missing budget controls")
    else:
        raise SystemExit("unknown W8 task")
    print(f"W8 {section} verified")


if __name__ == "__main__":
    main(sys.argv[1])
