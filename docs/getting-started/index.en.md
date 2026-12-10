# :fontawesome-solid-download: Getting Started

New to opencode_initializer? This guide walks you through everything — from zero to a fully working AI-enhanced development environment.

!!! info "Time estimate"
    A full install takes **15-30 minutes** depending on your internet connection and machine speed. Re-runs are faster (idempotent).

## :fontawesome-solid-circle-info: What You Need

### System Requirements

| Requirement | Minimum | Recommended |
|-------------|---------|-------------|
| **OS** | Ubuntu 22.04+ / Debian 12 / WSL2 / Fedora 40+ | Ubuntu 24.04 LTS |
| **RAM** | 4 GB | 16 GB+ (for LLM features) |
| **Disk** | 10 GB free | 50 GB+ (with LLM models) |
| **Internet** | Broadband | Fast connection (many downloads) |
| **Shell** | bash 4.0+ | zsh (will be installed) |

### Before You Start

1. :fontawesome-solid-check: **Fresh OS install** recommended (or at least a clean user)
2. :fontawesome-solid-check: **Internet connection** — the script downloads lots of packages
3. :fontawesome-solid-check: **Sudo access** — you'll need to enter your password
4. :fontawesome-solid-check: **Review the script** — `curl -fsSL <url> | less` before piping to bash

## :fontawesome-solid-play: Installation

### Option 1: One-liner (easiest)

```bash
curl -fsSL https://raw.githubusercontent.com/AlexanderNarbaev/opencode_initializer/main/setup.sh | bash
```

### Option 2: Clone and run (more control)

```bash
git clone https://github.com/AlexanderNarbaev/opencode_initializer.git ~/opencode_initializer
cd ~/opencode_initializer
bash setup.sh
```

### Option 3: Specific mode

```bash
# Health check only (no changes)
bash setup.sh --health

# Interactive — choose what to install
bash setup.sh --interactive

# New project only (skip system tools)
bash setup.sh --new ~/my-project

# Preview mode (dry-run)
bash setup.sh --dry-run

# Refresh tools, keep data
bash setup.sh --reinit

# CI/CD headless mode (no GUI, no Docker, no ZSH)
bash setup.sh --ci
```

## :fontawesome-solid-wand-magic-sparkles: The guided setup

```bash
bash setup.sh --interactive
```

This is the mode for a machine nobody has prepared: it asks, in order, what
kind of machine this is, which model should pay for the work, where the
project files should go, and which components to install - and then it shows
the plan before anything changes.

**What it asks**

| Question | Why it matters |
|----------|----------------|
| The profile | It decides which models are allowed, whether the machine may reach the internet, and what the audit trail records. |
| The project folder | The files the run generates go there. |
| The git identity | Read from the existing configuration when it is already set. |
| The model route | The prepaid token plan is preferred over the metered provider, because it is already paid for. |
| The components | Each group can be turned off. The defaults are the ones that make a machine ready for work. |

**What it never does**

- It never asks for a secret that it would then put on a command line. The
  key is read without echo and written to the secrets file with restrictive
  permissions; it is never exported into the environment of the run.
- It never asks for a subscription that is not renewed. The routes it offers
  come from the provider registry, so a provider that is not configured on
  this machine is not offered.
- It never changes anything before the plan has been shown and confirmed.

**What it leaves behind**

The answers are written to the setup configuration, so the next run starts
from the same decisions instead of asking again.

### Running It Again

The installer is safe to run again, and it is safe to run again *after* you
have changed the machine.

A step that finished once is skipped - but only when the thing it installed
is still there. The installer checks for that before it skips anything, so
if you removed a tool, the second run puts it back. If you changed a
configuration, the second run leaves it alone unless it is supposed to own
that file.

The check is about the presence of the software, never about whether a
service is currently running. A machine whose database container is stopped
is a machine with the database installed, and re-installing it because the
container is down would be its own kind of wrong.

To see what a second run would do without doing it:

```bash
bash setup.sh --dry-run
```

### Behind a Corporate Proxy

A corporate machine usually reaches the internet through a proxy. The
installer reads the proxy from the environment and tells it to every tool
that has its own setting for it - npm, cargo, go, pip, bun and the rest.

Set these before you run it:

| Variable | What it is |
|----------|------------|
| `HTTPS_PROXY` | The proxy address. |
| `NO_PROXY` | The hosts that are reached without it. |
| `CURL_CA_BUNDLE` | The certificate the proxy presents, if the company issues its own. |

The proxy address is never printed: a proxy URL often carries a password,
and a report that prints it puts the password into the terminal scrollback
and into every log the report reaches. The host is printed instead.

A certificate bundle that does not exist is ignored, and the system trust
store is used instead - an unusable bundle would make every tool fail in a
way that looks like a network problem rather than a configuration one.

The settings are applied before anything is downloaded, because a tool that
does not know about the proxy fails with "certificate verify failed" or
"network timeout", and neither says anything about the proxy.

To check that the registries are reachable:

```bash
python3 -c "import sys; sys.path.insert(0, 'src/lib'); \
  exec(open('src/lib/00i-corporate-proxy.sh').read()); _corporate_proxy_check()"
```

## :fontawesome-solid-key: API Keys

Provide API keys to enable full AI functionality. All keys are optional — the script works without them, but MCP servers and providers that require keys will be disabled.

### Quick Start with Keys

```bash
bash setup.sh --full \
  --deepseek-key "sk-..." \
  --github-token "ghp_..." \
  --gitlab-token "glpat-..." \
  --google-maps-key "..."
```

### All Available Key Options

| Flag | Service | Required For | Free Tier |
|------|---------|-------------|-----------|
| `-k, --api-key` | OpenCode Go | OpenCode provider | — |
| `--deepseek-key` | DeepSeek | DeepSeek provider | :white_check_mark: [platform.deepseek.com](https://platform.deepseek.com) |
| `--xai-key` | xAI Grok | xAI/Grok provider | — |
| `--mimo-key` | Xiaomi MiMo | MiMo provider | — |
| `--minimax-key` | MiniMax M3 | MiniMax provider | — |
| `--github-token` | GitHub (classic token) | GitHub MCP server, `gh` CLI | :white_check_mark: Free, no scopes needed |
| `--gitlab-token` | GitLab | GitLab MCP server | :white_check_mark: `read_api` scope |
| `--google-maps-key` | Google Maps | Google Maps MCP server | :white_check_mark: Free tier available |

### Additional Environment Variables

For providers not available as CLI flags, set environment variables before running:

```bash
export OPENAI_API_KEY="sk-..."        # OpenAI
export ANTHROPIC_API_KEY="sk-..."     # Anthropic Claude
export GOOGLE_API_KEY="..."           # Google Gemini
export GROQ_API_KEY="gsk_..."         # Groq
export TOGETHER_API_KEY="..."         # Together AI
export FIREWORKS_API_KEY="..."        # Fireworks
export MISTRAL_API_KEY="..."          # Mistral
export COHERE_API_KEY="..."           # Cohere
export PERPLEXITY_API_KEY="..."       # Perplexity

bash setup.sh --full
```

All keys are stored securely in `~/.config/opencode/secrets.env` with `chmod 600` (owner-only read/write).

## :fontawesome-brands-windows: WSL2-Specific Setup

Windows users on WSL2 get automatic optimizations:

### What the Script Configures

| Setting | Value | Purpose |
|---------|-------|---------|
| DNS servers | `8.8.8.8`, `1.1.1.1` | Fixes WSL2 DNS resolution issues |
| Memory limit | 50% of host RAM | Prevents WSL2 from consuming all available memory |
| Networking mode | Mirrored (Windows 11) | Better network compatibility |
| Chrome | `--no-sandbox` flag | Required for Chrome in WSL2 |
| `.wslconfig` | Generated in `%USERPROFILE%` | Persistent WSL2 settings |

### Manual WSL2 Pre-flight

Before running setup.sh on WSL2:

```powershell
# In PowerShell (Admin) — ensure WSL2 is default
wsl --set-default-version 2

# Optional: adjust WSL2 resources
# Edit %USERPROFILE%\.wslconfig:
[wsl2]
memory=8GB
processors=4
localhostForwarding=true
networkingMode=mirrored
```

### Using Chrome in WSL2

Chrome is installed with WSL2 compatibility. Use the `chrome-open` wrapper:

```bash
chrome-open                     # Launch Chrome
chrome-open https://github.com  # Open specific URL
```

### WSL2 File Performance

- :fontawesome-solid-check: Work in `~/projects/` (Linux filesystem) — not `/mnt/c/`
- :fontawesome-solid-xmark: Avoid cross-filesystem operations (10-100x slower)
- The installer sets `~/projects` as the default project directory

## :fontawesome-solid-eye: What Happens During Install

The script runs through these stages:

```mermaid
flowchart LR
    A[System Check] --> B[System Packages]
    B --> C[Docker]
    C --> D[Chrome]
    D --> E[ZSH]
    E --> F["Languages (8)"]
    F --> G[OpenCode CLI]
    G --> H["MCP + LSP (24+12)"]
    H --> I[ChromaDB]
    I --> J[LLM Tools]
    J --> K[Project Setup]
    K --> L[Finalize]
    L --> M[Done]
```

### Stage Details

| # | Stage | What it does | ~Time |
|---|-------|-------------|-------|
| 1 | **System Check** | Detects OS, package manager, architecture | 1s |
| 2 | **System Packages** | Installs build tools, curl, git, etc. | 3m |
| 3 | **Docker** | Docker Engine installation | 2m |
| 4 | **Chrome** | Google Chrome + ChromeDriver | 1m |
| 5 | **ZSH** | Zsh + Oh My Zsh + P10k + plugins | 2m |
| 6 | **Languages** | Java, Node, Python, Go, Rust, .NET, Zig | 10m |
| 7 | **OpenCode CLI** | OpenCode + Bun runtime | 1m |
| 8 | **MCP + LSP** | MCP servers + LSP servers | 5m |
| 9 | **ChromaDB** | Vector database + Muninn memory | 1m |
| 10 | **LLM Tools** | Ollama, vLLM, SGLang, Open WebUI | 5m |
| 11 | **Project Setup** | AGENTS.md, project structure | 1s |
| 12 | **Finalize** | PATH, git config, verification | 1m |

## :fontawesome-solid-check: Post-Install Verification

### Verify Everything Works

```bash
# Full diagnostics across all sections
dev health

# Compare installed versions against latest releases
dev version-check

# List all installed components
dev list
```

### What Health Check Covers

| Section | Checks | Examples |
|---------|--------|----------|
| Core CLI | OpenCode, dev CLI, setup.sh | Binary in PATH, version check |
| MCP Servers | All configured MCP servers | Server binaries, config, cold-start |
| LSP Servers | Language server configurations | Binaries installed, PATH valid |
| Services | Docker, PostgreSQL, Qdrant, Redis | Service status, ports |
| Config | opencode.json, AGENTS.md, .zshrc | JSON valid, permissions correct |
| Multimodal & ONNX | Multimedia + ONNX support | Tools installed, paths checked |
| Interaction Modes | CLI modes, interactive/fix/dry-run | Mode flags functional |
| Systemd Services | Ollama, Open WebUI, ChromaDB | Services enabled, running |
| Web Search (SearXNG) | Self-hosted search engine | Service status, proxy config |
| Memory Chain | MemoryLayer, Muninn | Memory services operational |
| MCP Binaries | ~/.bun/bin/ entries | Binaries present, executable |

### First Steps After Install

1. **Restart your shell** or run `source ~/.zshrc`
2. **Set up Git** (if not already):
   ```bash
   git config --global user.name "Your Name"
   git config --global user.email "you@example.com"
   ```
3. **Test AI code generation**:
   ```bash
   opencode "Create a simple Go web server with /health and /users endpoints"
   ```
4. **Explore MCP servers** — they're already configured in `opencode.json`:
   ```bash
   cat ~/opencode_initializer/opencode.json | python3 -m json.tool | head -80
   ```
5. **Start GPU services** (if you have a GPU):
   ```bash
   systemctl --user start ollama
   ollama pull llama3.2    # Pull a 2GB model
   ollama run llama3.2 "Hello, what can you do?"
   ```
6. **Open the Web UI**:
   ```bash
   systemctl --user start open-webui
   # Visit http://localhost:3000
   ```

### The `dev` CLI

After installation, a handy `dev` CLI tool is available:

```bash
dev health          # Full diagnostics
dev version-check   # Compare installed vs latest versions
dev update          # Update all tools
dev list            # List installed components
dev install docker  # Install a new component
dev remove java     # Remove a component
dev config          # Edit setup config
dev autoupdate      # Run full system update (topgrade)
dev self-update     # Update setup.sh itself from GitHub
dev infra           # Manage infrastructure services (start/stop/status)
dev plugins         # Manage OpenCode plugins (install/remove/list)
dev observability   # Grafana + Prometheus monitoring
dev gui             # Web management interface
dev isolated        # Isolated Circuit Mode (on/off/status)
dev models          # Model recommendations and management
dev backup          # Config backup/restore
```

## :fontawesome-solid-play: Common First-Run Scenarios

### Scenario 1: Fresh Ubuntu/WSL2 — Everything In

```bash
curl -fsSL https://raw.githubusercontent.com/AlexanderNarbaev/opencode_initializer/main/setup.sh | bash
# Wait 15-20 minutes
# Restart your terminal or source ~/.zshrc
dev health
opencode "What can you help me with?"
```

### Scenario 2: Adding OpenCode to an Existing Machine

```bash
git clone https://github.com/AlexanderNarbaev/opencode_initializer.git ~/opencode_initializer
cd ~/opencode_initializer
bash setup.sh --interactive
# Select: OpenCode CLI, MCP + LSP, ZSH
# Deselect: languages you already have
```

### Scenario 3: CI/CD Pipeline

```bash
# In GitHub Actions workflow:
- name: Setup OpenCode CI
  run: |
    curl -fsSL https://raw.githubusercontent.com/AlexanderNarbaev/opencode_initializer/main/setup.sh | bash -s -- --ci
```

CI mode installs only: OpenCode CLI + Bun + essential MCPs (filesystem, context7). No Docker, no ZSH, no GUI tools.

### Scenario 4: Team Member Onboarding

```bash
# Send this one-liner to new team members:
bash setup.sh --full \
  --deepseek-key "sk-team-key" \
  --github-token "ghp_team-github-token" \
  --gitlab-token "glpat-team-gitlab-token"
```

See the [Team Setup Guide](../guides/team-setup.md) for detailed team onboarding.

### Scenario 5: ML/AI Developer with GPU

```bash
bash setup.sh --full
# GPU auto-detected: NVIDIA → Ollama with CUDA
# Check GPU is working:
nvidia-smi
ollama run llama3.2 "What GPU are you using?"
```

## :fontawesome-solid-triangle-exclamation: Common First-Time Issues

### "Permission denied" on curl|bash

Make sure you're not running as root. The script uses `sudo` internally where needed.

### WSL2: DNS not resolving

The script adds Google DNS (8.8.8.8, 1.1.1.1) automatically. If still broken:

```bash
sudo sh -c 'echo "nameserver 8.8.8.8" > /etc/resolv.conf'
```

If the issue persists after restart:

```powershell
# In PowerShell (Admin):
wsl --shutdown
```

### "Package not found" on non-Ubuntu systems

The script auto-detects your package manager. If it fails, install the equivalent packages manually and re-run.

### Chrome won't start in WSL2

Chrome is configured with `--no-sandbox` for WSL2. Use the `chrome-open` launcher:

```bash
chrome-open
```

### MCP servers not starting

MCP servers use absolute paths to `~/.bun/bin/`. If you see "command not found":

```bash
# Reinstall Bun and MCP servers
curl -fsSL https://bun.sh/install | bash
bash setup.sh --reinit
```

### Low disk space during install

Skip heavy components:

```bash
bash setup.sh --interactive
# Deselect: Docker, Chrome, vLLM, RAG, Open WebUI, Ollama
```

## :fontawesome-solid-arrow-right: Next Steps

- [User Guide](../user-guide/index.md) — day-to-day usage
- [Advanced Guide](../advanced/index.md) — customization and WSL2 tuning
- [Architecture](../architecture/index.md) — understand how it works
- [Reference](../reference/index.md) — CLI and config reference
- [FAQ](../faq/index.md) — common questions and answers
- [Comparison](../comparison.md) — how OpenCode Initializer compares to alternatives
