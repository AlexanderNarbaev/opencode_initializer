# AGENTS.md — opencode_initializer

> **Operating Model:** Multi-Agent Continuous Development Framework v3.0 ([ADR](./docs/architecture/adr/multi-agent-framework-v3.md))
> **Current Wave:** [current_wave.md](./current_wave.md) | **Checkpoint:** [session_checkpoint.json](./session_checkpoint.json)

## What This Project Is

**OpenCode Initializer** — a one-command, AI-native bootstrap for development machines (WSL2/Linux primary, macOS best-effort). It installs and configures the language toolchains, Docker infrastructure, MCP servers, LSP servers, OpenCode plugins and LLM providers, then wires them into a governed, auditable agent harness. Deployment profiles: `personal`, `corporate`, `air-gapped`, `hybrid`.

The codebase is overwhelmingly **Bash** (orchestrator + numbered modules), with small amounts of **Go** (Cockpit TUI, `src/cockpit/`), **JavaScript** (Web GUI, `src/gui/`), and **Python** (utility scripts in `scripts/`). There is no traditional build: "build" means syntax checks + tests; the only compiled artifact is the GUI binary (`bun build --compile`).

Current status: **v17.0.0** (canonical version — README, CHANGELOG, `package.json`, `SCRIPT_VERSION`, `.version`, `pyproject.toml`, `apm.yml`, `src/cli.sh` aligned; enforced by `scripts/check-version-consistency.sh`). Recent work: OpenCode **v2.4.4** migration (config shape `mcp`/`plugin`, V2-compatible plugin set), reproducible agentic stack installer (`scripts/install-agentic-stack.sh`), per-project config unification under `~/Projects`, docs-parity gate repair.

## Язык общения

Всё общение строго на русском языке. Код и комментарии — на английском. Documentation exists in both English and Russian (suffix i18n: `docs/*.en.md` / `docs/*.ru.md`, plus `README.md` / `README.ru.md`).

## Repository Layout

```
opencode_initializer/
├── setup.sh            ← orchestrator: parses CLI, sources modules, dispatches modes
├── dev.sh              ← post-install CLI (`dev install|health|update|infra|models|bundle|backup|...`)
├── opencode.json       ← generated OpenCode config template (providers, MCP registry)
├── package.json        ← only builds the GUI binary; dep: @opencode-ai/plugin
├── requirements.txt    ← MkDocs docs-site dependencies only (not runtime)
├── mkdocs.yml          ← docs site config (material + i18n, EN/RU)
├── .env.example        ← API-key template (never commit real .env)
├── src/
│   ├── lib/            ← numbered shell modules (00–61, 99) + helpers/version-check/pre-session-check
│   ├── modes/          ← mode scripts (ci, fix-zshrc, health, interactive, new, upgrade); other modes live inline in setup.sh
│   ├── cockpit/        ← Cockpit TUI daemon (Go module, main.go)
│   ├── gui/            ← Web GUI on port 4200 (server.js + index.html)
│   ├── data/           ← SSOT registries: providers.json, mcp-profiles.json, routing.json
│   ├── grafana/        ← dashboards + provisioning
│   └── systemd/        ← opencode-metrics.service unit
├── scripts/            ← utilities: har (meta-harness CLI), ai-router.sh, embed-proxy.py, pii-guard.py,
│                         provider-check.sh, oc-{json,rpc,sdk,tui,metrics}, sync-{agents,providers,projects}, update-platform-manifest.sh, deploy-pages.sh
├── tests/              ← run_tests.sh + test_lib.sh + test_sandbox.sh; unit/ (122 files), integration/ (11), e2e/ (6)
├── migrations/         ← timestamped, idempotent migration scripts
├── upstream/           ← git submodules: opencode, mcp-servers, searxng, superpowers, skill-conductor
├── docs/               ← MkDocs source (EN + RU), plans/, research/, architecture/adr/
└── wal/                ← state.yaml — write-ahead log state
```

## Build / Test / Lint Commands

```bash
# Syntax check everything (the primary gate)
bash -n setup.sh dev.sh
for f in src/lib/*.sh src/modes/*.sh scripts/*.sh migrations/*.sh; do bash -n "$f"; done
for f in scripts/*.py; do python3 -m py_compile "$f"; done
gofmt -l src/cockpit/*.go   # must output nothing

# Full test suite (syntax + unit + integration + e2e, one pass/fail line per file)
bash tests/run_tests.sh

# ShellCheck (CI runs it at severity=error)
shellcheck -S error setup.sh dev.sh src/lib/*.sh src/modes/*.sh

# GUI build (the only build artifact)
bun build src/gui/server.js --compile --outfile dist/opencode-gui   # or: npm run build
node --check src/gui/server.js                                       # or: npm run check

# Go cockpit
cd src/cockpit && go vet ./... && go test ./... -count=1

# Docs site
pip install -r requirements.txt   # in a venv
mkdocs serve                      # local preview; CI deploys to GitHub Pages via docs.yml

# Diagnostics / self-repair
bash setup.sh --health            # read-only diagnostics
bash setup.sh --fix-config        # regenerate opencode.json
bash setup.sh --fix-zshrc         # repair shell config
bash setup.sh --dry-run           # preview full bootstrap, no changes
```

## Runtime Architecture

### Orchestrator flow (`setup.sh`)

1. Resolves `SCRIPT_DIR` (supports local checkout, `~/setup.sh` symlink, and `curl | bash` — in the latter case it clones the repo to `~/.cache/opencode-setup/repo` and re-execs).
2. Sources `src/lib/helpers.sh` then `src/lib/00-core.sh`, tees all output to a timestamped log under `~/.cache/opencode-setup/`.
3. Parses CLI flags: modes (`--full --reinit --new --health --update --upgrade --interactive --ci --fix-config --fix-zshrc --dry-run --airgap`), ~20 `--*-key` provider keys, infra toggles (`--with-postgres|--with-qdrant|--with-redis|--with-kafka|--with-neo4j|--with-minio|--with-observability|--with-all-infra`), and skip flags.
4. Early-exit modes (`health`, `ci`, `fix-zshrc`, `fix-config`, `upgrade`, `interactive`, `new`) `source` their file from `src/modes/` (or run inline for `fix-config`).
5. Sudo is authenticated up front: passwordless → `SUDO_PASS` env → interactive TTY prompt with 30 s timeout (`-s/--sudo-pass` is deprecated).
6. Network preflight: WSL2 DNS fix (8.8.8.8/1.1.1.1), WSL2 proxy auto-detection from the Windows registry, per-service reachability checks with apt fallbacks.
7. Executes 71 `_run_step` calls (37 unconditional, the rest behind flags/tiers) via `_run_step <key> <name> <module>`, which honors the progress file (completed steps are skipped on re-run), supports `--dry-run`, continues past failures, and writes a WAL checkpoint per step. Independent optional modules (RAG, WebUI, mise, just, SearXNG) run in parallel when `PARALLEL_INSTALL=true`.
8. Modules `41–51` are **sourced with existence guards but not executed by the orchestrator** — they provide functions (`_offline_bundle_run`, governance/audit/PII helpers) consumed by `dev.sh`, other modules, and `scripts/pii-guard.py`. `--airgap` triggers `_offline_bundle_run` when available.

### Module conventions (`src/lib/NN-name.sh`)

- Every module starts with `#!/usr/bin/env bash`, a one-line description comment, and `set -euo pipefail`.
- The body is gated on mode: `if ([ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "update" ]) && _gate "..."; then ... _step_done step_x; fi`.
- All HTTP goes through `_curl()` (5 retries, exponential backoff, 24 h cache); all npm through `_npm_install()` (npm pack → bun fallback); all privileged ops through `_sudo()`. Downloads are verified via `_download_verify()` (SHA-256) instead of `curl | sh`.
- Long-running mutations are idempotent and record completion via `_step_done` in `~/.cache/opencode-setup/progress`.

### Numbered module map (as of v3.x)

| Range | Responsibility |
|-------|----------------|
| `00-core.sh` | Version, bash/OS/arch detection, package-manager abstraction (apt/dnf/pacman/apk/zypper/brew), mirrors, progress, ISOLATED_CIRCUIT |
| `helpers.sh` | Logging, spinners, `_curl`, `_retry`, `_npm_install`, `_sudo`, `_safe_rm`, `_wal_locked_append`, `_trap_cleanup` |
| `01–10` | System packages, Linux platform detect, Docker, Chrome+chromedriver, ZSH/OMZ/P10k, Java 25, Node 24, Python 3.14+uv, Go 1.26, Rust, .NET 10 |
| `11–19` | OpenCode CLI + Bun, MCP/LSP/plugins, ChromaDB, Shokunin/Superpowers, Trivy/Qodana, Ollama/vLLM/SGLang, project scaffold, opencode.json generation, finalize/verify |
| `20–29` | Auto-update (topgrade + systemd timer), RAG, Open WebUI service, just, SearXNG, provider registry, chezmoi dotfiles, Devbox, mise |
| `30–36` | Infra (PostgreSQL/Qdrant/Redis/Prometheus/Grafana/MemoryLayer), Cockpit TUI, Isolated Circuit, unified service layer, observability stack, Web GUI, model router |
| `37–40` | WAL, IDE AI plugins, best-practices skills (note: there is **no** `39-shell.sh`; numbering skips it) |
| `41–51` | Constitution/spec generator, lifecycle hooks, model governance, audit trail (hash-chained WAL), PII guard, offline bundle, Lynis, auditd, DeepSeek Harness (`dsh`), Sandcastle, OpenCode Desktop — **sourced, not step-executed** (see above) |
| `52–60` | Context-aware MCP/LSP selector, auto-triggering skills, task distribution, context/token bundle, GRACE semantic contracts, context guard (compression), provider auto-discovery, local memory, prompt caching (`60-caching.sh`) |
| `99-upstream-sync.sh` | Sync providers/MCP/LSP/plugins from the `upstream/` git submodules |
| `version-check.sh`, `pre-session-check.sh` | Helpers consumed by `dev version-check` and `dev doctor` |
| `62–119` | **Deleted 2026-10-26** — ecosystem/skill/agent/harness/PLA/RAG/perf/cloud/marketplace families that no entrypoint could reach. Recover any file via `src/data/removed-modules.json` (name -> last commit) and `git show <commit>:src/lib/experimental/<name>`. |
| `41–51` (second family) | `41-constitution`, `42-hooks`, `43-governance`, `44-audit`, `45-pii-guard`, `46-offline-bundle`, `47-lynis`, `48-auditd`, `49-deepseek-harness`, `50-sandcastle`, `51-opencode-desktop` are `source`d by `setup.sh` but never executed by a step. |

### OpenCode v2 agentic stack (2026-10-26)

The machine is configured for **OpenCode 2.4.4**. The canonical global config is
`src/data/opencode.global.template.json` (rendered to `~/.config/opencode/opencode.json`
by `scripts/install-agentic-stack.sh`). V2 rules that differ from V1:

- `mcp` is a flat map (`"<name>": {type, command, enabled}`); `mcp.servers` is NOT read.
- `plugin` is a flat array; plugins must export a default definition with `id` + `effect`/`setup`.
- The agents live under `agents` (plural). The singular `agent` is the deprecated spelling and
  is **ignored** — a configuration that used it carried no agents at all.
- The permissions of an agent live under `permissions`: a **list** of rules
  `{action, resource, effect}`. The older `permission` object (keyed by the kind of action) is
  **not read**; a configuration that used it carried no permissions, and the agent could do
  everything while the file looked complete.
- The permission lookup takes the **last** matching rule, not the first (found in the 2.4.4
  binary: `findLast`). So the general rules come first and the specific ones come last:
  `bash rm * → deny` sits **after** `bash * → ask`.
- The limit on which provider may be called is the `policies` list
  (`{action: "provider.use", resource, effect}`). `enabled_providers` is **not read** by 2.4 —
  a configuration that relied on it had no provider limit at all. The applied form is a deny on
  `*` with an explicit allow per configured provider.
- `scripts/check-doc-counts.sh` fails when a configuration uses the deprecated `agent`,
  `permission` or lacks `agents`, `permissions` or `policies`.
- Model-level `reasoning`/`temperature` and `watcher`/`tool_output` are rejected (normalized away).
- V2-compatible plugins (verified by actual load): `@tarquinen/opencode-dcp`, `opencode-token-tracker`,
  `opencode-auto-fallback`, `opencode-supermemory`, `opencode-swarm`, `opencode-goal-plugin`,
  `opencode-orchestrator`. V1-only (fail to load on V2): `opencode-codegraph`, `opencode-vibeguard`,
  `opencode-devcontainers`, `opencode-scheduler`, `opencode-background-agents`, `opencode-conductor`,
  `opencode-zellij-namer`, `opencode-websearch-cited`, `opencode-daytona`.
- `src/data/plugins.json` is the registry of the plugins and the single source of truth for the
  list: the channel of a plugin is the fact of its load (`v2` loads on this version, `v1` does
  not, `unknown` was not checked). The installer (`src/lib/12-mcp-lsp.sh`) installs the plugins of
  the channel `v2`, and the configuration (`src/lib/18-opencode-json.sh`) is built from the same
  registry. The list of the plugins is **not** carried over from the old configuration: that made
  the registry irrelevant and kept the V1-only plugins in the file, where each of them is an error
  in the log of the agent and nothing else.
- **A repository cannot load its own plugins.** OpenCode loads the plugins that a repository
  declares, without asking, and a plugin runs with the user's rights — so a repository that is only
  read is a repository that can run code. The global configuration denies every plugin and every
  MCP server by name (`plugin.use`/`mcp.use` with the resource `*`) and allows the curated ones
  after it. A denied plugin is not loaded, however it was configured, and the global
  configuration outranks the configuration of a project — so the denial cannot be lifted from the
  repository. `OPENCODE_DISABLE_PROJECT_CONFIG=1` does **not** stop it
  (anomalyco/opencode#49836), which is why the mechanism is a policy and not a flag.
- Working MCP set: `context7`, `sequential-thinking`, `memory`, `git`, `time`, `grep` (remote),
  `chrome-devtools`, `codegraph`, `postgres`, `qdrant` (the last three are backed by the local
  `deploy/agentic-stack` services). `filesystem`/`fetch`/`playwright` are disabled because builtin tools cover them
  (context economy); `github`/`brave-search`/`notion`/`sentry` are disabled pending credentials;
  `sqlite` is disabled (upstream Python server is incompatible with the current MCP SDK).
- Providers (cost-first, 2026-12-07): `enabled_providers` is **`minimax-coding-plan`,
  `deepseek`**. The **MiniMax coding plan is the active prepaid route**
  (default `minimax-coding-plan/MiniMax-M3.1-Flash`, reasoning/planning on `MiniMax-M3`).
  DeepSeek is pay-as-you-go with a **$10/month budget** and is only a fallback
  (`deepseek/deepseek-flash`). **Xiaomi MiMo and OpenCode Go are not configured on this
  machine** — the subscriptions are not renewed, so their keys are removed from every
  credential store and they are excluded from `enabled_providers`. Both stay in the
  provider catalog (`src/data/providers.json`), so renewing a subscription and adding
  the key restores the route. `opencode` and `minimax` (metered) stay denied via
  `policies`; `~/.config/opencode/logs/token-tracker/tokens.jsonl` records every
  call and `scripts/ai-usage.py` reports billable vs prepaid spend.
  Keys live in `~/.config/opencode/secrets.env` (chmod 600) and
  `~/.config/environment.d/90-opencode-secrets.conf` (chmod 600, so GUI-launched services get them);
  `xai`/`moonshotai` keys are stored but the providers stay disabled until needed.
  Never place a key in `opencode.json` or in this repo.
- Skills: repo `.opencode/skills` is flattened into `~/.config/opencode/skills` (43 skills).
- Community plugins (curated in `src/data/dsh/plugins.txt`, installed with
  `scripts/dsh-setup.sh --apply --plugins`; HMR loads most without a restart):
  `dshmarket` (marketplace), `dsh-cost-meter` (spend/plan quotas), `dsh-context`
  (context insight), `dsh-diff-approval` (diff review), `dsh-free-search`
  (keyless multi-engine search), `@yolk_vat-y/dsh-project-memory` (persistent
  project memory), `dsh-lsp-actions` (LSP: diagnostics/format/rename/symbols over
  10 language servers), `dsh-plugin-codegraph` (tree-sitter code graph),
  `dsh-mcp-context7` (Context7 MCP, HTTP transport), `@deepseek-ai/dsh-subagent-codex` and
  `@deepseek-ai/dsh-subagent-claude-code` (Codex/Claude Code subagent bridges,
  version-locked to the DSH runtime).
- DSH 0.2.2-rc.5 requires **Node >= 24.9**; this machine keeps Node 24 in
  `~/.local/node24` with a systemd drop-in PATH for the web service (Ubuntu's
  apt Node stays 22 for the system).

Verify with `bash scripts/install-agentic-stack.sh --check`.

Provider keys: OpenCode v2 stores them in the `credential` table of
`~/.local/share/opencode/opencode.db`; the legacy `~/.local/share/opencode/auth.json`
can hold a stale key. DSH keeps its own copy in `~/.dsh/.credentials.yaml`.
`bash dev.sh credentials` compares the three stores (fingerprints only, never a
key) and probes every provider endpoint. MiniMax token-plan keys start with
`sk-cp-`, pay-as-you-go keys with `sk-api-` and answer `402 insufficient balance`
when the prepaid balance is empty.

Stability diagnosis: `bash dev.sh stability --check` (read-only) inspects the
amdgpu PSR/DMCUB display-hang signature, container egress through the docker
bridges, and storage/journal bloat; `--apply` prunes docker, `--apply-root`
applies the kernel/ufw/routing repairs (needs sudo). See
`scripts/machine-stability.sh` and the runbook section "Machine freezes and
container egress".

Dead-code ratchet: `scripts/audit-module-reachability.sh` walks the real reference graph
(`setup.sh`, `dev.sh`, `src/modes/*`, `scripts/*` → transitive `src/lib` references). Current state:
Every module is reachable from an entrypoint, and CI fails the moment a **new** unreachable one
appears. The modules that could never be reached were deleted (2026-10-26);
`src/data/removed-modules.json` records every name with its last commit, so
`git show <commit>:src/lib/experimental/<name>` recovers any of them.
`src/data/dead-modules.baseline` is intentionally empty.

Run `bash scripts/audit-module-reachability.sh` for the live inventory.

Marketplaces: `src/data/marketplaces.json` + `scripts/marketplace.sh` (`dev marketplace list|check|search`)
list the curated plugin/MCP/skill registries (OpenCode ecosystem, official MCP Registry, Smithery,
anthropics/skills, skills.sh, npm search). Install hints are part of the data.

### The system of the machine (AIPDLC)

The project installs a machine. The system of the machine is what the
machine does with the work given to it: it plans the work, runs it,
verifies what came of it, and keeps what it learned from the things that
went wrong.

| Part | Where | Language |
|---|---|---|
| The contracts (task, run, agent, artifact, verdict, incident, lesson) | `contracts/` | JSON Schema |
| The core (planner, verifier, forecast, store, executor) | `core/` | Go |
| The operator of the cluster | `operator/` | Go |
| The memory (tasks, incidents, lessons, rules, checklists) | `knowledge/` | JSON lines |
| The panel of the machine | `src/gui/` | JavaScript |

**The priority of a task is the order** — the smaller the number, the
earlier the task is taken — and the dependencies of a task are the
walls. The order is **read**, not kept: `core/planner` reads it out of
the tasks every time it is asked for, so a change of the priority by the
person of the machine is a change of the order at once. The plan says,
for every task, which wall it waits for; the `!` marker in
`dev aipdlc plan` is a task that waits.

**The learning cycle is the heart of the system:**

```
incident ──► candidate lesson ──► a person confirms it ──► checklist + rules grow
```

A candidate lesson is a **guess** — it stays a guess until a person
runs `dev aipdlc lesson approve L-XXX --by <person>`. Only then does it
enter `knowledge/entries.jsonl` and only then does the machine do
something different next time. `dev aipdlc lesson reject` keeps the
refusal with its reason. The gate
`scripts/check-knowledge-consistency.sh` (in the pipeline) checks that
the memory of the machine contradicts nothing: a lesson nobody
confirmed, a lesson from an incident that is not there, a task waiting
for a wall that is not there.

**Two executors, one protocol.** The local executor
(`core/executor/local.go`) gives the task to the harness of the machine
(`dsh headless`); the operator of the cluster gives it to a pod of its
own (`operator/`). The parity of the two places is a test, not a
promise: `tests/integration/test_aipdlc_parity.sh` runs one scenario in
both and compares what came out.

**The verdict is made by the checks, not by the model.** `core/verifier`
runs the gates the project already has and reports what they said. A
check that was skipped says nothing — a machine with no mirror has not
failed anything.

**C1 site reviews.** Keep deployment protocols, logs and identities inside
each site. A local profile run cannot attest placement. The owner can
explicitly authorize an anonymous summary for one independent trial and
record an approval or refusal with `dev aipdlc site record`. The command
updates the local `knowledge/site-reviews.jsonl`. Use `site status` with
the trusted digest of the kit's SHA256SUMS file. A reviewer must decide
separately for corporate and cloud sites. See the
[trial guide](docs/guides/corporate-pilot.en.md) before recording a decision.

Decisions: `docs/architecture/adr/aipdlc-core-language.{en,ru}.md` (the
core is Go) and `docs/architecture/adr/aipdlc-memory-in-project.{en,ru}.md`
(the memory belongs to the project, not to the harness). The guide is
`docs/guides/aipdlc-usage.{en,ru}.md`.

### Documentation gates

`scripts/check-doc-counts.sh` keeps the prose free of volatile inventory
numbers. The gate used to work the other way round: it derived every number
the documentation advertised from the code and failed when they disagreed.
That was a treadmill — every commit that touched the code had to touch the
prose too — and it left the prose as the only place the inventory lived, so
it went stale the moment the next commit landed.

The policy now is the opposite: the prose states *what* the project does,
never *how much* of it there is. A reader who needs the exact inventory runs
`dev list` or `bash scripts/audit-module-reachability.sh`, so the answer
cannot be stale. The gate rejects the claim in prose and in table rows, and
it skips only the code fences, where a command line legitimately contains
numbers. Ports, language versions and file names are identifiers and stay.

What the gate still checks, because these facts cannot go stale: the two
canonical OpenCode configs describe the same stack, every `enabled_providers`
entry exists in the provider catalog, every task route in `routing.json`
names a model of the provider it routes through, and the machine-readable
`src/data/platform-manifest.json` agrees with the code — that file is a
contract for tooling, not prose.

`scripts/check-doc-links.sh` resolves every relative link in `docs/` and
fails on a broken target — MkDocs resolves a suffix-less link to the
localized file, but GitHub renders the raw Markdown and a reader gets a 404.
`scripts/check-version-consistency.sh` checks every version source, including
`README.ru.md`, and now also fails when a document declares a stale project
version of its own.

### Data SSOT

`src/data/providers.json`, `mcp-profiles.json`, `routing.json` are the single source of truth for providers, MCP profiles, and model routing; `26-providers.sh` and `18-opencode-json.sh` render configs from them.

### `dev` CLI (dev.sh)

Post-install management: `install/remove <component>`, `uninstall preview|run` (undo what the installer recorded), `stack check|install|plan|template` (OpenCode v2 agentic stack), `marketplace list|json|check|search`, `update`, `health`, `doctor` (pre-session provider validation), `list`, `config`, `self-update`, `version-check`, `autoupdate`, `infra up|down|status`, `observability`, `gui` (port 4200), `metrics` (port 9464), `plugins list`, `isolated on|off|status`, `models <task>|install|list-local`, `bundle create|list|verify`, `backup create|list|restore`, `sandcastle review|status`, `docs`. Persistent config: `~/.config/opencode-setup/setup.conf`.

### `har` meta-harness (scripts/har)

Single entrypoint unifying `opencode` + `dsh` (DeepSeek Harness) + `sandcastle` + opencode-* plugins. Note: `opencode-context` and `opencode-router` are installed via npm and registered in the default plugin tier (the historical `opencode agent list` hang is fixed in current versions — verified 2026-08-22).

## Testing Strategy

- `tests/run_tests.sh` is the master runner: `bash -n` over all shell files, `py_compile` over `scripts/*.py`, `gofmt` over `src/cockpit/*.go`, then every file in `unit/`, `integration/`, `e2e/`. Any failure exits 1.
- Unit tests are plain bash asserting on module behavior using helpers from `tests/test_lib.sh`; two unit tests are Python (`test_sync_agents.py`, `test_sync_providers.py`).
- Integration tests cover CLI args, `--dry-run`, `--help`, module loading, opencode.json generation, air-gap bundle.
- E2E tests cover critical path, deployment profiles, dev CLI, finalize, full install.
- When adding a module, add a matching `tests/unit/test_<name>.sh`.

## CI & Quality Gates (`.github/workflows/`)

- `test.yml` — unit/integration/python/e2e/container/benchmark jobs, each run through
  `tests/run_tests.sh --section …` so the privilege sandbox and the per-test timeout apply;
  `timeout-minutes` on every job; push/PR to main. The Python job installs into a
  virtualenv (the runner image ships an externally managed Python, PEP 668) and needs
  `postgresql-client` + `redis-tools`, which the integration test shells out to.
- `lint.yml` — the consistency gates (version, doc counts, i18n parity, doc links, the
  machine-readable inventory, dead-code ratchet), the secret scan, the Python compile and
  the Go `gofmt`/`go vet` (no `go test`: `src/cockpit` has no `_test.go` file yet).
- `shellcheck.yml` — ShellCheck at **severity=error** over every tracked shell file
  (`git ls-files`, not `find`, so an untracked tree cannot fail a local run); the install
  step falls back from a preinstalled binary to apt, `pip --break-system-packages`, then a
  venv (PEP 668 images). No `paths` filter — this is the only job that checks all shell files.
- `security.yml` — Trivy filesystem scan (blocking on CRITICAL/HIGH, `ignore-unfixed`),
  a container **image** scan (a filesystem scan never resolves the base image layers),
  an advisory IaC scan and an advisory secret scan. The scanner comes from the reusable
  action `.github/actions/install-trivy`, which downloads the pinned release asset and
  verifies it against the published SHA-256 checksums. `aquasecurity/trivy-action` is
  not used: it clones github.com, which fails on the GitVerse runner (401 →
  `could not read Username` → exit 128).
- `docs.yml` — MkDocs build (once) + GitHub Pages deploy; `build.yml` — GUI binary plus a
  smoke test that starts the compiled binary and checks that it serves an HTML page;
  `sandcastle-review.yml` — automated PR review.
- Every workflow declares `concurrency` (a new push cancels the previous run) and every
  job a `timeout-minutes` (the GitHub default is 6 hours).
- Pre-commit (`.pre-commit-config.yaml`): bash syntax, ShellCheck, the secret scan
  (`scripts/scan-secrets.sh`), the no-`grep -P` guard (macOS), the machine-readable
  inventory check, the consistency gates and Trivy CRITICAL. Every hook can actually
  fail — the previous version had three that could not.
- GitVerse mirror runs the same workflows on an act-based container (no shellcheck in apt,
  PEP 668, often root) — see `docs/runbook/operations-runbook.md` for the API endpoints and the
  portability notes. GitHub is the authoritative gate.

## Coding Conventions (from CONTRIBUTING.md, enforced in CI)

- Bash 4.0+ target, POSIX-compatible where possible; **macOS bash 3.2 compatibility is required** — no `declare -A` (use parallel indexed arrays or case-dispatch lookups like `_provider_reg_get`), no `grep -P` (use `grep -oE` + sed/awk).
- 2-space indent, no tabs; `snake_case` functions/variables, `UPPER_CASE` constants; single quotes unless expansion needed; soft 120-char line limit.
- `set -euo pipefail` at the top of every script; `err()` exits, `warn()` continues.
- No secrets in code — all API keys via CLI args or env only; `.env` is gitignored; secrets file permissions are chmod 600.
- Short filenames, no spaces.
- Conventional commits; PRs to `main` on GitHub (mirror: GitVerse).
- Modules keep numeric ordering; add new ones with the next free number and wire them into `setup.sh` via `_run_step` (plus a `_step_done` key, a test file, and docs).

## Security Considerations

- Never emit secrets in logs or code; redact with `***`. Pre-commit scans for key patterns.
- Supply chain: all downloads go through `_download_verify()` (SHA-256); no raw `curl | sh`.
- PII guard (`45-pii-guard.sh`, `scripts/pii-guard.py`): 9 detector classes (email, phone, INN, SNILS, passport, credit card, IP, API key) applied before LLM requests.
- Audit trail (`44-audit.sh`): hash-chained JSONL, rotation >10 MB → gzip + Qdrant archive.
- Model governance (`43-governance.sh`): `model-policy.json` allowlist/blocklist per deployment profile.
- Isolated Circuit mode (`ISOLATED_CIRCUIT=true` / `--airgap`): blocks all cloud calls; only local OpenAI-compatible backends (Ollama :11434, vLLM :8000, SGLang :30000). Canonical env prefix is `OPENCODE_*` (`OPencode_*` is a deprecated fallback).
- Lynis CIS audit (weekly cron) and auditd kernel rules are installed by modules 47/48.

## Agent Operating Protocol

The primary agent operates as a **Universal AI Coprocessor** (`.opencode/skills/coprocessor/SKILL.md`). Key protocols:

| Protocol | Summary |
|----------|---------|
| Dual-Process Reasoning | System 1 (fast edits/grep) vs System 2 (analysis, multi-file refactors); escalate after 2 failures or >3 files |
| Memory Hierarchy | WAL (session journal) → Specs → Artifacts; artifacts override stale specs |
| Shared State = IPC | Files are the communication protocol; read before action, verify after write; `.opencode/state/` for inter-agent coordination |
| Keyboard Correction | Auto-detect RU↔EN layout mismatch; log to WAL with `[KB]` |
| CO-STAR Output | Context → Objective → Steps → Thinking → Answer → References (skip for trivial outputs) |
| Memory Anchor | Start responses with `[CTX: domain]` |
| Source Ladder | Official docs > authoritative secondary > encyclopedias > model knowledge; flag `[L1]`–`[L4]` |
| Harness Loop | Every agent mistake becomes an AGENTS.md rule or a programmed gate; every repeated success becomes a skill |

**Hard gates:** never emit secrets; never delete code you don't understand (analyze first); never skip WAL; never speculate without a `[speculative]` flag (<80% confidence).

## WAL Protocol

- Location: `~/.cache/opencode/wal.jsonl` (append-only JSONL).
- Checkpoint on: tool errors, model/provider switches, architectural decisions, compaction events, every ~10 turns.
- Format: `{"ts":"ISO8601","domain":"setup|health|fix|refactor|audit|explore|review|docs|debug","decision":"...","rationale":"...","impact":["file1"],"confidence":0.85,"mode":"S1|S2"}`
- Session start ritual: read last 20 WAL lines, read `AGENTS.md` + active `.opencode/skills/`, emit `[CTX: domain]` anchor, then work.

## Git Remotes

- GitHub: https://github.com/AlexanderNarbaev/opencode_initializer
- GitVerse: https://gitverse.ru/AlexandrNarbaev/opencode_initializer

## Known Limitations

- **Optimized for WSL2/Linux**; macOS paths are best-effort (needs `brew install bash grep`; Docker Desktop for infra modules; no launchd equivalents for systemd user services). Windows-native is unsupported.
- `declare -A` is fully eliminated from code (0 usages; only historical mentions in comments) — parallel indexed arrays and case-dispatch lookups are used instead.
- Canonical version: **v17.0.0** (enforced by `scripts/check-version-consistency.sh`).
- `docs/`, `site/`, `upstream/`, `.opencode/skills/` are large; prefer targeted Grep/Glob over broad walks.

## Permanent Goals (Mandatory for Every Commit)

These goals MUST be verified on EVERY commit. Failure to meet any goal blocks the commit.

### 1. GitHub Code Scanning — Zero Alerts

**Goal:** All code scanning alerts must be resolved.

**How to check:**
```bash
gh api repos/AlexanderNarbaev/opencode_initializer/code-scanning/alerts --jq '.[] | select(.state == "open") | .rule.id'
```

**Common fixes:**
- `actions/missing-workflow-permissions` — Add `permissions: contents: read` to all workflows
- `js/command-line-injection` — Use parameterized commands, avoid string interpolation
- `js/xss-through-dom` — Sanitize user input, use textContent instead of innerHTML

**Verification:**
```bash
# Must return empty (no open alerts)
gh api repos/AlexanderNarbaev/opencode_initializer/code-scanning/alerts --jq '[.[] | select(.state == "open")] | length'
```

### 2. GitHub Actions — All Workflows Green

**Goal:** All CI workflows must pass on every commit.

**Required workflows:**
- `test.yml` — Unit, integration, E2E, Python, container tests
- `shellcheck.yml` — ShellCheck at severity=error
- `security.yml` — Trivy vulnerability scan
- `lint.yml` — ShellCheck on modules and tests
- `docs.yml` — MkDocs build + GitHub Pages deploy

**How to check:**
```bash
gh run list --repo AlexanderNarbaev/opencode_initializer --limit 5 --json conclusion --jq '.[].conclusion'
# Must all be "success"
```

**Verification:**
```bash
# Check for any failures
gh run list --repo AlexanderNarbaev/opencode_initializer --limit 5 --json conclusion --jq '[.[] | select(.conclusion != "success")] | length'
# Must return 0
```

### 3. GitHub Pages — Documentation Published

**Goal:** Documentation must be published to GitHub Pages after every commit.

**How to check:**
```bash
gh api repos/AlexanderNarbaev/opencode_initializer/pages --jq '.status'
# Must return "built"
```

**Documentation requirements:**
- Bilingual (EN/RU) for all user-facing docs
- Architecture docs in `docs/architecture/`
- ADRs in `docs/adr/`
- Runbook in `docs/runbook/`
- Changelog in `docs/changelog/`

**Verification:**
```bash
# Check Pages status
gh api repos/AlexanderNarbaev/opencode_initializer/pages --jq '{status: .status, url: .html_url}'
```

### Commit Checklist

Before EVERY commit, verify:

```bash
# 1. Code scanning alerts
alert_count=$(gh api repos/AlexanderNarbaev/opencode_initializer/code-scanning/alerts --jq '[.[] | select(.state == "open")] | length')
if [ "$alert_count" -gt 0 ]; then
  echo "FAIL: $alert_count open code scanning alerts"
  exit 1
fi

# 2. All workflows passing
fail_count=$(gh run list --repo AlexanderNarbaev/opencode_initializer --limit 5 --json conclusion --jq '[.[] | select(.conclusion != "success")] | length')
if [ "$fail_count" -gt 0 ]; then
  echo "FAIL: $fail_count workflows not passing"
  exit 1
fi

# 3. Pages built
pages_status=$(gh api repos/AlexanderNarbaev/opencode_initializer/pages --jq '.status')
if [ "$pages_status" != "built" ]; then
  echo "FAIL: GitHub Pages not built (status: $pages_status)"
  exit 1
fi

echo "ALL CHECKS PASSED"
```

### Enforcement

- **Pre-commit hook:** Run the checklist above
- **CI gate:** Workflows must pass before merge
- **Code review:** Reviewer must verify all three goals
- **Documentation:** Every change must update relevant docs (EN + RU)
