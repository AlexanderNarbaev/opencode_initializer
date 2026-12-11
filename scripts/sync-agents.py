#!/usr/bin/env python3
"""
Remove the Kimi proxy sections from the AGENTS.md files of the projects.

The section was added when the Kimi provider was configured. The
provider is gone, and the section that describes it is a lie that the
agent reads as an instruction.
"""
import os
import re
import glob
import sys

# The directory of the projects is the one the environment names, and
# the one next to this repository when the environment says nothing.
#
# A path that names one machine is a path that is wrong on every other
# machine, and a script that is wrong on every other machine is a
# script that is never run again.
SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
PROJECT_ROOT = os.path.dirname(SCRIPT_DIR)
PROJECTS_DIR = os.environ.get('PROJECTS_DIR') or os.path.join(os.path.dirname(PROJECT_ROOT), 'Projects')

# The section runs from its heading to the next heading, the next
# horizontal rule, or the end of the file.
KIMI_SECTION = re.compile(r'\n## Kimi/Moonshot Proxy.*?(?=\n## |\n---|\Z)', re.DOTALL)


def clean_agents_content(content):
    """Return the content without the Kimi section, and whether it changed."""
    new_content = KIMI_SECTION.sub('', content)
    return new_content, new_content != content


def clean_agents_file(agents_file):
    """Clean one file. Returns True when the file was changed."""
    with open(agents_file) as handle:
        content = handle.read()

    new_content, changed = clean_agents_content(content)

    if changed:
        with open(agents_file, 'w') as handle:
            handle.write(new_content)

    return changed


def main():
    projects_dir = sys.argv[1] if len(sys.argv) > 1 else PROJECTS_DIR

    for agents_file in sorted(glob.glob(f"{projects_dir}/*/AGENTS.md")):
        project = os.path.basename(os.path.dirname(agents_file))
        if clean_agents_file(agents_file):
            print(f"[{project}] Kimi section removed")
        else:
            print(f"[{project}] nothing to remove")

    print("\nDone")


if __name__ == "__main__":
    main()
