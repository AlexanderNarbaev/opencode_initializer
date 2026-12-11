# Inventory and verification

OpenCode Initializer bootstraps development environments for engineers and platform teams. The shell entry point is `setup.sh`; the post-install command line is `dev.sh`.

## What the project is made of

The project is made of these surfaces. Each one is named by the place it lives in, not by how much of it there is — a count that is written down goes stale the moment the next change lands.

| Surface | Where it lives | What it holds |
| --- | --- | --- |
| The orchestrator | `setup.sh` | The steps of the installation and the modes it runs in |
| The modules | `src/lib/` | One concern each: the system, the toolchains, the agent, the infrastructure |
| The helpers | `src/lib/helpers.sh` | The pieces every module needs: logging, downloads, packages, privilege |
| The mode scripts | `src/modes/` | The modes that end the run early: the check, the fix, the update |
| The configuration of the agent | `src/data/opencode.global.template.json` | The agents, the permissions, the limits, the plugins |
| The catalogue of the providers | `src/data/providers.json` | Every provider the project knows about, with the model and the cost |
| The catalogue of the MCP profiles | `src/data/mcp-profiles.json` | Every MCP server the project can wire, and how it is launched |
| The routing of the models | `src/data/routing.json` | Which model serves which kind of task |
| The machine-readable inventory | `src/data/platform-manifest.json` | The contract the tooling reads |
| The Cockpit | `src/cockpit/` | The terminal view of the machine |
| The panel | `src/gui/` | The web view of the machine |
| The gates | `scripts/check-*.sh`, `scripts/audit-*.sh` | What has to be true before a change lands |
| The tests | `tests/` | The behaviour of every module, and the installation as a whole |

## How to read the live inventory

The counts are not written down here, because a count that is written down is a count that is stale. Every one of them is a command that reads the code:

```bash
# The shell modules that are tracked
git ls-files src/lib | awk '/^src\/lib\/[^/]+\.sh$/ {n++} END {print n+0}'

# The agents, the permissions, the limits, the plugins, the MCP servers
jq '{agents: (.agents | length), plugins: (.plugin | length), mcp: (.mcp | length)}' \
  src/data/opencode.global.template.json

# The catalogue of the providers
jq '.providers | length' src/data/providers.json

# The machine-readable inventory, and the check that it agrees with the code
bash scripts/update-platform-manifest.sh --check

# The whole inventory, from the code itself
bash scripts/audit-module-reachability.sh
bash dev.sh list
```

## The state of the machine

A person who wants to know whether the machine is healthy asks the machine, not this document:

```bash
bash dev.sh health
bash dev.sh doctor
```

The check that keeps the prose free of stale counts is `scripts/check-doc-counts.sh`. It fails when a number that describes the size of the project appears in the prose of a user-facing document, and it passes when the document says what the project does and where the number comes from.

## Verification of a change

```bash
bash -n setup.sh dev.sh
bash tests/run_tests.sh
bash scripts/check-doc-counts.sh
bash scripts/check-doc-links.sh
bash scripts/check-version-consistency.sh
```

See [LICENSE](LICENSE) for MIT terms and `.gitmodules` for upstream project boundaries. Use the release and CI
workflows for the history of the project.
