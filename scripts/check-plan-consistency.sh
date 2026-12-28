#!/usr/bin/env bash
# check-plan-consistency.sh — the plan, the requirements and the registry
# must say the same thing.
#
# The system of the machine has three places where the plan of the work
# is written down: the requirements of the system, the plan of the waves
# and the registry of the tasks. They are three views of one thing, and
# three views of one thing that are written by hand drift apart — the
# requirements named a wave that the plan did not have, and the tasks of
# the registry were in a wave that no document mentioned.
#
# The gate reads the three and says whether they agree:
#
#   1. every wave of the requirements exists in the plan;
#   2. every wave of the plan exists in the requirements;
#   3. every criterion of the requirements is named by the plan;
#   4. every task of the registry belongs to a wave that the plan knows.
#
# Bash 3.2 compatible (no associative arrays), like every other gate of
# the project.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

REQUIREMENTS="$PROJECT_ROOT/docs/requirements/aipdlc-requirements.md"
PLAN="$PROJECT_ROOT/docs/plans/aipdlc-vision-2027.md"
REGISTRY="$PROJECT_ROOT/knowledge/tasks.jsonl"

fail=0

say_fail() {
  echo "  ✗ $1" >&2
  fail=$((fail + 1))
}

if [ ! -f "$REQUIREMENTS" ]; then
  echo "plan-consistency: FAIL (the requirements of the system are not there: $REQUIREMENTS)" >&2
  exit 1
fi
if [ ! -f "$PLAN" ]; then
  echo "plan-consistency: FAIL (the plan of the waves is not there: $PLAN)" >&2
  exit 1
fi

# ── The waves of the requirements ───────────────────────────────────────────
#
# The wave is named in the line of the requirement: "- Wave: **W3**." or
# "- Wave: **closed**" for a requirement that is already closed.
requirement_waves="$(grep -oE 'Wave: \*\*W[0-9]+' "$REQUIREMENTS" | grep -oE 'W[0-9]+' | sort -u || true)"

# ── The waves of the plan ──────────────────────────────────────────────────
plan_waves="$(grep -oE '^### W[0-9]+' "$PLAN" | grep -oE 'W[0-9]+' | sort -u || true)"

# ── The criteria of the requirements ───────────────────────────────────────
#
# The table of the criteria is the row that starts with "| C".
criteria="$(grep -E '^\|\s*C[0-9]+\s*\|' "$REQUIREMENTS" | \
  sed -E 's/^\|[[:space:]]*(C[0-9]+).*/\1/' | sort -u || true)"

echo "the waves of the requirements: $(echo "$requirement_waves" | tr '\n' ' ')"
echo "the waves of the plan:        $(echo "$plan_waves" | tr '\n' ' ')"

# ── 1 and 2: the waves agree ──────────────────────────────────────────────
for wave in $requirement_waves; do
  if ! printf '%s\n' "$plan_waves" | grep -qx "$wave"; then
    say_fail "the requirement names the wave $wave, and the plan of the waves does not have it"
  fi
done
for wave in $plan_waves; do
  if ! printf '%s\n' "$requirement_waves" | grep -qx "$wave"; then
    say_fail "the plan has the wave $wave, and no requirement names it"
  fi
done

# ── 3: every criterion is named by the plan ───────────────────────────────
#
# The plan names the criteria in the heading of the wave: "### W1 — The
# release (C5)".
plan_criteria="$(grep -E '^### W[0-9]+' "$PLAN" | \
  grep -oE 'C[0-9]+' | sort -u || true)"
for criterion in $criteria; do
  if ! printf '%s\n' "$plan_criteria" | grep -qx "$criterion"; then
    # A criterion that holds is a criterion that was closed before the
    # waves were written down, and the plan does not have to name it.
    if ! grep -E "^\|[[:space:]]*${criterion}[[:space:]]*\|" "$REQUIREMENTS" | grep -q 'holds'; then
      say_fail "the criterion $criterion is open, and the plan of the waves does not name it"
    fi
  fi
done

# ── 4: every task of the registry is in a wave that the plan knows ────────
if ! python3 - "$REGISTRY" "$PLAN" "$REQUIREMENTS" <<'PYPLAN'
import json, pathlib, re, sys
registry, plan, spec = (pathlib.Path(arg).read_text(encoding="utf-8") for arg in sys.argv[1:])
rows = [json.loads(line) for line in registry.splitlines() if line.strip()]
ids = [r["id"] for r in rows if re.fullmatch(r"T-W\d+-\d+", r["id"])]
waves = set(re.findall(r"^### (W\d+)", plan, re.M))
if {tid.split("-")[1] for tid in ids} != waves:
    raise SystemExit("registry waves disagree with plan")
if len(ids) != len(set(ids)):
    raise SystemExit("duplicate wave task ID")
for name, doc in (("plan", plan), ("requirements", spec)):
    listed = set(re.findall(r"\bT-W\d+-\d+\b", doc))
    if set(ids) != listed:
        raise SystemExit(f"{name} disagrees with registry: {sorted(set(ids)^listed)}")
for row in rows:
    if row["id"] not in ids:
        continue
    criteria = row.get("criteria", [])
    if not criteria or [ac.get("text") for ac in criteria] != row.get("acceptance"):
        raise SystemExit(f"unbound acceptance for {row['id']}")
    if any(not ac.get("required") or not ac.get("expected") or not ac.get("check") for ac in criteria):
        raise SystemExit(f"incomplete criterion for {row['id']}")
    if not row.get("checks"):
        raise SystemExit(f"no checks for {row['id']}")
    if any(not (pathlib.Path(sys.argv[1]).parent.parent / f).is_file() for f in row["checks"]):
        raise SystemExit(f"missing check for {row['id']}")
PYPLAN
then
  say_fail "task inventory or verification paths differ"
fi

if [ "$fail" -gt 0 ]; then
  echo "plan-consistency: FAIL ($fail disagreement(s) between the requirements, the plan and the registry)" >&2
  exit 1
fi

echo "plan-consistency: OK (the requirements, the plan and the registry say the same thing)"
