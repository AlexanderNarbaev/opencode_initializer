#!/usr/bin/env python3
"""The agent-file sync is tested on the code it ships, not on a copy of it.

The test used to copy the pattern of the script into itself and check
the copy. A copy can be right while the script is wrong - and the copy
was right, because it was written from the same assumption as the test.
So the test passed while the script did the wrong thing.

The script is imported here, and the function that is checked is the one
that runs.
"""
import importlib.util
import os
import shutil
import tempfile

SCRIPT_PATH = os.path.join(
    os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))),
    "scripts", "sync-agents.py",
)


def load_script():
    """Import the script that ships, so that the test checks it."""
    spec = importlib.util.spec_from_file_location("sync_agents", SCRIPT_PATH)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_removes_kimi_section():
    """The Kimi section is removed from the agent file."""
    sync = load_script()
    tmp = tempfile.mkdtemp()
    try:
        agents_file = os.path.join(tmp, "AGENTS.md")
        with open(agents_file, "w") as handle:
            handle.write("""# Project AGENTS.md

## Kimi/Moonshot Proxy
Use Moonshot for fallback: `opencode-go/kimi-k3`
Proxy port: 11435

## Other Section
Nothing to remove here.
""")

        changed = sync.clean_agents_file(agents_file)
        assert changed is True, "the file has to be reported as changed"

        with open(agents_file) as handle:
            content = handle.read()

        assert "Kimi/Moonshot Proxy" not in content, "the Kimi section stayed"
        assert "Other Section" in content, "the other section was taken too"
        print("  PASS: test_removes_kimi_section")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def test_keeps_a_file_without_the_section():
    """A file that has no such section is left alone."""
    sync = load_script()
    tmp = tempfile.mkdtemp()
    try:
        agents_file = os.path.join(tmp, "AGENTS.md")
        with open(agents_file, "w") as handle:
            handle.write("# Project AGENTS.md\n\n## Other Section\nNothing to remove here.\n")

        changed = sync.clean_agents_file(agents_file)
        assert changed is False, "a file without the section is not a change"
        print("  PASS: test_keeps_a_file_without_the_section")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def test_the_section_ends_at_the_next_heading():
    """Only the Kimi section is taken; what follows it stays."""
    sync = load_script()
    tmp = tempfile.mkdtemp()
    try:
        agents_file = os.path.join(tmp, "AGENTS.md")
        with open(agents_file, "w") as handle:
            handle.write("""# Project AGENTS.md

## Kimi/Moonshot Proxy
Proxy port: 11435

## Other Section
This one stays.
""")

        sync.clean_agents_file(agents_file)
        with open(agents_file) as handle:
            content = handle.read()

        assert "This one stays." in content, "the text after the section was taken"
        print("  PASS: test_the_section_ends_at_the_next_heading")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def test_paths_are_not_written_down():
    """The script finds its paths; it does not name one machine."""
    with open(SCRIPT_PATH) as handle:
        source = handle.read()

    assert "/home/" not in source, "the script names an absolute path of a machine"
    assert "PROJECTS_DIR" in source, "the directory of the projects is not named"
    print("  PASS: test_paths_are_not_written_down")


if __name__ == "__main__":
    test_removes_kimi_section()
    test_keeps_a_file_without_the_section()
    test_the_section_ends_at_the_next_heading()
    test_paths_are_not_written_down()
    print("\ntest_sync_agents: ALL TESTS PASSED")
