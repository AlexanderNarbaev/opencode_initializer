#!/usr/bin/env python3
"""scripts/version-tool.py — the version of the project, in one place.

The version of the project lives in many files: the file that names it,
the file of the package, the module of the core, the headings of the
documentation, the file of the citation.

The list of the places used to live twice — once in the check that says
that the places agree, and once in the script that raises the version —
and the two lists drifted apart. The script that raises the version
changed two places out of thirteen, and the check that says that the
places agree knew about ten. So a release left the project in a state
that its own gate refused.

The list is now one file: src/data/version-sources.json. Both the check
and the writer read it, so neither of them can forget a place.

Subcommands:
    check     every place carries the version of the package — exit 1 on drift
    write     write the version in every place
    show      the version of the package
    places    the list of the places, one per line
"""

import json
import os
import re
import sys

PROJECT_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REGISTRY = os.path.join(PROJECT_ROOT, "src", "data", "version-sources.json")

VERSION_RE = r"[0-9]+\.[0-9]+\.[0-9]+"


def load_registry():
    with open(REGISTRY, "r", encoding="utf-8") as handle:
        return json.load(handle)


def read_version(path, pattern):
    """The version that a file carries, or None."""
    full = os.path.join(PROJECT_ROOT, path)
    if not os.path.isfile(full):
        return None
    try:
        with open(full, "r", encoding="utf-8") as handle:
            text = handle.read()
    except OSError:
        return None
    match = re.search(pattern, text, re.M)
    if not match:
        return None
    return match.group(1)


def write_version(path, pattern, version, whole_file=False, keep_prefix=False):
    """Write the version in a file. True when the file was written."""
    full = os.path.join(PROJECT_ROOT, path)
    if not os.path.isfile(full):
        return False
    try:
        with open(full, "r", encoding="utf-8") as handle:
            text = handle.read()
    except OSError:
        return False

    match = re.search(pattern, text, re.M)
    if not match:
        return False

    if whole_file:
        text = "v" + version + "\n"
    else:
        # The group holds the digits of the version, and the prefix
        # that the file writes around them is the prefix of the file.
        # The group of a file that writes "v16.1.0" is "16.1.0" - the
        # "v" is outside the group - so the version is written without
        # a prefix, and the file keeps the one it has.
        start, end = match.span(1)
        text = text[:start] + version + text[end:]

    try:
        with open(full, "w", encoding="utf-8") as handle:
            handle.write(text)
    except OSError:
        return False
    return True


def canonical_version(registry):
    spec = registry.get("canonical") or {}
    return read_version(spec.get("file", "package.json"),
                        spec.get("pattern", VERSION_RE))


def check_opencode_version():
    """The version of OpenCode in the runbook is the version of the registry.

    The runbook says which version of OpenCode the machine runs, and the
    registry of the tools says which version is installed. The two used
    to be written in different places, and the machine ran a version that
    the documentation did not name.
    """
    registry_path = os.path.join(PROJECT_ROOT, "src", "data", "tool-versions.json")
    if not os.path.isfile(registry_path):
        return 0
    try:
        with open(registry_path, "r", encoding="utf-8") as handle:
            data = json.load(handle)
    except (OSError, ValueError):
        return 0
    expected = ((data.get("tools") or {}).get("opencode") or {}).get("version", "")
    if not expected:
        return 0

    drift = 0
    runbook = "docs/runbook/operations-runbook.md"
    claimed = read_version(runbook, r"OpenCode \(v([0-9]+\.[0-9]+\.[0-9]+)\)")
    if claimed and claimed != expected:
        print("  DRIFT %-30s OpenCode %s (expected %s)"
              % (runbook, claimed, expected), file=sys.stderr)
        drift += 1
    return drift


def cmd_show(registry):
    version = canonical_version(registry)
    if not version:
        print("version: the package does not name a version", file=sys.stderr)
        return 1
    print(version)
    return 0


def cmd_places(registry):
    for entry in registry.get("sources", []):
        print(entry.get("file", "?"))
    for entry in registry.get("extra_sources", []):
        print(entry.get("file", "?"))
    return 0


def cmd_check(registry):
    version = canonical_version(registry)
    if not version:
        print("version-consistency: FAIL (the package does not name a version)",
              file=sys.stderr)
        return 1

    drift = 0
    missing = 0
    for entry in registry.get("sources", []):
        path = entry.get("file", "?")
        pattern = entry.get("pattern", VERSION_RE)
        actual = read_version(path, pattern)
        if actual is None:
            # A machine that has not the file has not the claim. The
            # files of the package are always there.
            if path in ("package.json", ".version"):
                print("  DRIFT %-30s <missing> (expected %s)" % (path, version),
                      file=sys.stderr)
                drift += 1
            else:
                missing += 1
            continue
        if actual != version:
            print("  DRIFT %-30s %s (expected %s)" % (path, actual, version),
                  file=sys.stderr)
            drift += 1
        else:
            print("  ok    %-30s %s" % (path, actual))

    for entry in registry.get("extra_sources", []):
        path = entry.get("file", "?")
        pattern = entry.get("pattern", VERSION_RE)
        actual = read_version(path, pattern)
        if actual is None:
            continue
        if actual != version:
            print("  DRIFT %-30s %s (expected %s)" % (path, actual, version),
                  file=sys.stderr)
            drift += 1

    # The documents that name the version of the project in their prose.
    # The claim of the reader is checked, and the writer of the version
    # rewrites it: a document that says "Canonical version: v15.0.0"
    # while the project is on v16.1.0 sends the reader looking for a
    # release that is not the current one.
    for entry in registry.get("prose_sources", []):
        path = entry.get("file", "?")
        pattern = entry.get("pattern", VERSION_RE)
        actual = read_version(path, pattern)
        if actual is None:
            continue
        if actual != version:
            print("  DRIFT %-30s %s (expected %s)" % (path, actual, version),
                  file=sys.stderr)
            drift += 1

    drift += check_opencode_version()

    if drift:
        print("version-consistency: FAIL (%d drift(s), canonical %s)"
              % (drift, version), file=sys.stderr)
        return 1
    print("version-consistency: OK (%s)" % version)
    return 0


def cmd_write(registry, argv):
    if not argv:
        print("write: the version is missing", file=sys.stderr)
        return 2
    version = argv[0].lstrip("v")
    if not re.fullmatch(VERSION_RE, version):
        print("write: %r is not a version" % argv[0], file=sys.stderr)
        return 2

    written = []
    skipped = []
    for entry in registry.get("sources", []):
        path = entry.get("file", "?")
        ok = write_version(
            path,
            entry.get("pattern", VERSION_RE),
            version,
            whole_file=bool(entry.get("whole_file")),
            keep_prefix=bool(entry.get("keep_prefix")),
        )
        (written if ok else skipped).append(path)

    # The places that carry the version in a way that the writer of the
    # machine-readable files does not touch are written too, or the gate
    # that says that the places agree refuses the version that the
    # writer just wrote.
    for entry in registry.get("extra_sources", []):
        path = entry.get("file", "?")
        ok = write_version(path, entry.get("pattern", VERSION_RE), version)
        (written if ok else skipped).append(path)

    # The claims of the prose are rewritten as well.
    for entry in registry.get("prose_sources", []):
        path = entry.get("file", "?")
        ok = write_version(path, entry.get("pattern", VERSION_RE), version)
        (written if ok else skipped).append(path)

    print("version: %d place(s) written: %s" % (len(written), ", ".join(written)))
    if skipped:
        print("version: not written: %s" % ", ".join(skipped))
    return 0


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    if not argv:
        argv = ["check"]
    command = argv[0]
    try:
        registry = load_registry()
    except (OSError, ValueError) as error:
        print("version-tool: the registry of the places is not readable: %s"
              % error, file=sys.stderr)
        return 1

    if command == "check":
        return cmd_check(registry)
    if command == "write":
        return cmd_write(registry, argv[1:])
    if command == "show":
        return cmd_show(registry)
    if command == "places":
        return cmd_places(registry)

    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main())
