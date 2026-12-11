#!/usr/bin/env python3
"""The provider sync is tested on the code it ships, not on a copy of it.

The test used to copy the functions of the script into itself and check
the copy. A copy can be right while the script is wrong - and the copy
was right, because it was written from the same assumption as the
test. So the test passed while the script did the wrong thing.

The script is imported here, and the functions that are checked are the
ones that run.
"""
import importlib.util
import json
import os
import shutil
import sys
import tempfile

SCRIPT_PATH = os.path.join(
    os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))),
    "scripts", "sync-providers.py",
)


def load_script():
    """Import the script that ships, so that the test checks it."""
    spec = importlib.util.spec_from_file_location("sync_providers", SCRIPT_PATH)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_inserts_missing_providers():
    """A provider that is not there yet is added."""
    sync = load_script()
    tmp = tempfile.mkdtemp()
    try:
        config_path = os.path.join(tmp, "opencode.json")
        with open(config_path, "w") as handle:
            json.dump({"provider": {"deepseek": {}}}, handle)

        result = sync.update_project_config(config_path)
        assert result is True, "the file has to be reported as changed"

        with open(config_path) as handle:
            data = json.load(handle)

        assert "minimax" in data["provider"], "minimax was not added"
        assert "mimo" in data["provider"], "mimo was not added"
        print("  PASS: test_inserts_missing_providers")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def test_noop_when_providers_exist():
    """A file that is already right is left alone."""
    sync = load_script()
    tmp = tempfile.mkdtemp()
    try:
        config_path = os.path.join(tmp, "opencode.json")
        with open(config_path, "w") as handle:
            json.dump({
                "provider": {
                    "deepseek": {},
                    "mimo": {"options": {}},
                    "minimax": {"options": {}},
                }
            }, handle)

        result = sync.update_project_config(config_path)
        assert result is False, "a file that is already right is not a change"
        assert not os.path.exists(config_path + ".bak"), "no backup is made for nothing"
        print("  PASS: test_noop_when_providers_exist")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def test_cleans_stale_keys_on_insert():
    """The old spelling of the keys is gone when the file is written."""
    sync = load_script()
    tmp = tempfile.mkdtemp()
    try:
        config_path = os.path.join(tmp, "opencode.json")
        with open(config_path, "w") as handle:
            json.dump({
                "provider": {
                    "deepseek": {},
                    "mimo": {"base_url": "old", "api_key": "old", "options": {}},
                }
            }, handle)

        result = sync.update_project_config(config_path)
        assert result is True, "the file has to be reported as changed"

        with open(config_path) as handle:
            data = json.load(handle)

        assert "base_url" not in data["provider"]["mimo"], "the stale base_url stayed"
        assert "api_key" not in data["provider"]["mimo"], "the stale api_key stayed"
        assert "minimax" in data["provider"], "minimax was not added"
        print("  PASS: test_cleans_stale_keys_on_insert")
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
    test_inserts_missing_providers()
    test_noop_when_providers_exist()
    test_cleans_stale_keys_on_insert()
    test_paths_are_not_written_down()
    print("\ntest_sync_providers: ALL TESTS PASSED")
