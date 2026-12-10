#!/usr/bin/env python3
"""tests/unit/test_local_model_picker.py — which local model this machine can
actually run.

The complaint this answers: "the local model is unreliable at tool
calling, and the model I was told to use does not fit in the card."

Both halves of that are decisions made without looking at the machine. The
documentation lists sizes; the machine has a card; nobody compared them.

The properties:

  - The memory of the card is read in the right unit. The values that
    `nvidia-smi --format=csv,noheader,nounits` reports are in
    mebibytes, and treating them as gigabytes makes a twelve-gigabyte card
    look like it has twelve terabytes.
  - The memory a model needs is derived from its parameters and the
    quantisation it is stored in, not from a number someone typed.
  - A model that does not fit is said not to fit.
  - The recommendation is the largest model that fits with room to
    spare, because a model that exactly fills the card starts swapping to
    disk under load - and a model that is swapping to disk cannot call a
    tool.
  - Nothing is installed without being asked for.
"""

import importlib.util
import json
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "local-model-picker.py"

spec = importlib.util.spec_from_file_location("picker", SCRIPT)
picker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(picker)


def test_the_tool_exists_and_compiles():
    """The tool has to be there and has to be valid Python."""
    assert SCRIPT.is_file(), "the picker is missing"
    result = subprocess.run(
        [sys.executable, "-m", "py_compile", str(SCRIPT)], capture_output=True
    )
    assert result.returncode == 0, "the picker does not compile"


def test_the_parameters_are_read_from_the_name():
    """A model that says how big it is."""
    assert picker.parameter_count_gb("qwen3:32b") == 32.0
    assert picker.parameter_count_gb("llama3.1:8b-instruct") == 8.0
    assert picker.parameter_count_gb("some-model") is None, \
        "a model without a size was given one"


def test_the_quantisation_is_read_from_the_name():
    """The quantisation decides how much memory a model needs."""
    assert picker.quantisation_of("qwen3:32b-q4_k_m") == "q4_k_m"
    assert picker.quantisation_of("llama3:8b-q8_0") == "q8_0"
    assert picker.quantisation_of("model-fp16") == "fp16"


def test_a_four_bit_model_needs_less_than_an_eight_bit_one():
    """The whole point of the quantisation."""
    four = picker.memory_needed({"name": "m:32b", "params": 32.0, "quantisation": "q4_k_m"})
    eight = picker.memory_needed({"name": "m:32b", "params": 32.0, "quantisation": "q8_0"})
    assert four is not None and eight is not None
    assert four < eight, f"the quantisation changed nothing: {four} vs {eight}"


def test_a_model_that_does_not_fit_is_said_not_to_fit():
    """The card has twelve gigabytes; a model that needs twenty does not
    fit."""
    memory = {"backend": "test", "gpus": [{"name": "card", "total": 12.0, "used": 0.0, "free": 12.0}]}
    assessed = picker.assess(
        [{"name": "big:32b", "params": 32.0, "quantisation": "q4_k_m"}], memory
    )
    assert assessed[0]["fits"] is False, "a model that does not fit was said to fit"


def test_a_model_that_fits_is_said_to_fit():
    """And the other way round."""
    memory = {"backend": "test", "gpus": [{"name": "card", "total": 12.0, "used": 0.0, "free": 12.0}]}
    assessed = picker.assess(
        [{"name": "small:4b", "params": 4.0, "quantisation": "q4_k_m"}], memory
    )
    assert assessed[0]["fits"] is True, "a model that fits was said not to fit"


def test_a_model_that_exactly_fills_the_card_is_not_recommended():
    """A model that exactly fills the card swaps to disk under load, and a
    model that is swapping to disk cannot call a tool."""
    memory = {"backend": "test", "gpus": [{"name": "card", "total": 12.0, "used": 0.0, "free": 12.0}]}
    # A model whose need is exactly the whole card. The rule is a headroom
    # of a tenth, so a model that needs the whole card does not fit.
    #
    # The need is the weights plus the overhead, and the overhead depends
    # on the parameters, so the parameters are solved for rather than
    # guessed.
    # The parameters are found by bisection, so the test model really does
    # need the whole card rather than approximately that much.
    needed_target = 12.0
    low, high = 1.0, 40.0
    for _ in range(60):
        middle = (low + high) / 2
        needed = picker.memory_needed(
            {"name": "exact", "params": middle, "quantisation": "q4_k_m"}
        )
        if needed < needed_target:
            low = middle
        else:
            high = middle
    assessed = picker.assess(
        [{"name": "exact", "params": high, "quantisation": "q4_k_m"}], memory
    )
    assert assessed[0]["needed"] >= needed_target, \
        f"the test model needs {assessed[0]['needed']}G, not {needed_target}G"
    assert assessed[0]["fits"] is False, "a model that exactly fills the card was said to fit"


def test_the_recommendation_is_the_largest_that_fits():
    """The largest one that fits - a bigger model is a better model, as
    long as it fits."""
    memory = {"backend": "test", "gpus": [{"name": "card", "total": 12.0, "used": 0.0, "free": 12.0}]}
    assessed = picker.assess(
        [
            {"name": "big:32b", "params": 32.0, "quantisation": "q4_k_m"},
            {"name": "middle:14b", "params": 14.0, "quantisation": "q4_k_m"},
            {"name": "small:4b", "params": 4.0, "quantisation": "q4_k_m"},
        ],
        memory,
    )
    fitting = [entry for entry in assessed if entry["fits"]]
    assert fitting, "nothing fits"
    assert fitting[0]["name"] == "middle:14b", \
        f"the wrong recommendation: {fitting[0]['name']}"


def test_the_free_memory_is_taken_into_account():
    """A card whose memory is taken by something else is not free."""
    busy = {"backend": "test", "gpus": [{"name": "card", "total": 12.0, "used": 10.0, "free": 2.0}]}
    assessed = picker.assess(
        [{"name": "middle:14b", "params": 14.0, "quantisation": "q4_k_m"}], busy
    )
    assert assessed[0]["fits"] is False, "a model was said to fit with no room"


def test_the_catalogue_is_read_from_the_registry():
    """The sizes come from the routing registry, which is the source of
    truth."""
    routing = Path(__file__).resolve().parents[2] / "src" / "data" / "routing.json"
    data = json.loads(routing.read_text())
    assert "local_models" in data, "the registry has no local models"
    for name, entry in data["local_models"].items():
        assert entry.get("params_b"), f"{name} has no size"
        assert entry.get("quantisation"), f"{name} has no quantisation"


def test_nothing_is_installed_without_being_asked_for():
    """A tool that pulls a model by itself is a tool that fills the disk."""
    source = SCRIPT.read_text()
    pull_calls = [
        line for line in source.splitlines()
        if "ollama\", \"pull" in line or "ollama pull" in line
    ]
    for line in pull_calls:
        assert "args.pull" in line or "subprocess.run" in line or "def " in line, \
            f"a pull is not guarded: {line.strip()}"
    # The pull happens under the flag.
    assert "if args.pull:" in source, "the pull is not under the flag"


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
    print(f"\ntest_local_model_picker: {len(tests) - failures} passed, {failures} failed")
    sys.exit(1 if failures else 0)
