#!/usr/bin/env python3
"""Fill an empty AIPDLC review baseline from private observations without AI."""
import argparse
from decimal import Decimal
import json
from pathlib import Path
import re

MINS = ("author_minutes", "review_minutes", "rework_minutes")
FIELDS = MINS + ("hourly_cost", "allocated_cost", "defect_cost", "escaped_defects", "delivered_value", "accepted")


def unique(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError("Duplicate key")
    return obj


def blank(review):
    currency = review["currency"]
    base = review["baseline"]
    if not re.fullmatch("[A-Z]{3}", currency) or any(base[k] is not None for k in ("cost","value","defects")):
        raise ValueError("Use a review with an empty baseline and a currency code")
    cases = base["cases"]
    if not cases or len({(c["task"],c["source_sha256"]) for c in cases}) != len(cases):
        raise ValueError("Missing or duplicate case")
    for case in cases:
        if set(case) != {"task","source_sha256"} or not re.fullmatch("[0-9a-f]{64}",case["source_sha256"]):
            raise ValueError("Invalid case")
    return dict(currency=currency,cases=[{**c,**dict.fromkeys(FIELDS)} for c in cases])


def join(review, template, data):
    if set(data) != set(template) or data["currency"] != template["currency"]:
        raise ValueError("Different units")
    totals = {"cost": Decimal(0), "value": Decimal(0), "defects": 0}
    for expected, row in zip(template["cases"], data["cases"], strict=True):
        if set(row) != set(expected) or any(row[k] != expected[k] for k in ("task", "source_sha256")):
            raise ValueError("Cases must match")
        accepted = row["accepted"]
        if accepted is not None and type(accepted) is not bool:
            raise ValueError("Invalid decision")
        for k in FIELDS[:-1]:
            n = row[k]
            if n is None:
                continue
            if type(n) not in (int, Decimal) or not 0 <= n <= 10**12:
                raise ValueError("Invalid measurement")
            if k == "escaped_defects" and type(n) is not int:
                raise ValueError("Invalid defect count")
        if row["delivered_value"] and accepted is not True:
            raise ValueError("Unaccepted work cannot earn value")
        # Unknowns propagate separately. All attempts count towards total cost.
        if totals["cost"] is None or any(row[k] is None for k in FIELDS[:6]):
            totals["cost"] = None
        else:
            minutes = sum(Decimal(row[k]) for k in MINS)
            totals["cost"] += minutes * row["hourly_cost"] / 60 + row["allocated_cost"] + row["defect_cost"]
        if totals["value"] is None or row["delivered_value"] is None or accepted is None:
            totals["value"] = None
        else:
            totals["value"] += row["delivered_value"]
        if totals["defects"] is None or row["escaped_defects"] is None:
            totals["defects"] = None
        else:
            totals["defects"] += row["escaped_defects"]
    for k, total in totals.items():
        if total is not None and total > 10**12:
            raise ValueError("Outside the report range")
        if isinstance(total, Decimal):
            totals[k] = float(round(total, 4))
    return {**review, "baseline": {**review["baseline"], **totals}}


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("review", type=Path)
    action = cli.add_mutually_exclusive_group(required=True)
    action.add_argument("--template",action="store_true")
    action.add_argument("--control",type=Path)
    args = cli.parse_args()
    try:
        review = json.loads(args.review.read_text(encoding="utf-8"),object_pairs_hook=unique)
        output = blank(review)
        if args.control:
            control = json.loads(args.control.read_text(encoding="utf-8"),parse_float=Decimal,object_pairs_hook=unique)
            output = join(review,output,control)
        print(json.dumps(output, indent=2, allow_nan=False))
    except (KeyError,ValueError,TypeError,ArithmeticError,OSError,AttributeError):
        cli.error("Check case order, units, observations and that the original baseline is empty")


if __name__ == "__main__":
    main()
