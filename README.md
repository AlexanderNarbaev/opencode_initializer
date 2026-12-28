[EN](README.md) | [RU](README.ru.md)

# OpenCode Initializer v17.0.0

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

Once the environment works, you can manage engineering tasks in the same repository. **AIPDLC** (Adaptive AI-native Engineering Lifecycle Platform) records requirements, attempts, check results and human decisions. A local workflow uses Git, the Go core and an isolated executor. It can run without a model subscription or a cluster.

## Choose a starting point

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
bash dev.sh aipdlc readiness --profile demo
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

[AIPDLC architecture](docs/architecture/aipdlc.en.md) · [W8 criteria](docs/requirements/aipdlc-w8.en.md) · [Design history](docs/guides/project-origins.en.md) · [Offline installation](docs/guides/airgap-offline.en.md) · [Documentation](https://alexandernarbaev.github.io/opencode_initializer/)

## Modes

| Mode | Flag | Description |
|------|------|-------------|
| Full | `--full` (default) | Install the selected toolchains and services |
| Reinit | `--reinit` | Reinstall tools, preserve data |
| New Project | `--new <dir>` | Initialize new project only |
| CI/CD | `--ci` | Headless CI: OpenCode CLI + essential MCPs |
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

### Deployment Profiles

```bash
# Corporate environment — point to existing infrastructure
DEPLOYMENT_PROFILE=corporate \
  POSTGRES_MODE=external POSTGRES_EXTERNAL_URL=pg.internal:5432 \
  GRAFANA_MODE=external EXTERNAL_GRAFANA_URL=https://grafana.company.com \
  PROMETHEUS_MODE=external EXTERNAL_PROMETHEUS_URL=https://prom.internal:9090 \
  OTEL_EXPORTER_ENABLED=true OTEL_EXPORTER_ENDPOINT=otel-collector:4317 \
  bash setup.sh --full

# Air-gapped — local LLMs only
bash setup.sh --isolated --full
```

### Interactive

```bash
bash setup.sh --interactive     # Choose what to install
bash setup.sh --dry-run --full  # Preview without changes
```

### Post-Install CLI

```bash
dev health              # Full diagnostics
dev list                # List installed components
dev update              # Update everything + migrations
dev self-update         # Update the installer itself
dev version-check       # Compare installed vs latest versions
dev config              # Edit setup config file
dev provider-check      # Check AI provider connectivity
dev autoupdate          # Run topgrade full system update
# dev remove java       # Optional removal
dev plugins list        # Show installed plugins
dev stability           # Diagnose freezes: GPU hang, container egress, storage
dev credentials         # Verify provider keys across the credential stores

# Observability
dev observability status    # Prometheus + Grafana status
dev observability reload    # Regenerate prometheus.yml + restart
dev metrics start           # Start metrics exporter
dev metrics status          # View real-time metrics

# Infrastructure
dev infra up                # Start all Docker services
dev infra status            # Container health overview
dev infra down              # Stop all services

# Isolated Circuit (air-gapped LLM)
dev isolated on              # Enable local-only mode
dev isolated status          # Check current state

# Model Management
dev models coding            # Get model recommendation for coding
dev models install qwen3:32b # Download local model
dev models list-local        # List installed local models

# GUI & Cockpit
dev gui start                # Start Web GUI (http://localhost:4200)
cockpit                      # Launch TUI (or run 'dev install cockpit')

# Backup
dev backup create            # Backup all configs
dev backup list              # Show available backups
dev backup restore <file>    # Restore from backup

# Add components later
dev install llm              # Add GPU/LLM support
dev install docker           # Install Docker Engine
```

## Observability Stack

### Components

| Component | Port | Description | Auto-Start |
|-----------|------|-------------|------------|
| **Prometheus** | 9090 | Metrics collection & storage | systemd `opencode-infra.service` |
| **Grafana** | 3001 | Dashboards (infrastructure + agent performance) | systemd `opencode-infra.service` |
| **Node Exporter** | 9100 | System metrics (CPU, RAM, disk, uptime) | Docker `unless-stopped` |
| **OpenCode Metrics** | 9464 | Sessions, WAL, containers, models, config | systemd `opencode-metrics.service` |

### Dashboards

- **Infrastructure Overview** (`/d/opencode-infra`): Container status, PostgreSQL connections, Redis memory, Qdrant collections, service uptime
- **Agent Performance** (`/d/opencode-tokens`): Token usage, cost estimates, active sessions, model distribution, provider costs

### Access

```bash
# Web GUI Metrics tab
http://localhost:4200  →  Metrics tab (Grafana iframe)

# Cockpit TUI
cockpit → Tab 8 (Grafana) → Press 'o' to open in browser

# Direct
http://localhost:3001  →  Grafana (admin/admin)
http://localhost:9090  →  Prometheus
http://localhost:9464/metrics  →  OpenCode metrics
```

## Port Management

All service ports are configurable via environment variables or `~/.config/opencode-setup/setup.conf`:

```bash
# Override default ports
POSTGRES_PORT=5433
GRAFANA_PORT=3002
METRICS_EXPORTER_PORT=9465

# Or use auto-detection (set to 0)
POSTGRES_PORT=0   # Finds first free port ≥ 5432

# Service modes
POSTGRES_MODE=external  POSTGRES_EXTERNAL_URL=pg.internal:5432
REDIS_MODE=disabled
```

## Options

| Flag | Description |
|------|-------------|
| `-k, --api-key <key>` | OpenCode Go API key |
| `--deepseek-key <key>` | DeepSeek API key |
| `--isolated` | Enable Isolated Circuit Mode (local LLM only) |
| `--zai-key <key>` | z.ai GLM API key |
| `--openrouter-key <key>` | OpenRouter API key |
| `--alibaba-key <key>` | Alibaba Qwen API key |
| `--deepinfra-key <key>` | DeepInfra API key |
| `--with-observability` | Enable Prometheus + Grafana |
| `--with-grafana` | Enable Grafana dashboards |
| `--with-prometheus` | Enable Prometheus monitoring |
| `--with-all-infra` | Enable all infrastructure services |
| `--github-token <token>` | GitHub personal access token |
| `--gitlab-token <token>` | GitLab personal access token |
| `--google-maps-key <key>` | Google Maps API key |
| `-s, --sudo-pass <pass>` | **[DEPRECATED]** Use `SUDO_PASS` env or interactive `read -s` |
| `-p, --project-dir <dir>` | Project directory (default: ~/Projects) |
| `-n, --git-name <name>` | Git user name |
| `-e, --git-email <email>` | Git user email |

## Platform Support

| Package Manager | Distributions | Arch |
|----------------|---------------|------|
| apt | Ubuntu, Debian, Mint, Pop!_OS | amd64, arm64 |
| dnf | Fedora, RHEL, CentOS Stream | amd64, arm64 |
| pacman | Arch, Manjaro, EndeavourOS | amd64 |
| apk | Alpine Linux | amd64, arm64 |
| zypper | openSUSE | amd64 |
| brew | macOS, Linuxbrew | amd64, arm64 |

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
