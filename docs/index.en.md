# OpenCode Initializer v17.1.0

**OpenCode Initializer prepares a development environment on Linux and WSL2.** The installer checks available tools, sets up language toolchains, Docker and OpenCode, and records progress so you can resume after an interruption.

You can also use the engineering workflow independently of the installer. **AIPDLC** (Adaptive AI-native Engineering Lifecycle Platform) records requirements, attempts, check results and human decisions. A local workflow uses Git, the Go core and an isolated executor. It can run without a model subscription or a cluster.

## Evaluate a change with your team

**Start with one change your team already knows how to check.** The [corporate pilot](guides/corporate-pilot.en.md) runs in a separate directory. It needs no workstation installation, cloud account or model key. Keep the test result, human decision and business value separate.
[Download the Linux x86-64 W10 kit](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip) · [SHA-256](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip.sha256) · Open `README.en.md` after extraction.

| I want to | Start here | What to look for |
|---|---|---|
| Try the process | [Offline walkthrough](guides/aipdlc-usage.en.md) | Which changes reach a reviewer |
| Compare assistants | [Cost and quality](guides/ai-evaluation.en.md) · [Team outcomes](guides/outcomes.en.md) | Rework and cost per accepted result |
| Work together | [PostgreSQL registry](guides/aipdlc-team.en.md) · [Integrations](guides/integrations.en.md) | Who can publish, how conflicts are handled |
| Practice recovery | [Isolated release](guides/aipdlc-release.en.md) | Which build is running and how to roll it back |
| Decide what to keep | [Alternatives and integrations](comparison.en.md) | Which tools already solve the problem |

## Set up a workstation

| Goal | Command | What to inspect |
|---|---|---|
| Explore the installer | `bash setup.sh --help` | Modes and flags for your system |
| Prepare a new machine | `bash setup.sh --dry-run --full` | Planned changes before installation |
| Diagnose a failure | `bash setup.sh --health` | Components and service availability |
| Scaffold a directory | `bash setup.sh --new ~/Projects/example` | Files created for the project |
| Inspect the work queue | `bash dev.sh aipdlc plan --explain` | Order, dependencies and forecast basis |
| Check readiness | `bash dev.sh aipdlc readiness` | Sources, scope and outstanding checks |

### Installation

Open a Linux terminal as your regular user. In WSL2, work on the Linux filesystem. Record the revision to reuse the same installer source later.

```bash
git clone https://github.com/AlexanderNarbaev/opencode_initializer.git
cd opencode_initializer
git rev-parse HEAD
bash -n setup.sh
bash setup.sh --help
bash setup.sh --dry-run --full
```

Review the plan and any local settings first. Full installation can change system packages, shell configuration and services. Run it only on the machine you intend to configure.

```bash
bash setup.sh --full
bash setup.sh --health
bash dev.sh list
```

For an existing project, save your work in Git and back up local settings that Git ignores. After a failure, inspect the log under `~/.cache/opencode-setup/`, fix the cause and repeat the original command. The installer consults the `progress` file. Save your OpenCode settings before using `--fix-config`, which regenerates the configuration.

### From a task to an accepted result

Follow the [offline example](guides/aipdlc-usage.en.md) in a temporary repository. The executor runs in a Linux sandbox without network access. Each criterion specifies a check and an expected result. After verification the task waits for a human decision. Approving a lesson with an executable check changes the checks applied to future work.

```bash
bash dev.sh aipdlc readiness --profile pilot --require
bash dev.sh aipdlc measure --json
bash dev.sh aipdlc readiness --profile production --require
```

The final command returns a nonzero exit code while required evidence is missing. Start the installed panel with `bash dev.sh gui start` and open **Readiness and evidence**. The CLI and panel share a [project registry](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/knowledge/readiness.json). Local profile tests and kind do not establish deployment at an external site. The measurement report distinguishes review delay, rework and cost where a price is available.

## Project map

| Component | Responsibility |
|---|---|
| `setup.sh` and `src/lib/` | Installation, recovery, infrastructure and profiles |
| `dev.sh` | Diagnostics, environment management and AIPDLC commands |
| `src/data/` | Provider catalogs, policies, routing and project checks |
| `contracts/`, `core/`, `operator/` | Contracts, planning and local or Kubernetes execution |
| `knowledge/` | Tasks, incidents, decisions and project history |
| `src/gui/` | Plans, measurements and evidence |

[AIPDLC architecture](architecture/aipdlc.en.md) · [W9 acceptance](requirements/aipdlc-w9.en.md) · [Design history](guides/project-origins.en.md) · [Offline installation](guides/airgap-offline.en.md)

[GitHub](https://github.com/AlexanderNarbaev/opencode_initializer) · [MIT](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/LICENSE)
