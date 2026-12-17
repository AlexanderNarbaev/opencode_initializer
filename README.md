[EN](README.md) | [RU](README.ru.md)

# OpenCode Initializer v17.0.0

> Release line: **v16.x** — the exact patch version is the canonical one in `package.json`.

> **Operating Model:** Multi-Agent Framework v3.0 | **Wave:** [current_wave.md](./current_wave.md) | **Checkpoint:** [session_checkpoint.json](./session_checkpoint.json)
<p align="center">
  <b>AI-Native SDD Harness — one-command AI-enhanced development environment for WSL2, Linux, and macOS.</b><br>
  <sub>Platform tooling · OpenCode configuration · deployment profiles · CI</sub>
</p>

<p align="center">
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/test.yml?branch=main&label=tests" alt="Tests"></a>
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/shellcheck.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/shellcheck.yml?branch=main&label=shellcheck" alt="ShellCheck"></a>
  <a href="https://alexandernarbaev.github.io/opencode_initializer/"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/docs.yml?branch=main&label=docs" alt="Docs"></a>
  <a href="https://alexandernarbaev.github.io/opencode_initializer/"><img src="https://img.shields.io/badge/docs-online-4051b5.svg" alt="Documentation"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer"><img src="https://img.shields.io/github/stars/AlexanderNarbaev/opencode_initializer?style=social" alt="GitHub stars"></a>
  <a href="https://gitverse.ru/AlexandrNarbaev/opencode_initializer"><img src="https://img.shields.io/badge/gitverse-mirror-8b5cf6.svg" alt="GitVerse Mirror"></a>
</p>

---

## Quick Start

Inspect the pinned checkout and review the selected mode and dependency sources before running the installer. The commands below check syntax and display options without installing. The pin fixes this repository revision. Review submodule pins and the versions fetched by the selected mode separately.

```bash
git clone --no-checkout https://github.com/AlexanderNarbaev/opencode_initializer.git
cd opencode_initializer
git checkout --detach a0d86bb75bc5c4871f5073003afb0b697c2ad8dc
git submodule status
less setup.sh
bash -n setup.sh
sed -n '/^Usage: bash setup.sh/,/^USAGE$/p' setup.sh
```

The selected mode determines which tools and services are installed. See [Inventory and verification](docs/portfolio-inventory.en.md) for the scope of published counts.

[Full Documentation](https://alexandernarbaev.github.io/opencode_initializer/)

> **macOS users:** Requires `bash>=4` and `grep` with `-E` support (GNU grep). Install via `brew install bash grep`.
> Associative arrays (`declare -A`) require bash>=4; macOS stock bash 3.2 needs `brew install bash`.

See [inventory and verification](docs/portfolio-inventory.en.md) for source definitions and commands.

## Feature Grid

| Category | Capability | Details |
|----------|------------|---------|
| Languages | Toolchains | Java 25, Node.js 24, Python 3.14, Go 1.26, Rust (stable), .NET 10 |
| LSP Servers | Language servers | typescript, pyright, gopls, bash, yaml, json, css, html, dockerfile, markdown |
| AI Providers | Cloud and local | DeepSeek, **z.ai GLM-5.2**, **OpenRouter**, OpenAI, Anthropic Claude 4, Google Gemini, xAI Grok 4, MiniMax, Moonshot Kimi, **Alibaba Qwen3**, **DeepInfra**, Groq, Together, Fireworks, Perplexity, Mistral, Cohere, Cerebras, OpenCode (Go), MiMo + local (Ollama, vLLM, SGLang) — **enabled: MiniMax + DeepSeek** |
| Model Router | Task profiles | coding, reasoning, fast, agentic, budget, vision, isolated, ru_cn, testing |
| CLI Modes | Modes | full, reinit, new, health, update, upgrade, interactive, ci, fix-config, fix-zshrc, dry-run, airgap |
| Infrastructure | Services | PostgreSQL, Qdrant, Redis, Prometheus, Grafana, Node Exporter, MemoryLayer |
| Tests | Unit, integration and E2E suites | run them with `bash tests/run_tests.sh` |
| TOML Config | ✅ | Declarative config via setup.toml (precedence: CLI > env > toml > defaults) |
| Fault Tolerance | ✅ | Per-step error recovery with PARTIAL state tracking |
| WAL Race Fix | ✅ | Atomic writes via flock with mkdir fallback |
| Parallel Install | ✅ | Layer-based parallel module execution with dependency awareness |
| Download Cache | ✅ | Centralized package caching with dedup and integrity checks |
| APM Preparation | ✅ | apm.yml generation from setup.toml, SBOM export |
| APM Integration | ✅ | `apm install opencode_initializer`, policy management, update/uninstall |
| Multi-Agent | ✅ | GitHub Copilot, Claude, Cursor, VS Code settings generation |
| GitVerse Mirrors | ✅ | NPM, PyPI, Go, Crates, Docker mirrors for RU/CN regions |
| Auto-Sync | ✅ | Background daemon for automatic updates (plugins, MCP servers, dependencies) |
| Security Scanner | ✅ | Secret detection, SHA256 verification, permission audit, vulnerability scanning |
| Performance Benchmark | ✅ | Network, disk, CPU, memory benchmarks with JSON reports |
| Incremental Install | ✅ | Skip already-installed modules (24h marker) |
| Skip Flags | ✅ | `--skip devbox,gui,caching` to exclude specific modules |
| Observability | Full stack | Prometheus metrics, Grafana dashboards, OpenCode metrics exporter, Node Exporter system metrics |
| GUI | Web | Provider status, model manager, model router, MCP/LSP management, infra monitoring, Grafana iframe, backup, Isolated Circuit toggle |
| Package Managers | Cross-distro | apt, dnf, pacman, apk, zypper, brew |

## Architecture Documentation

Comprehensive architecture documentation covering LLM fundamentals, AIPDLC methodology, agent roles, security model, and skills organization:

- [LLM Fundamentals 2026](docs/architecture/llm-fundamentals-2026.md) — Transformers, attention, MoE, speculative decoding, KV cache, GPU landscape, pricing
- [AIPDLC Integration Guide](docs/architecture/aipdlc-integration-guide.md) — AI-Powered Development Lifecycle methodology, Control Plane, agent roles, isolation, MCP
- [The System of the Machine (AIPDLC)](docs/architecture/aipdlc.en.md) — the contracts, the core, the two executors and the memory of the machine
- [How the System of the Machine Is Used](docs/guides/aipdlc-usage.en.md) — from a bug in the production to a lesson the machine keeps
- [ADR: the core of the system is in Go](docs/architecture/adr/aipdlc-core-language.en.md) — why the core is not a shell program
- [ADR: the memory of the machine belongs to the project](docs/architecture/adr/aipdlc-memory-in-project.en.md) — why the memory is not inside the harness
- [Agent Roles 2026](docs/architecture/agent-roles-2026.md) — Commander/Planner/Worker/Reviewer hierarchy, capabilities, communication protocol
- [Security Model 2026](docs/architecture/security-model-2026.md) — OWASP AST10, isolation, secret management, OPA policies, Zero Trust
- [Skills Organization 2026](docs/architecture/skills-organization-2026.md) — Skill categories, AIPDLC mapping, composition, performance

### New Integrations

- **DeepSeek Harness** (`49-deepseek-harness.sh`): `dsh` agent harness — "everything is a plugin" (Cordis), Web UI on port 3080
- **Sandcastle** (`50-sandcastle.sh`): sandboxed AI coding agents (Docker/Podman/Vercel) via the `sandcastle.run()` API
- **OpenCode Desktop** (`51-opencode-desktop.sh`): desktop GUI for OpenCode (.deb/.rpm/AppImage)
- **Matt Pocock Skills**: 17 engineering skills (TDD, code review, codebase design, domain modeling, debugging, wayfinder, wizard, and more) under `.opencode/skills/matt-pocock/`

### v2.0.0 — Infrastructure as Code + Isolated Circuit + Observability

- **Infrastructure as Code**: PostgreSQL + Qdrant + Redis + Prometheus + Grafana + Node Exporter + MemoryLayer via Docker Compose
- **Cockpit TUI**: terminal UI (Services, Plugins, GPU/Models, Sessions, Tasks, Logs, Infra, Grafana)
- **Web GUI**: Full management dashboard on port 4200 with Metrics iframe, model switching, infrastructure control
- **Isolated Circuit Mode**: Air-gapped LLM operation with local OpenAI-compatible backends (Ollama, vLLM, SGLang)

### v15.0.0 — Skill Management + Agent Orchestration + Enterprise + Harness + PLA + RAG

- **Skill Management** (62-65): Registry, manager, security scanning, evaluation framework
- **Agent Orchestration** (66-71): Orchestrator, pipeline, mesh, protocol, context engine, memory layer
- **Enterprise Features** (72-77): RBAC, governance, compliance (SOC2/ISO27001), security posture, analytics, observability
- **Ecosystem Expansion** (78-82): Marketplace, plugin manager, templates, integrations, connectors
- **Agent Harness** (83-100): Context engineering, learning, automation, sandbox, CI/CD, workflow engine, security policies, secrets manager, harness core (TAO loop), tools, memory, prompt (SCEI), state, errors, guardrails, verify, subagents
- **PLA & RAG** (101-110): Pipeline micro-prompts (extract, analyze, verify, synthesize, coordinate), hybrid RAG (BM25 + Vector), RRF fusion
- **Production Hardening** (111-116): Performance optimizer, cache manager, security hardening, vulnerability scan, scalability, load balancer
- **CI/CD**: GitHub Actions (test, lint, docs, release)
- **Documentation**: CLI reference, examples, integration tests, benchmarks
- **z.ai GLM-5.2**: Primary provider for RU/CN markets, OpenAI-compatible API, free tier
- **OpenRouter**: Aggregator access to 100+ models via single API key
- **OpenCode Metrics**: Real-time Prometheus exporter on port 9464 — sessions, WAL entries, container health, Ollama models, active configuration
- **Node Exporter**: System-level metrics (CPU, RAM, disk, uptime) scraped by Prometheus
- **Grafana Dashboards**: Infrastructure overview + Agent performance — auto-provisioned
- **Port Auto-Detection**: Automatic port conflict resolution with shifting — env var overrides for all services
- **Deployment Profiles**: personal / corporate / airgapped / hybrid with per-service mode control (local/external/disabled)
- **Unified Service Layer**: Single configuration point for all 18 infrastructure services via `setup.conf`
- **External Service Support**: Point any component to external URLs — corporate OTel, existing Grafana, managed databases
- **MemoryLayer**: AI memory system with Ollama embed proxy (mxbai-embed-large, 1024-dim)

### v3.0.0 — SDD-native AI Harness: Audit & Governance

- **Model Governance** (`43-governance.sh`): `model-policy.json` per-project allowlist/blocklist, 3 enforcement modes (allow-all/allowlist/corporate)
- **PII Sanitizer** (`45-pii-guard.sh`): 9 detectors (email, phone, INN, SNILS, passport, credit card, IP, API key) — pre-LLM-request gate
- **Audit Trail** (`44-audit.sh`): 7 WAL event types (model_call, tool_call, provider_switch, pii_redacted, checkpoint, error, session_boundary), SHA-256 hash-chain, rotation >10MB → gzip+Qdrant
- **Constitution + Spec Format** (`41-constitution.sh`): `memory/constitution.md` generator, SDD workflow (constitution→specify→clarify→plan→tasks→implement→verify→converge)
- **Lifecycle Hooks** (`42-hooks.sh`): pre-request, post-response, pre-commit, on-error hooks framework
- **Offline Bundle** (`46-offline-bundle.sh`): `dev bundle create` for fully air-gapped installation, SHA-256 manifest
- **Supply-Chain Hardening**: `curl|sh` → download+verify SHA256 for all 6 affected modules (mise, devbox, WasmEdge, Shokunin, Oh My Zsh, Qodana)
- **SOC2/ISO27001 Ready**: Compliance checklists (CC5.2/CC7.2/CC8.2, A.9/A.12/A.14/A.16/A.17/A.18 + GDPR Art.32/35)
- **Scheduled Security**: Systemd timer for daily Trivy + Qodana scan, SBOM generation (CycloneDX), pre-commit hook

## Architecture

```
opencode_initializer/
├── setup.sh                  # Orchestrator
├── dev.sh                    # CLI: dev install|remove|update|health|metrics|observability|isolated|...
├── opencode.json             # Generated OpenCode multi-provider config
├── src/
│   ├── lib/                  # shell libraries
│   │   ├── helpers.sh        # _curl, _retry, _npm_install infrastructure
│   │   ├── 00-core.sh        # OS/PKG/ARCH detection, mirrors, progress, ISOLATED_CIRCUIT, port resolution
│   │   ├── 01-system.sh      # System packages (cross-distro: apt/dnf/pacman/apk/zypper/brew)
│   │   ├── ...               # 02-29: Languages, tools, infrastructure
│   │   ├── 30-infra.sh       # Infrastructure: PostgreSQL + Qdrant + Redis + Prometheus + Grafana + Node Exporter + MemoryLayer
│   │   ├── 31-cockpit.sh     # Cockpit TUI server management daemon
│   │   ├── 32-isolated.sh    # Isolated Circuit Mode — air-gapped LLM
│   │   ├── 33-services.sh    # Unified Service Layer — port resolution, service modes, deployment profiles
│   │   ├── 34-observability.sh  # Prometheus + Grafana observability stack + OTel
│   │   ├── 35-gui.sh         # Web GUI (Node.js, port 4200)
│   │   ├── 36-model-router.sh   # Model routing intelligence (9 task profiles, cost table)
│   │   ├── 37-wal.sh         # Write-Ahead Log — setup + agent session journal
│   │   ├── version-check.sh  # Version comparison (toolchain + npm packages)
│   │   └── pre-session-check.sh  # Pre-session provider/model validation
│   ├── cockpit/               # Go TUI source (BubbleTea framework)
│   ├── gui/                   # Web GUI (Node.js server + HTML dashboard)
│   ├── grafana/               # Grafana provisioning (datasources + dashboards)
│   ├── systemd/               # Systemd user units (opencode-metrics.service)
│   └── modes/                 # 6 mode scripts (ci, fix-zshrc, health, interactive, new, upgrade)
├── scripts/                   # Utilities (provider-check, embed-proxy, ai-router, oc-*)
│   ├── oc-metrics.py          # OpenCode Prometheus metrics exporter (:9464)
│   ├── oc-sdk.py              # Python SDK
│   ├── embed-proxy.py         # Ollama → MemoryLayer embedding bridge
│   └── ai-router.sh           # Model routing intelligence (+ ai-router.json config)
├── tests/                     # Unit, integration and E2E suites
├── migrations/                # Timestamped, idempotent migrations
├── docs/                      # MkDocs Material documentation site (EN/RU)
├── .github/                   # CI workflows (test, shellcheck, build, security, docs)
└── CHANGELOG.md, CONTRIBUTING.md, CODE_OF_CONDUCT.md, SECURITY.md, LICENSE
```

## Modes

| Mode | Flag | Description |
|------|------|-------------|
| Full | `--full` (default) | Complete bootstrap — all modules |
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

## Installation

### From the release

The release of the project carries the archive of the project, the sum
of it and the signature of it. The sum is checked before the archive is
opened, and the signature is checked with the program of the signature:

```bash
VERSION=16.2.0
curl -fsSLO "https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v${VERSION}/opencode_initializer-${VERSION}.tar.gz"
curl -fsSLO "https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v${VERSION}/opencode_initializer-${VERSION}.tar.gz.sha256"
sha256sum --check "opencode_initializer-${VERSION}.tar.gz.sha256"
tar -xzf "opencode_initializer-${VERSION}.tar.gz"
cd "opencode_initializer-${VERSION}"
bash setup.sh --full
```

The signature of the release is a signature without a key that anyone
can read — the identity of the signer is the identity of the workflow
of the project:

```bash
cosign verify-blob \
  --certificate "opencode_initializer-${VERSION}.tar.gz.pem" \
  --signature "opencode_initializer-${VERSION}.tar.gz.sig" \
  --certificate-identity-regexp ".*" \
  --certificate-oidc-issuer-regexp ".*" \
  "opencode_initializer-${VERSION}.tar.gz"
```

### Full Install

```bash
bash setup.sh --full
```

### With API Keys

```bash
bash setup.sh --full \
  --deepseek-key "sk-..." \
  --zai-key "..." \
  --openrouter-key "sk-or-..." \
  --xai-key "xai-..." \
  --github-token "ghp_..." \
  --gitlab-token "glpat-..."
```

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
bash setup.sh --full --isolated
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
dev remove java         # Remove a component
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
| `-p, --project-dir <dir>` | Project directory (default: ~/projects) |
| `-n, --git-name <name>` | Git user name |
| `-e, --git-email <email>` | Git user email |

## Resilience

- **Progress tracking**: `~/.cache/opencode-setup/progress` records completed steps — re-runs are idempotent
- **Retry logic**: All curl downloads use 5 retries with exponential backoff
- **Mirror fallback**: Auto-detects inaccessible services and switches to mirrors (ghproxy.com, npmmirror.com, yandex.ru, goproxy.cn)
- **npm pack cache**: MCP `.tgz` files cached locally, survive npm cache clears
- **Bun binary paths**: Absolute paths to `~/.bun/bin/` — 0.5s cold start vs 5-15s with npx
- **Port auto-detection**: Collision-safe port assignment with automatic shifting
- **WSL2 optimization**: DNS fix, memory limits, mirrored networking, .wslconfig tuning
- **Dry-run mode**: Preview all changes without executing them
- **Isolated Circuit**: Air-gapped LLM operation with auto-detection of local backends
- **Deployment profiles**: Pre-configured behaviors for personal, corporate, airgapped, and hybrid environments

## Platform Support

| Package Manager | Distributions | Arch |
|----------------|---------------|------|
| apt | Ubuntu, Debian, Mint, Pop!_OS | amd64, arm64 |
| dnf | Fedora, RHEL, CentOS Stream | amd64, arm64 |
| pacman | Arch, Manjaro, EndeavourOS | amd64 |
| apk | Alpine Linux | amd64, arm64 |
| zypper | openSUSE | amd64 |
| brew | macOS, Linuxbrew | amd64, arm64 |

## Security

- All secrets in `~/.config/opencode/secrets.env` (chmod 600)
- `opencode-dcp` + `opencode-vibeguard`: context pruning, PII/secret filtering
- No hardcoded credentials in any source file
- All API keys via CLI arguments only
- ShellCheck CI on every push and PR
- Metrics exporter binds to 127.0.0.1 (local only)
- Systemd services run as user (no root)
- MIT licensed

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
