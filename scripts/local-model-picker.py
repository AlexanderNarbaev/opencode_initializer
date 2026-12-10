#!/usr/bin/env python3
"""local-model-picker.py — which local model this machine can actually run.

The complaint this answers: "the local model is unreliable at tool
calling, and the model I was told to use does not fit in the card."

Both halves of that are decisions made without looking at the machine.
The documentation lists sizes; the machine has a card; nobody compared
them. And a model that is loaded by being swapped to disk does not
produce tool calls anybody wants - it produces slow, wrong tool calls.

So this tool looks at the machine:

  - how much memory the accelerator has, and how much is free right now;
  - how much memory a candidate model would need, at the quantisation it
    is actually stored in;
  - which of the installed models fit, with room to spare.

The recommendation is the largest model that fits with headroom, because
a model that exactly fills the card is a model that will start swapping
to disk under load - which is the situation where it stops being able to
call a tool at all.

Usage:
  python3 scripts/local-model-picker.py            # what is installed, and what fits
  python3 scripts/local-model-picker.py --json
  python3 scripts/local-model-picker.py --recommend coding
  python3 scripts/local-model-picker.py --pull      # pull the recommendation

Exit codes: 0 a model was found, 1 nothing fits, 2 the machine could not
be inspected.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

ROUTING = Path(__file__).resolve().parents[1] / "src" / "data" / "routing.json"

# The memory a model needs, in gigabytes, at the quantisation it is
# normally stored in.
#
# The rule of thumb for a dense model is one byte per parameter at full
# precision and a fraction of that at a quantisation: four bits is about
# half a byte per parameter, and the overhead of the runtime and of the
# context cache sits on top.
def bytes_per_parameter(quantisation: str) -> float:
    quant = (quantisation or "").lower()
    if quant in ("q4_k_m", "q4_0", "q4", "4bit", "4-bit", "int4"):
        return 0.5
    if quant in ("q5_k_m", "q5", "5bit"):
        return 0.65
    if quant in ("q6_k", "q6", "6bit"):
        return 0.8
    if quant in ("q8_0", "q8", "8bit", "int8"):
        return 1.0
    if quant in ("fp16", "f16", "16bit", "bf16"):
        return 2.0
    if quant in ("fp32", "f32", "32bit"):
        return 4.0
    return 1.0  # an unknown quantisation is assumed to be the worst case


def parameter_count_gb(name: str) -> float | None:
    """The parameters of a model, in billions, from its name."""
    match = re.search(r"(\d+(?:\.\d+)?)\s*b(?:\b|instruct|it|chat|base)?", name.lower())
    if not match:
        return None
    return float(match.group(1))


def quantisation_of(name: str) -> str:
    """The quantisation a model is stored in, from its name."""
    lowered = name.lower()
    for quant in ("q4_k_m", "q4_0", "q5_k_m", "q6_k", "q8_0", "fp16", "bf16"):
        if quant in lowered:
            return quant
    if "-q4" in lowered or ":q4" in lowered:
        return "q4_k_m"
    if "-q8" in lowered or ":q8" in lowered:
        return "q8_0"
    return ""


def nvidia_memory() -> dict | None:
    """The memory of the NVIDIA card, and how much of it is free."""
    if not shutil.which("nvidia-smi"):
        return None
    try:
        result = subprocess.run(
            [
                "nvidia-smi",
                "--query-gpu=name,memory.total,memory.used,memory.free",
                "--format=csv,noheader,nounits",
            ],
            capture_output=True,
            text=True,
            timeout=20,
        )
    except (OSError, subprocess.SubprocessError):
        return None
    if result.returncode != 0:
        return None
    lines = [line.strip() for line in result.stdout.splitlines() if line.strip()]
    if not lines:
        return None
    gpus = []
    for line in lines:
        parts = [part.strip() for part in line.split(",")]
        if len(parts) < 4:
            continue
        try:
            # The values are in mebibytes: "nounits" removes the suffix,
            # not the unit. A card of sixteen gigabytes reports 16384.
            total = float(parts[1]) / 1024
            used = float(parts[2]) / 1024
            free = float(parts[3]) / 1024
        except ValueError:
            continue
        gpus.append({"name": parts[0], "total": total, "used": used, "free": free})
    if not gpus:
        return None
    return {"backend": "nvidia", "gpus": gpus}


def rocm_memory() -> dict | None:
    """The memory of the AMD card, and how much of it is free."""
    if not shutil.which("rocm-smi"):
        return None
    try:
        result = subprocess.run(
            ["rocm-smi", "--showmeminfo", "vram", "--csv"],
            capture_output=True,
            text=True,
            timeout=20,
        )
    except (OSError, subprocess.SubprocessError):
        return None
    if result.returncode != 0:
        return None
    gpus = []
    for line in result.stdout.splitlines()[1:]:
        parts = [part.strip() for part in line.split(",")]
        if len(parts) < 4:
            continue
        try:
            total = float(parts[1])
            used = float(parts[2])
        except ValueError:
            continue
        gpus.append(
            {"name": "AMD", "total": total, "used": used, "free": max(total - used, 0)}
        )
    if gpus:
        return {"backend": "rocm", "gpus": gpus}

    # The older shape of the output.
    try:
        result = subprocess.run(
            ["rocm-smi", "--showmeminfo", "vram"],
            capture_output=True,
            text=True,
            timeout=20,
        )
        total = float(re.search(r"Total.*?:\s*([0-9]+)", result.stdout, re.S).group(1)) / 1048576
        used = float(re.search(r"Used.*?:\s*([0-9]+)", result.stdout, re.S).group(1)) / 1048576
    except (OSError, subprocess.SubprocessError, AttributeError, ValueError):
        return None
    return {
        "backend": "rocm",
        "gpus": [{"name": "AMD", "total": total, "used": used, "free": max(total - used, 0)}],
    }


def apple_memory() -> dict | None:
    """The unified memory of an Apple machine."""
    if sys.platform != "darwin":
        return None
    try:
        result = subprocess.run(
            ["sysctl", "-n", "hw.memsize"], capture_output=True, text=True, timeout=10
        )
        total = int(result.stdout.strip()) / 1073741824
    except (OSError, subprocess.SubprocessError, ValueError):
        return None
    return {
        "backend": "apple",
        "gpus": [{"name": "Apple unified", "total": total, "used": 0, "free": total}],
    }


def system_memory() -> dict | None:
    """The memory of the machine, when there is no accelerator."""
    try:
        with open("/proc/meminfo") as handle:
            for line in handle:
                if line.startswith("MemTotal:"):
                    total = float(line.split()[1]) / 1048576
                    return {
                        "backend": "system",
                        "gpus": [{"name": "System", "total": total, "used": 0, "free": total}],
                    }
    except OSError:
        return None
    return None


def detect_memory() -> dict | None:
    """The memory the models have to fit into."""
    for detector in (nvidia_memory, rocm_memory, apple_memory, system_memory):
        found = detector()
        if found:
            return found
    return None


def ollama_models() -> list[dict]:
    """The models that are installed locally."""
    if not shutil.which("ollama"):
        return []
    try:
        result = subprocess.run(
            ["ollama", "list"], capture_output=True, text=True, timeout=30
        )
    except (OSError, subprocess.SubprocessError):
        return []
    if result.returncode != 0:
        return []

    models = []
    for line in result.stdout.splitlines()[1:]:
        parts = [part.strip() for part in line.split()]
        if len(parts) < 3:
            continue
        name = parts[0]
        size_text = parts[2]
        try:
            size = float(size_text.replace("GB", "").replace("MB", "").strip())
            if "MB" in size_text.upper():
                size = size / 1024
        except ValueError:
            size = 0.0
        models.append({"name": name, "size": size, "params": parameter_count_gb(name)})
    return models


def catalog_models() -> list[dict]:
    """The models this project knows about, with the sizes it expects."""
    if not ROUTING.is_file():
        return []
    try:
        routing = json.loads(ROUTING.read_text())
    except (OSError, json.JSONDecodeError):
        return []

    models = []
    for name, entry in (routing.get("local_models") or {}).items():
        if isinstance(entry, dict):
            params = entry.get("params_b") or parameter_count_gb(name)
            quant = entry.get("quantisation") or quantisation_of(name)
        else:
            params = parameter_count_gb(name)
            quant = quantisation_of(name)
        models.append({"name": name, "params": params, "quantisation": quant})
    return models


def memory_needed(model: dict) -> float | None:
    """The memory a model needs, in gigabytes."""
    params = model.get("params")
    if not params:
        return None
    quant = model.get("quantisation") or quantisation_of(model.get("name", ""))
    # The weights, plus the runtime, plus a context cache.
    weights = params * bytes_per_parameter(quant)
    overhead = 1.5 + min(params * 0.1, 2.0)
    return round(weights + overhead, 1)


def assess(models: list[dict], memory: dict) -> list[dict]:
    """For each model: does it fit, and with how much room."""
    capacity = max((gpu["total"] for gpu in memory["gpus"]), default=0)
    free = max((gpu["free"] for gpu in memory["gpus"]), default=0)
    results = []
    for model in models:
        needed = memory_needed(model)
        entry = dict(model)
        entry["needed"] = needed
        if needed is None:
            entry["fits"] = None
            entry["reason"] = "the size is unknown"
        else:
            # Headroom: a model that exactly fills the card starts
            # swapping to disk under load, and a model that is swapping to
            # disk stops being able to call a tool.
            fits_capacity = needed <= capacity * 0.9
            fits_free = needed <= free * 0.95
            entry["fits"] = bool(fits_capacity and fits_free)
            if fits_capacity and fits_free:
                entry["reason"] = f"fits in {capacity:.0f}G with room to spare"
            elif fits_capacity:
                entry["reason"] = f"fits in {capacity:.0f}G, but only {free:.0f}G is free now"
            else:
                entry["reason"] = f"needs {needed:.0f}G, the card has {capacity:.0f}G"
        results.append(entry)
    results.sort(key=lambda e: (e.get("needed") or 0), reverse=True)
    return results


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Which local model this machine can actually run."
    )
    parser.add_argument("--json", action="store_true", help="print JSON")
    parser.add_argument("--recommend", help="the task to recommend a model for")
    parser.add_argument("--pull", action="store_true", help="pull the recommendation")
    args = parser.parse_args()

    memory = detect_memory()
    if not memory:
        sys.stderr.write(
            "local-model-picker: cannot read the memory of this machine.\n"
            "  NVIDIA: nvidia-smi   AMD: rocm-smi   Apple: hw.memsize\n"
        )
        return 2

    installed = ollama_models()
    catalog = catalog_models()
    # The installed models are the ones that matter; the catalog is what
    # can be pulled when nothing fits.
    pool = installed if installed else catalog
    assessed = assess(pool, memory)

    capacity = max((gpu["total"] for gpu in memory["gpus"]), default=0)
    free = max((gpu["free"] for gpu in memory["gpus"]), default=0)
    fitting = [entry for entry in assessed if entry.get("fits")]

    if args.json:
        print(
            json.dumps(
                {
                    "memory": memory,
                    "installed": installed,
                    "models": assessed,
                    "recommendation": fitting[0] if fitting else None,
                },
                indent=2,
            )
        )
        return 0 if fitting else 1

    print()
    print("This machine")
    for gpu in memory["gpus"]:
        print(f"  {gpu['name']}: {gpu['total']:.0f}G total, {gpu['free']:.0f}G free")
    print()

    if not installed:
        print("No local models are installed.")
        if catalog:
            print("The project knows about these:")
            for entry in assessed:
                mark = "fits" if entry.get("fits") else "no"
                print(
                    f"  {entry['name']:<40} {entry.get('needed') or '?':>5}G  {mark:<5} {entry['reason']}"
                )
            print()
            if fitting:
                best = fitting[0]
                print(f"Recommendation: {best['name']}")
                print(f"  {best['reason']}")
                print(f"  It needs about {best.get('needed')}G and the card has {capacity:.0f}G.")
                print()
                print("  Pull one: python3 scripts/local-model-picker.py --pull")
                if args.pull:
                    if not shutil.which("ollama"):
                        sys.stderr.write("local-model-picker: Ollama is not installed.\n")
                        return 2
                    tag = best.get("ollama_tag") or best["name"]
                    return subprocess.run(["ollama", "pull", tag]).returncode
                return 0
        print("  Nothing in the catalogue fits this machine.")
        print("  A model that exactly fills the card swaps to disk under load,")
        print("  and a model that is swapping to disk cannot call a tool.")
        return 1

    print("Installed models")
    for entry in assessed:
        mark = "fits" if entry.get("fits") else "no"
        needed = f"{entry.get('needed')}G" if entry.get("needed") else "?"
        print(f"  {entry['name']:<40} {needed:>6}  {mark:<5} {entry['reason']}")
    print()

    if not fitting:
        print("Nothing that is installed fits right now.")
        print("  A model that exactly fills the card swaps to disk under load,")
        print("  and a model that is swapping to disk cannot call a tool.")
        return 1

    best = fitting[0]
    print(f"Recommendation: {best['name']}")
    print(f"  {best['reason']}")
    print(f"  It needs about {best.get('needed')}G and the card has {capacity:.0f}G.")

    if args.pull:
        if not shutil.which("ollama"):
            sys.stderr.write("local-model-picker: Ollama is not installed.\n")
            return 2
        result = subprocess.run(["ollama", "pull", best["name"]])
        return result.returncode

    return 0


if __name__ == "__main__":
    sys.exit(main())
