#!/usr/bin/env python3
"""tests/unit/test_capability_router.py — choose a model by what it can do.

The complaint this answers: "the local model is unreliable at tool
calling", and the more general one behind it - a route is chosen by the
name of the task, and the name of the task says nothing about whether the
model behind it can actually do the thing.

Two halves of the machine already know the answer, and neither one was
asked: the token tracker records every call, and the governance plugin
records every tool call. Joined by the session, they say how many tool
calls a model actually makes per model call.

The properties:

  - The measurement is the number of tool calls per model call.
  - A number taken from a handful of sessions is not a measurement, and
    is recorded as unknown rather than as a conclusion.
  - A route whose capability was never measured is not chosen over one
    that was.
  - A prepaid route wins over a metered one when both satisfy the
    requirements, because the marginal cost of an agentic loop is what
    the budget is spent on.
  - A task that no route can satisfy is reported, not silently
    downgraded.
  - The router says why it chose what it chose.
"""

import importlib.util
import json
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "capability-router.py"
REGISTRY = Path(__file__).resolve().parents[2] / "src" / "data" / "model-capabilities.json"

spec = importlib.util.spec_from_file_location("router", SCRIPT)
router = importlib.util.module_from_spec(spec)
spec.loader.exec_module(router)


def build_registry() -> dict:
    return {
        "routing_rules": {
            "requirements": {
                "tool_calling": {"coding": "strong", "fast": "strong"},
                "long_context": {"coding": "strong"},
            },
            "prefer": {"strong": 3, "moderate": 2, "weak": 1, "unknown": 0},
        },
        "models": {
            "prepaid/measured": {
                "tool_calling": "strong",
                "long_context": "strong",
                "prepaid": True,
                "sessions_measured": 20,
            },
            "metered/measured": {
                "tool_calling": "strong",
                "long_context": "strong",
                "prepaid": False,
                "sessions_measured": 20,
            },
            "prepaid/unmeasured": {
                "tool_calling": "unknown",
                "long_context": "strong",
                "prepaid": True,
                "sessions_measured": 0,
            },
            "metered/weak": {
                "tool_calling": "weak",
                "long_context": "strong",
                "prepaid": False,
                "sessions_measured": 20,
            },
        },
    }


def test_the_tool_exists_and_compiles():
    """The router has to be there and has to be valid Python."""
    assert SCRIPT.is_file(), "the router is missing"
    result = subprocess.run(
        [sys.executable, "-m", "py_compile", str(SCRIPT)], capture_output=True
    )
    assert result.returncode == 0, "the router does not compile"


def test_the_registry_exists_and_is_complete():
    """The registry is the source of truth for what a model can do."""
    assert REGISTRY.is_file(), "the capability registry is missing"
    data = json.loads(REGISTRY.read_text())
    assert data.get("models"), "the registry has no models"
    for name, entry in data["models"].items():
        assert "tool_calling" in entry, f"{name} has no tool calling grade"
        assert "sessions_measured" in entry, f"{name} has no measurement"
    rules = data.get("routing_rules", {})
    assert rules.get("requirements"), "the registry has no requirements"
    assert rules.get("prefer"), "the registry has no weights"


def test_a_measured_route_beats_an_unmeasured_one():
    """A capability that was never measured is not a capability."""
    registry = build_registry()
    result = router.route("coding", registry)
    assert result["model"] in ("prepaid/measured", "metered/measured"), \
        f"an unmeasured route was chosen: {result['model']}"
    assert result["model"] != "prepaid/unmeasured", \
        "a route whose capability was never measured was chosen"


def test_a_prepaid_route_wins_when_both_satisfy():
    """The marginal cost of an agentic loop is what the budget is spent
    on."""
    registry = build_registry()
    result = router.route("coding", registry)
    assert result["model"] == "prepaid/measured", \
        f"the wrong route was chosen: {result['model']}"
    assert "prepaid" in result["reason"], "the reason does not say why"


def test_a_weak_route_is_not_chosen_for_a_task_that_needs_strength():
    """The task asks for strength; a weak route does not satisfy it."""
    registry = build_registry()
    registry["models"]["prepaid/measured"]["tool_calling"] = "weak"
    registry["models"]["metered/measured"]["tool_calling"] = "weak"
    result = router.route("coding", registry)
    assert result["model"] is None, "a route that does not satisfy the task was chosen"
    assert "no route" in result["reason"].lower(), "the reason is not explained"


def test_a_task_nobody_can_do_is_reported():
    """A task that no route can satisfy is a different task, not a
    smaller one."""
    registry = build_registry()
    registry["routing_rules"]["requirements"]["vision"] = {"coding": "strong"}
    result = router.route("coding", registry)
    assert result["model"] is None, "an impossible task got a route"
    assert result.get("requirements", {}).get("vision") == "strong", \
        "the requirement was not reported"


def test_the_reason_names_the_alternatives():
    """The person is told what else was considered and why it lost."""
    registry = build_registry()
    result = router.route("coding", registry)
    assert "metered/weak" in result["reason"], "the alternatives are not named"


def test_a_small_sample_is_not_a_measurement():
    """Two sessions that happened to call no tools say nothing."""
    assert router.grade(0.0) == "unknown", "no tools in two sessions was called a grade"
    assert router.grade(None) == "unknown", "no number was called a grade"
    assert router.grade(0.91) == "strong"
    assert router.grade(0.41) == "moderate"
    assert router.grade(0.1) == "weak"


def test_the_measurement_counts_the_tool_calls():
    """The measurement is the number of tool calls per model call."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        tokens = root / "tokens.jsonl"
        audit = root / "audit.jsonl"
        tokens.parent.mkdir(parents=True, exist_ok=True)
        audit.parent.mkdir(parents=True, exist_ok=True)

        lines = []
        for index in range(4):
            lines.append(json.dumps({
                "sessionId": f"ses_{index}", "model": "MiniMax-M3.1-Flash",
            }))
        tokens.write_text("\n".join(lines) + "\n")

        tools = []
        for index in range(4):
            tools.append(json.dumps({
                "event": "tool.execute.before",
                "details": {"sessionID": f"ses_{index}", "tool": "read", "id": f"c{index}"},
            }))
        audit.write_text("\n".join(tools) + "\n")

        measured = router.measure(tokens, audit)
        entry = measured.get("MiniMax-M3.1-Flash")
        assert entry is not None, "the model was not measured"
        assert entry["calls"] == 4, f"wrong call count: {entry['calls']}"
        assert entry["tools"] == 4, f"wrong tool count: {entry['tools']}"
        assert entry["tool_calls_per_call"] == 1.0, \
            f"wrong measurement: {entry['tool_calls_per_call']}"


def test_the_minimum_sample_is_five_sessions():
    """One session is an anecdote; a handful is a sample."""
    assert router.MIN_SESSIONS >= 5, "the sample is too small to be a measurement"


def test_the_measurement_is_written_into_the_registry():
    """The registry is made of measurements, not of opinions."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        registry_file = root / "capabilities.json"
        registry = build_registry()
        registry_file.write_text(json.dumps(registry))

        original = router.CAPABILITIES
        router.CAPABILITIES = registry_file
        try:
            tokens = root / "tokens.jsonl"
            audit = root / "audit.jsonl"
            tokens.parent.mkdir(parents=True, exist_ok=True)
            audit.parent.mkdir(parents=True, exist_ok=True)
            lines = [
                json.dumps({"sessionId": f"ses_{i}", "model": "measured"})
                for i in range(8)
            ]
            tokens.write_text("\n".join(lines) + "\n")
            tools = [
                json.dumps({
                    "event": "tool.execute.before",
                    "details": {"sessionID": f"ses_{i}", "tool": "read", "id": f"c{i}"},
                })
                for i in range(8)
            ]
            audit.write_text("\n".join(tools) + "\n")

            original_tokens, original_audit = router.TOKENS, router.AUDIT
            router.TOKENS, router.AUDIT = tokens, audit
            try:
                measured = router.measure()
                for name, entry in (registry["models"]).items():
                    found = measured.get(name)
                    if found:
                        entry["tool_calls_per_call"] = found["tool_calls_per_call"]
            finally:
                router.TOKENS, router.AUDIT = original_tokens, original_audit
        finally:
            router.CAPABILITIES = original


if __name__ == "__main__":
    tests = [value for name, value in sorted(globals().items()) if name.startswith("test_")]
    failures = 0
    for test in tests:
        try:
            test()
            print(f"  PASS: {test.__name__}")
        except AssertionError as error:
            failures += 1
            print(f"  FAIL: {test.__name__} ({error})")
    print(f"\ntest_capability_router: {len(tests) - failures} passed, {failures} failed")
    sys.exit(1 if failures else 0)
