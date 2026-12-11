# User Guide

Day-to-day usage of your OpenCode Initializer-powered development environment.

## Daily Workflow

```mermaid
flowchart LR
    A[Open Terminal] --> B[Check Health]
    B --> C[Write Code]
    C --> D[AI Assist]
    D --> E[Test & Deploy]
    E --> F[Weekly Update]
```

## The `dev` CLI

Your main management tool after installation. Available as `~/opencode_initializer/dev.sh`.

### Health Check

Run this first thing to verify your environment:

```bash
dev health
```

Output covers the diagnostic sections:
1. **Core CLI** — OpenCode, dev CLI, setup.sh
2. **MCP Servers** — All configured MCP servers
3. **LSP Servers** — Language server configurations
4. **Services** — Docker, PostgreSQL, Qdrant, Redis
5. **Config** — opencode.json, AGENTS.md, .zshrc
6. **Multimodal & ONNX** — Multimedia + ONNX support
7. **Interaction Modes** — CLI modes
8. **Systemd Services** — Ollama, Open WebUI, ChromaDB
9. **Web Search (SearXNG)** — Self-hosted search engine
10. **Memory Chain** — MemoryLayer, Muninn
11. **MCP Binaries** — ~/.bun/bin/ entries

### Version Check

```bash
dev version-check
```

Compares installed versions against latest from:
- GitHub Releases (Go, Zig, Bun)
- API endpoints (Node, Python)
- Package registries (Rust, .NET)

### Update Tools

```bash
# Update dev tools only
dev update

# Full system update (all packages)
dev autoupdate
```

### Infrastructure Management

```bash
dev infra start     # Start all infra services
dev infra stop      # Stop all infra services
dev infra status    # Check service status
```

### Plugin Management

```bash
dev plugins list    # List installed plugins
dev plugins install # Install new plugin
dev plugins remove  # Remove plugin
```

### Observability

```bash
dev observability   # Open Grafana dashboards
```

### Web GUI

```bash
dev gui             # Start web management interface (port 4200)
```

### Isolated Circuit Mode

```bash
dev isolated on     # Enable air-gapped LLM mode
dev isolated off    # Disable, use cloud providers
dev isolated status # Check current state
```

### Model Management

```bash
dev models coding   # Recommend models for coding tasks
dev models install <model>  # Download local Ollama model
```

### Config Backup

```bash
dev backup create   # Create config backup
dev backup list     # List available backups
dev backup restore  # Restore from backup
```

### Undoing the Installation

```bash
dev uninstall preview       # What the installer changed
dev uninstall run --dry-run # Every change, listed but not made
dev uninstall run           # Undo it
```

The installer writes down every file it created, every package it installed
and every file it modified. The removal command works from that list rather
than from guesses, so it removes what the installer put there and leaves
everything else alone.

A file that was already on the machine before the install is backed up
before it is edited, and the removal puts it back the way it was. A file
that was created after the install is not in the list and is not touched.

### Checking the Secrets

```bash
python3 scripts/mcp-secret-scan.py              # which secret reaches which server
python3 scripts/mcp-secret-scan.py --json       # the same, for a program
dev doctor                                       # the same, as part of the check
```

A secret that is passed on a command line is visible to every other process
on the machine, in the shell history, and in every CI log the command
reaches. People find their own keys in screenshots they posted to ask for
help.

The scanner reads the generated configuration and reports which MCP server
receives which secret, and whether a secret is exposed where the process list
can read it. A secret that is passed by reference - the environment holds
the value, the configuration names it - is reported as information, because
that is the right shape and the reader wants to know which secret reaches
which server.

The scanner never prints the secret it found. A report that moved the
secret from one place to another would have made things worse.

### Fixing What Is Broken

```bash
bash setup.sh --health-fix   # the diagnostics, plus the repairs
dev doctor --fix             # the same, from the dev CLI
```

A diagnostic that only reports leaves the reader with the problem and none
of the solution. The repairs are the ones that are safe and reversible:

- a directory the installer creates is created again
- a file with the wrong permissions is corrected - the secrets file has to
  be readable by its owner and by nobody else
- a link that points nowhere is removed, because it stands in the path of
  every command that goes through it
- a generated file is produced again from the source it comes from
- the shell profile is taught to load the secrets, if it does not

The repair says what it did, and it says what it did not do. Software that
is missing is **not** installed: the installer knows the order the pieces
have to go in, and a repair that downloaded a toolchain would be an install
with extra steps. For that, run:

```bash
bash setup.sh --update
```

### The Budget

```bash
dev cost status        # what has been spent, and whether the next call may happen
dev cost check         # the same, as an exit code: allowed, or not
python3 scripts/ai-usage.py   # the full report, per provider and model
```

A budget that is only reported is not a limit - it is a measurement of a
thing that already happened. The limit is checked **before** the call that
would spend the money, and the work stops when it is reached.

A prepaid route is never stopped: the money is already spent, and stopping
the work would cost more than it saves. A provider with no budget set is
never stopped either.

When the budget is reached, the call is not made and the reason is stated.
Raise the budget in `src/data/routing.json`, or use the prepaid route.

### Following What the Agent Did

```bash
dev trace list              # the recent sessions, with the model and the cost
dev trace session <id>      # one session in full: what it did, and how it went
dev trace cost              # the spend per route
```

The agent is not a black box. The machine records two halves of the story
in two places - the token tracker writes every call, the governance plugin
writes every tool - and this joins them by the session they belong to.

What you get is the session as a story: which agent ran, on which model,
through which provider, what it called, what came back, what was refused
and why, and what it cost.

A refusal is the most interesting line in the trace, so it is reported
with its reason.

The report writes nothing. It reads the records that are already there.

### The Independent Verifier

Not every agent writes code. One of them only checks it.

The reason is that a review is not independent when the same agent that
made the change also explains it: the explanation comes from the same
reasoning that made the mistake. A verifier that sees only the result and
the contract has to check the result against the contract, and it cannot
argue its way out of it.

So the verifier reads and runs tests. It does not write. If it could
write, it would fix the problem instead of reporting it - and the report
is the thing that is wanted.

Ask for it by name in a task, and it reports what is wrong with
file:line references. If the result is correct, it says so plainly: a
review that always finds a problem is as useless as no review at all.

### Which Local Model Fits

```bash
dev models fit              # what is installed, what fits, and what to use
dev models fit --json       # the same, for a machine
```

A local model that is too large for the card does not run: it swaps to
disk, and a model that is swapping to disk stops being able to call a
tool. A local model that is too small is fast and useless for the same
reason.

Both halves of that used to be decided without looking at the machine. The
documentation listed sizes; the machine had a card; nobody compared them.

So the tool looks at the card - how much memory it has and how much is
free right now - and at each model - how many parameters it has and the
quantisation it is stored in - and says which ones fit with room to
spare.

The recommendation is the largest model that fits with headroom, because a
model that exactly fills the card starts swapping under load.

Nothing is pulled without being asked for.

### On a Machine That Has Never Seen This

```bash
bash tests/container/test_clean_install.sh
```

Every project of this kind is tested on the machine of the person who
wrote it, where the toolchains are already there, the caches are warm and
the shell has the right things in it. A machine that has never seen the
installer is the only honest test of it.

So the check runs in a container that starts from nothing: no toolchains,
no caches, no configuration, no PATH entries. The installer runs, and
then the result is inspected - not "the script exited 0", but "the
environment it promised is there": the tools are there, the generated
configuration is valid and in the shape OpenCode reads, and a second run
changes nothing.

This is how a blocking defect was found: the configuration is generated by
a Python program, and on a machine without Python the run died with
"command not found" in the middle of the generation, with the machine half
set up and no explanation of why. The installer now makes sure Python is
there before it needs it, and says what to do when it cannot be installed.

The check needs Docker. Without it, the check says so rather than failing.

### Choosing by What a Model Can Do

```bash
dev models capable coding       # which route can actually do this
dev models capable --list       # the tasks there are
python3 scripts/capability-router.py --measure   # what this machine has measured
```

A route used to be chosen by the name of the task, and the name of the task
says nothing about whether the model behind it can do the thing. "Coding"
went to a model that was not measured at all.

The machine already knows the answer and was not asked. The token tracker
records every call; the governance plugin records every tool call. Joined
by the session, they say how many tool calls a model actually makes per
model call - and that is the number that decides whether a model is
agentic, whatever its price list says.

So the router turns a task into requirements, looks at the measured
capability of every route, and picks one that satisfies them. A route
whose capability was never measured is not chosen over one that was, and a
number taken from a handful of sessions is recorded as unknown rather
than as a conclusion.

A route has to satisfy what the task needs. A route that satisfies most of
it is not "mostly right" - it is the wrong route.

Among the routes that work, the prepaid one wins: the marginal cost of an
agentic loop is what the budget is spent on.

The router says what else it considered and why each of those lost.

### The Machine Without a Network

```bash
dev bundle create      # on a machine that has a network
# carry the bundle to the machine that has none
bash setup.sh --airgap
```

A bundle carries everything the installer needs: the code, a Python, a
Node and an OpenCode. Each of them is verified against the checksum
that the release published before it is put into the bundle, so the
copy that arrives on the other machine is the copy that was published.

The installation on a machine without a network is the same
installation. The difference is where the programs come from: the
bundle instead of the package manager and the internet. The checks at
the end of the run say "not applicable here" for the things that a
machine without a network cannot have - the search engine, the
database that was never installed because there was nowhere to install
it from - instead of counting them as missing.

The headless mode is a flag and not a mode, so it can be combined with
the others: a machine without a network is headless too.

### The Cockpit

```bash
dev cockpit        # the terminal dashboard
```

Eight tabs over the machine: the services, the plugins, the accelerator,
the sessions, the tasks, the logs, the infrastructure and the metrics.

The tabs read the machine, and two of them were reading the wrong place.
The sessions were read from a directory that this version of OpenCode
does not write, so the tab said "no sessions" on a machine with a
hundred of them. The plugins were read from a file the current version
does not write either, so the tab said "no plugins" on a machine with
twenty-two of them configured. Both now read what is really there: the
sessions from the token tracker - the same source `dev trace` reads - and
the plugins from the registry of the project, with the channel each one
belongs to.

The accelerator tab lists the volumes that are in use and counts the ones
that are not, with how much they take and how to reclaim them. A machine
that has been running for a while accumulates a great many of those, and
listing them one by one says nothing.

The log tab reads the log of OpenCode itself, not only the journal of
the services: the journal holds what the services wrote, and the file
holds the record of what the agent did.

### The Panel

```bash
dev gui start   # the web panel on port 4200
```

The panel shows the machine: the providers and whether they answer, the
models that are installed, the MCP servers and the language servers that
are really there, the infrastructure and its state, the metrics, and the
backups.

Three of its panels answer the questions that used to need a command and
a reading of the output:

- **The budget** - what has been spent against the limit, and whether
  the next call may happen. A budget that is only reported is not a
  limit; the panel shows the limit next to the spending, so the question
  is answered before the money is spent.
- **What the agent did** - the recent sessions with the model and the
  cost of each. The complaint this answers is "the agent is a black
  box"; the panel shows it from the same place everything else is shown.
- **What each route can do** - the measured capability of every route,
  with the sample the measurement came from. A number taken from two
  sessions is not a measurement, and the panel says so rather than
  showing the number as if it meant something.

## Working with AI

### Basic Code Generation

```bash
opencode "Create a Python Flask API with /health and /users endpoints"
```

### Code Review

```bash
opencode "Review the file src/main.go for security issues"
```

### Project Understanding

OpenCode reads your `AGENTS.md` and `opencode.json` for context:

```bash
opencode "Explain the architecture of this project"
```

## Managing Projects

### Create a New Project

```bash
bash setup.sh --new ~/my-new-project
```

This creates:
```
~/my-new-project/
├── AGENTS.md         # AI agent instructions
├── opencode.json     # AI config
├── docker-compose.yml
├── .gitignore
└── agents/           # Custom AI subagents
```

### Existing Project Integration

Just add an `AGENTS.md` to any project directory. OpenCode will pick it up automatically.

## MCP Servers

### List Active MCP Servers

```bash
cat ~/opencode_initializer/opencode.json | grep -A 3 '"mcp"'
```

### Add a Custom MCP Server

Edit `opencode.json` and add:

```json
{
  "mcp": {
    "my-server": {
      "type": "local",
      "command": ["node", "/path/to/server.js"]
    }
  }
}
```

### Troubleshoot MCP

```bash
# Check if Bun is installed
which bun

# Check MCP npm cache
ls ~/.cache/opencode-setup/mcp-cache/

# Reinstall MCP servers
bash setup.sh --reinit
```

## Docker

```bash
# Start Docker (if not auto-started)
sudo systemctl start docker

# Run a container
docker run hello-world

# Check Docker in health report
dev health
```

## Chrome (WSL2)

```bash
# Launch Chrome
chrome-open

# Launch with specific URL
chrome-open https://github.com
```

## LLM / GPU

### Check GPU

```bash
nvidia-smi
```

### Manage Ollama

```bash
# Start Ollama
systemctl --user start ollama

# List installed models
ollama list

# Pull a model
ollama pull llama3.2

# Test
ollama run llama3.2 "Hello!"
```

### Open WebUI

Access at `http://localhost:3000` after starting:

```bash
# Start Open WebUI (requires Ollama running)
systemctl --user start open-webui
```

## Logs

All installation output is logged:

```bash
ls -lt ~/.cache/opencode-setup/setup-*.log | head -1
```

View the latest log:

```bash
tail -100 ~/.cache/opencode-setup/setup-*.log
```

## Tips & Tricks

### Aliases

The installer adds useful aliases to your `.zshrc`:

```bash
alias dev='~/opencode_initializer/dev.sh'
alias chrome-open='google-chrome-stable --no-sandbox'
```

### Keyboard Shortcuts (ZSH with plugins)

| Shortcut | Action |
|----------|--------|
| `Ctrl+T` | Fuzzy file search (fzf) |
| `Ctrl+R` | Fuzzy history search |
| `Alt+C` | Fuzzy directory jump |
| `Tab` | Smart autocomplete (zsh-autosuggestions) |

### Performance Tips

1. **Close unused containers**: `docker system prune`
2. **Limit Ollama models**: Only pull what you use
3. **Clean npm cache**: `npm cache clean --force`
4. **Check disk**: `dev health` includes disk usage

### Backup Your Config

```bash
# Backup entire config
tar -czf opencode-backup-$(date +%Y%m%d).tar.gz \
  ~/.config/opencode-setup/ \
  ~/.config/opencode/ \
  ~/opencode_initializer/opencode.json
```

---

**See also:**
- [MCP, LSP & Plugins Reference](../reference/mcp-lsp-plugins.md) — full catalogue of all servers
- [Advanced Guide](../advanced/index.md) — WSL2, GPU, customization
- [FAQ](../faq/index.md) — common issues and solutions
- [Architecture](../architecture/index.md) — C4 diagrams and module reference
