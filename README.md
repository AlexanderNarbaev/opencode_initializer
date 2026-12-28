[EN](README.md) | [RU](README.ru.md)

# OpenCode Initializer v17.1.0

<p align="center">
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/test.yml?branch=main&label=tests" alt="Tests"></a>
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/shellcheck.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/shellcheck.yml?branch=main&label=shellcheck" alt="ShellCheck"></a>
  <a href="https://alexandernarbaev.github.io/opencode_initializer/"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/docs.yml?branch=main&label=docs" alt="Docs"></a>
  <a href="https://alexandernarbaev.github.io/opencode_initializer/"><img src="https://img.shields.io/badge/docs-online-4051b5.svg" alt="Documentation"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer"><img src="https://img.shields.io/github/stars/AlexanderNarbaev/opencode_initializer?style=social" alt="GitHub stars"></a>
  <a href="https://gitverse.ru/AlexandrNarbaev/opencode_initializer"><img src="https://img.shields.io/badge/gitverse-mirror-8b5cf6.svg" alt="GitVerse Mirror"></a>
</p>

**OpenCode Initializer prepares a development environment on Linux and WSL2.** The installer checks available tools, sets up language toolchains, Docker and OpenCode, and records progress so you can resume after an interruption.

You can also use the engineering workflow independently of the installer. **AIPDLC** (Adaptive AI-native Engineering Lifecycle Platform) records requirements, attempts, check results and human decisions. A local workflow uses Git, the Go core and an isolated executor. It can run without a model subscription or a cluster.

## Evaluate a change with your team

**Start with one change your team already knows how to check.** The [corporate pilot](docs/guides/corporate-pilot.en.md) runs in a separate directory. It needs no workstation installation, cloud account or model key. Keep the test result, human decision and business value separate.
[Download the Linux x86-64 W10 kit](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip) · [SHA-256](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip.sha256) · Open `README.en.md` after extraction.

| I want to | Start here | What to look for |
|---|---|---|
| Try the process | [Offline walkthrough](docs/guides/aipdlc-usage.en.md) | Which changes reach a reviewer |
| Compare assistants | [Cost and quality](docs/guides/ai-evaluation.en.md) · [Team outcomes](docs/guides/outcomes.en.md) | Rework and cost per accepted result |
| Work together | [PostgreSQL registry](docs/guides/aipdlc-team.en.md) · [Integrations](docs/guides/integrations.en.md) | Who can publish, how conflicts are handled |
| Practice recovery | [Isolated release](docs/guides/aipdlc-release.en.md) | Which build is running and how to roll it back |
| Decide what to keep | [Alternatives and integrations](docs/comparison.en.md) | Which tools already solve the problem |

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

Follow the [offline example](docs/guides/aipdlc-usage.en.md) in a temporary repository. The executor runs in a Linux sandbox without network access. Each criterion specifies a check and an expected result. After verification the task waits for a human decision. Approving a lesson with an executable check changes the checks applied to future work.

```bash
bash dev.sh aipdlc readiness --profile pilot --require
bash dev.sh aipdlc measure --json
bash dev.sh aipdlc readiness --profile production --require
```

The final command returns a nonzero exit code while required evidence is missing. Start the installed panel with `bash dev.sh gui start` and open **Readiness and evidence**. The CLI and panel share a [project registry](knowledge/readiness.json). Local profile tests and kind do not establish deployment at an external site. The measurement report distinguishes review delay, rework and cost where a price is available.

## Project map

| Component | Responsibility |
|---|---|
| `setup.sh` and `src/lib/` | Installation, recovery, infrastructure and profiles |
| `dev.sh` | Diagnostics, environment management and AIPDLC commands |
| `src/data/` | Provider catalogs, policies, routing and project checks |
| `contracts/`, `core/`, `operator/` | Contracts, planning and local or Kubernetes execution |
| `knowledge/` | Tasks, incidents, decisions and project history |
| `src/gui/` | Plans, measurements and evidence |

[AIPDLC architecture](docs/architecture/aipdlc.en.md) · [W9 acceptance](docs/requirements/aipdlc-w9.en.md) · [W10 validation](docs/requirements/aipdlc-w10.en.md) · [Design history](docs/guides/project-origins.en.md) · [Offline installation](docs/guides/airgap-offline.en.md) · [Documentation](https://alexandernarbaev.github.io/opencode_initializer/)

## Modes

| Mode | Flag | Description |
|------|------|-------------|
| Full | `--full` (default) | Install the selected toolchains and services |
| Reinit | `--reinit` | Reinstall tools, preserve data |
| New Project | `--new <dir>` | Initialize new project only |
| CI/CD | `--ci` | OpenCode CLI, essential MCP servers and registry plugins. Skips workstation tools and model downloads. |
| Health | `--health` | Full diagnostics |
| Update | `--update` | Update installed tools |
| Upgrade | `--upgrade` | Full system upgrade chain |
| Interactive | `--interactive` | Component-by-component selection |
| Fix Config | `--fix-config` | Regenerate opencode.json only |
| Fix ZSH | `--fix-zshrc` | Repair .zshrc |
| Dry Run | `--dry-run` | Preview mode, no changes |
| Air Gap | `--airgap` | Fully offline install from local bundle |

## Credentials and releases

Use `--keys-file` with a private file outside the repository. Restrict it to the owner with `chmod 600`. Keep credentials out of command history, logs and project configuration. Review the provider policy before enabling an external route.

For a packaged installation, use the [release assets](https://github.com/AlexanderNarbaev/opencode_initializer/releases). Verify the archive checksum and the signing identity against the [release workflow](.github/workflows/release.yml) before extracting it.

## Daily operation

Use the [CLI reference](docs/reference/index.en.md) for flags, the [user guide](docs/user-guide/index.en.md) for tools and services and the [runbook](docs/runbook/operations-runbook.md) for recovery. Linux and WSL2 are the primary systems. Support for macOS is limited. Native Windows does not run the Linux sandbox.

## Documentation

- [Full Guide](https://alexandernarbaev.github.io/opencode_initializer/) — MkDocs Material site (EN/RU)
- [Team Setup Guide](docs/guides/team-setup.en.md) — onboarding colleagues
- [Architecture](https://alexandernarbaev.github.io/opencode_initializer/architecture/) — C4 diagrams, module reference
- [AGENTS.md](AGENTS.md) — AI agent documentation
- [Contributing Guide](CONTRIBUTING.md)
- [Security Policy](SECURITY.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)
- [Changelog](CHANGELOG.md)

## Community

- [GitHub Issues](https://github.com/AlexanderNarbaev/opencode_initializer/issues)
- [GitVerse Mirror](https://gitverse.ru/AlexandrNarbaev/opencode_initializer)

## License

MIT (c) 2025-2026 [Alexander Narbaev](https://github.com/AlexanderNarbaev)
