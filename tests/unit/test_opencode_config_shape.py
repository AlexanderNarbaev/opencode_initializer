#!/usr/bin/env python3
"""The configuration of the agent is built the way OpenCode 2.4 reads it.

Three things were wrong at once, and each of them made the protection
of the machine weaker than it looked:

* The list of the plugins was taken from the old configuration of the
  machine, so the registry of the project said nothing. The plugins of
  the first version of OpenCode stayed in the configuration, and nine of
  them do not load - each of them an error in the log of the agent.
* The policies of the plugins were written for that old list, so the
  denial that was meant to hold was written for names that are not
  there.
* The package of the control plane was written without its scope, and
  in the older form of the entry, which the second version does not
  read.
"""
import importlib.util
import json
import pathlib
import os
import re
import shutil
import sys
import tempfile

PROJECT_ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
SCRIPT_PATH = os.path.join(PROJECT_ROOT, "src", "lib", "18-opencode-json.sh")
TEMPLATE_PATH = os.path.join(PROJECT_ROOT, "src", "data", "opencode.global.template.json")
REGISTRY_PATH = os.path.join(PROJECT_ROOT, "src", "data", "plugins.json")

PASSED = 0
FAILED = 0


def passed(message):
    global PASSED
    PASSED += 1
    print(f"  PASS: {message}")


def failed(message):
    global FAILED
    FAILED += 1
    print(f"  FAIL: {message}")


def check(condition, message):
    if condition:
        passed(message)
    else:
        failed(message)


def read_json(path):
    with open(path) as handle:
        raw = handle.read()
    raw = re.sub(r"^\s*//.*$", "", raw, flags=re.M)
    raw = re.sub(r"/\*[\s\S]*?\*/", "", raw)
    raw = re.sub(r'"(\$comment)":\s*"[^"]*",?', "", raw)
    return json.loads(raw)


def python_blocks():
    """The Python of the generator, as a module that can be called."""
    with open(SCRIPT_PATH) as handle:
        source = handle.read()

    blocks = re.findall(r"<<'PYGEN'\n(.*?)\nPYGEN\n", source, re.S)
    if not blocks:
        blocks = re.findall(r"<<PYGEN\n(.*?)\nPYGEN\n", source, re.S)
    if not blocks:
        return None

    # The block is the whole generator, and it ends the process when it
    # is run. So the two functions that are checked are taken out of it
    # and run on their own.
    code = blocks[0]
    wanted = ("_plugin_policy_name", "_build_policies")
    namespace = {"__name__": "generator"}
    lines = code.split("\n")
    for name in wanted:
        start = None
        for index, line in enumerate(lines):
            if line.startswith(f"def {name}("):
                start = index
                break
        if start is None:
            return namespace
        # The function ends where the next line that is not part of it
        # begins: a line with no indentation, or a line of code at the
        # level of the function.
        end = len(lines)
        for index in range(start + 1, len(lines)):
            line = lines[index]
            if line and not line[0].isspace():
                end = index
                break
        exec(compile("\n".join(lines[start:end]), SCRIPT_PATH, "exec"), namespace)
    return namespace


def test_shadow_config_is_removed():
    """The configuration of OpenCode is read from opencode.jsonc first.

    A machine that has both has the first one read, and the second one
    is a file that nothing looks at: the configuration of the agent was
    written, and the agent read an empty one.
    """
    generator = pathlib.Path(PROJECT_ROOT) / "src" / "lib" / "18-opencode-json.sh"
    text = generator.read_text()

    if "opencode.jsonc" not in text:
        return failed("the generator knows about the shadow configuration")

    if "os.remove(_shadow_path)" not in text:
        return failed("the generator takes the shadow configuration away")

    if ".shadow.bak" not in text:
        return failed("the generator keeps a copy of the shadow configuration")

    return passed("the shadow configuration is taken away and kept")


def main():
    print("=== The configuration of the agent ===")

    generator = python_blocks()
    check(generator is not None, "the generator of the configuration is found")
    if generator is None:
        return

    # ── The list of the plugins is the list of the registry ────────────────
    registry = read_json(REGISTRY_PATH)
    items = registry.get("plugins", [])
    v2 = [i.get("name") for i in items if str(i.get("channel")) == "v2"]

    check(len(v2) > 0, "the registry names the plugins that load on this version")
    check(
        all(str(i.get("channel")) in ("v1", "v2", "unknown") for i in items),
        "every plugin of the registry has a channel",
    )

    # ── The configuration that is read is the one that is written ─────────
    test_shadow_config_is_removed()

    # ── The policies are built from the plugins and the MCP servers ────────
    build = generator.get("_build_policies")
    check(build is not None, "the builder of the policies is found")
    if build is None:
        return

    plugins = ["@tarquinen/opencode-dcp", "opencode-token-tracker"]
    mcps = {"context7": {"type": "local"}, "git": {"type": "local"}}
    policies = build({"deepseek": {}}, plugins, mcps)

    deny_plugin = [p for p in policies
                   if p.get("action") == "plugin.use" and p.get("effect") == "deny"]
    check(
        any(p.get("resource") == "*" for p in deny_plugin),
        "every plugin is denied by default",
    )

    allow_plugin = [p["resource"] for p in policies
                    if p.get("action") == "plugin.use" and p.get("effect") == "allow"]
    check("@tarquinen/opencode-dcp" in allow_plugin, "the scoped plugin is allowed by name")
    check("opencode-token-tracker" in allow_plugin, "the plain plugin is allowed by name")

    deny_mcp = [p for p in policies
                if p.get("action") == "mcp.use" and p.get("effect") == "deny"]
    check(any(p.get("resource") == "*" for p in deny_mcp), "every MCP server is denied by default")

    allow_mcp = [p["resource"] for p in policies
                 if p.get("action") == "mcp.use" and p.get("effect") == "allow"]
    check("context7" in allow_mcp, "the MCP server that is used is allowed by name")

    # The denial comes before the exceptions: the last matching statement
    # wins.
    plugin_deny_at = next(i for i, p in enumerate(policies)
                           if p.get("action") == "plugin.use" and p.get("effect") == "deny")
    plugin_allow_at = next(i for i, p in enumerate(policies)
                            if p.get("action") == "plugin.use" and p.get("effect") == "allow")
    check(plugin_deny_at < plugin_allow_at, "the denial comes before the exceptions")

    # ── The name of a plugin is read from every form of the entry ─────────
    name_of = generator.get("_plugin_policy_name")
    check(name_of is not None, "the reader of the name of a plugin is found")
    if name_of is not None:
        check(name_of("@tarquinen/opencode-dcp@3.2.0") == "@tarquinen/opencode-dcp",
              "the scope of a scoped plugin is kept")
        check(name_of("opencode-token-tracker@2.0.0") == "opencode-token-tracker",
              "the version of a plugin is dropped")
        check(name_of({"package": "@tarquinen/opencode-dcp"}) == "@tarquinen/opencode-dcp",
              "the name of a plugin that is written as an object is read")

    # ── The list of the plugins is not kept from the old configuration ────
    with open(SCRIPT_PATH) as handle:
        source = handle.read()
    kept = re.search(r'for _k in \(([^)]*)\)', source)
    check(kept is not None, "the keys of the old configuration are found")
    if kept is not None:
        check('"plugin"' not in kept.group(1),
              "the list of the plugins is not kept from the old configuration")

    # ── The plugins of the template are the ones of the registry ──────────
    template = read_json(TEMPLATE_PATH)
    template_plugins = template.get("plugin", [])
    names = set()
    for entry in template_plugins:
        # A plugin is either the name of the package, or the name of the
        # package and the options of the plugin: the name is the first
        # part of the list.
        text = entry[0] if isinstance(entry, list) else str(entry)
        text = str(text)
        if text.startswith("@"):
            # A scoped name: "@scope/name@version". The version is
            # behind the last "@", the scope is a part of the name.
            names.add(text.rsplit("@", 1)[0] if text.count("@") > 1 else text)
        else:
            names.add(text.split("@", 1)[0])
    check(names.issubset(set(v2)),
          "every plugin of the template is one that loads on this version")

    print(f"\ntest_opencode_config_shape: {PASSED} passed, {FAILED} failed")
    return FAILED


if __name__ == "__main__":
    sys.exit(1 if main() else 0)
