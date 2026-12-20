# OpenCode Initializer — Operations Runbook

## Table of Contents
1. [Quick Reference](#quick-reference)
2. [Installation](#installation)
3. [Health Checks](#health-checks)
4. [Troubleshooting](#troubleshooting)
5. [Maintenance](#maintenance)
6. [Emergency Procedures](#emergency-procedures)

---

## Quick Reference

### Essential Commands
```bash
# Full installation
./setup.sh --full

# Health check
./setup.sh --health

# Dry run (check without installing)
./setup.sh --dry-run

# Update everything
./setup.sh --sync

# Security scan
./setup.sh --security-scan

# Performance benchmark
./setup.sh --benchmark

# Start GUI dashboard
./setup.sh --gui-start

# View logs
tail -f ~/.local/state/opencode-init/setup.log
```

### Version Information
```bash
./setup.sh --version
cat package.json | grep version
```

---

## Installation

### First-Time Installation
```bash
# 1. Clone repository
git clone https://github.com/AlexanderNarbaev/opencode_initializer.git
cd opencode_initializer

# 2. Run full installation
./setup.sh --full

# 3. Verify installation
./setup.sh --health
```

### Custom Configuration
```bash
# 1. Copy template
cp src/data/setup.toml.template setup.toml

# 2. Edit configuration
vim setup.toml

# 3. Install with custom config
./setup.sh --full --config=setup.toml
```

### Skip Specific Modules
```bash
# Skip devbox and GUI
./setup.sh --full --skip devbox,gui

# Skip multiple modules
./setup.sh --full --skip devbox,gui,caching,chromadb
```

### Parallel Installation
```bash
# Use 8 parallel jobs
./setup.sh --full --parallel 8

# Disable parallel (sequential)
./setup.sh --full --no-parallel
```

---

## Health Checks

### System Health
```bash
# Full health check
./setup.sh --health

# Check specific components
docker ps                    # Docker services
systemctl --user status opencode  # OpenCode service
```

### Service Health
```bash
# PostgreSQL
pg_isready -h localhost -p 5432

# Redis
redis-cli ping

# Qdrant
curl http://localhost:6333/healthz

# Prometheus
curl http://localhost:9090/-/healthy

# Grafana
curl http://localhost:3000/api/health
```

### Log Locations
```bash
# Main log
~/.local/state/opencode-init/setup.log

# WAL (Write-Ahead Log)
~/.local/state/opencode-init/wal.log

# Docker logs
docker logs postgres
docker logs redis
docker logs qdrant
```

---

## Troubleshooting

### Problem: Installation Fails

**Symptom:** `setup.sh` exits with error

**Solution:**
```bash
# 1. Check logs
tail -50 ~/.local/state/opencode-init/setup.log

# 2. Check WAL for partial state
cat ~/.local/state/opencode-init/wal.log

# 3. Resume from last checkpoint
./setup.sh --full  # Will skip completed steps

# 4. Force reinstall specific module
./setup.sh --full --force
```

### Problem: Docker Services Won't Start

**Symptom:** `docker ps` shows no containers

**Solution:**
```bash
# 1. Check Docker status
sudo systemctl status docker

# 2. Start Docker
sudo systemctl start docker

# 3. Check for port conflicts
sudo lsof -i :5432  # PostgreSQL
sudo lsof -i :6379  # Redis
sudo lsof -i :6333  # Qdrant

# 4. Restart infrastructure
cd ~/.local/share/opencode-init/infra
docker compose down
docker compose up -d
```

### Problem: Port Conflicts

**Symptom:** `Error: Port 5432 already in use`

**Solution:**
```bash
# 1. Find process using port
sudo lsof -i :5432

# 2. Kill process or change port in setup.toml
[ports]
postgres = 5433

# 3. Restart services
./setup.sh --health
```

### Problem: WAL Race Condition

**Symptom:** `Error: WAL write failed`

**Solution:**
```bash
# 1. Check WAL file
cat ~/.local/state/opencode-init/wal.log

# 2. Clear WAL and retry
rm ~/.local/state/opencode-init/wal.log
./setup.sh --full

# 3. If persistent, check disk space
df -h ~/.local/state/
```

### Problem: Module Installation Fails

**Symptom:** Specific module fails during installation

**Solution:**
```bash
# 1. Skip failing module
./setup.sh --full --skip <module-name>

# 2. Check module dependencies
grep "_deps()" src/lib/<module>.sh

# 3. Install dependencies manually
# (module-specific instructions in module file)

# 4. Retry with force
./setup.sh --full --force
```

### Problem: Tests Fail

**Symptom:** `test_*.sh` exits with non-zero

**Solution:**
```bash
# 1. Run specific test
bash tests/unit/test_core.sh

# 2. Check test output
bash tests/unit/test_core.sh 2>&1 | tail -20

# 3. Run all tests
for t in tests/unit/test_*.sh; do
  echo "--- $(basename $t) ---"
  bash "$t" 2>&1 | tail -3
done
```

### Problem: An Agent Runs as a Subagent After a Plugin Update

**Symptom:** `opencode debug agents` shows `build` or `plan` as a
subagent, or a plugin brings an agent of its own as the primary one.

**Why:** a plugin of OpenCode may register its own agents and change the
mode of the built-in ones in its configuration hook. The hook runs
after the configuration is read, so the file says one thing and the
agent runs as another.

**Solution:**
```bash
# What the agent actually runs as
opencode debug agents | python3 -c "
import json, sys
raw = sys.stdin.read()
for agent in json.loads(raw[raw.index('['):]):
    print(agent.get('id'), '->', agent.get('mode'))
"

# Which plugin changed the configuration
opencode plugin list
```

The plugin that demotes the built-in agents is patched in its own
distribution, and the patch is gone after the next update of that
plugin. The patch is not part of the project: the configuration is
written from the registry, and the modes of the agents are part of it -
so a mode that the file names is the mode the agent runs as.

If a plugin has to be patched, the change is in the distribution of
that plugin and not in the configuration of the machine. The
configuration of the machine is written again by the installer, and
whatever was changed in it by hand is lost.

---

## Maintenance

### Daily Tasks
```bash
# Check for updates
./setup.sh --sync

# Security scan
./setup.sh --security-scan

# Check disk usage
du -sh ~/.local/share/opencode-init/
du -sh ~/.cache/opencode-init/
```

### Weekly Tasks
```bash
# Full benchmark
./setup.sh --benchmark

# Clean old cache
./setup.sh --cache-cleanup

# Update documentation
./setup.sh --sync-force
```

### Monthly Tasks
```bash
# Review security report
cat ~/.local/state/opencode-init/security-report.json

# Check for new plugin versions
./setup.sh --discover-plugins

# Update session checkpoint
./setup.sh --health
```

### Backup Configuration
```bash
# Export configuration
cp setup.toml setup.toml.backup.$(date +%Y%m%d)

# Export to cloud
./setup.sh --cloud-upload

# Import from cloud
./setup.sh --cloud-download
```

---

## Emergency Procedures

### Complete Reset
```bash
# 1. Stop all services
docker compose -f ~/.local/share/opencode-init/infra/docker-compose.yml down

# 2. Remove state
rm -rf ~/.local/state/opencode-init/

# 3. Remove cache
rm -rf ~/.cache/opencode-init/

# 4. Reinstall
./setup.sh --full
```

### Rollback to Previous Version
```bash
# 1. Checkout previous version
git log --oneline -10
git checkout <previous-commit>

# 2. Reinstall
./setup.sh --full

# 3. Return to latest
git checkout main
```

### Fix Corrupted Database
```bash
# 1. Stop PostgreSQL
docker stop postgres

# 2. Backup data
cp -r ~/.local/share/opencode-init/infra/pgdata ~/.local/share/opencode-init/infra/pgdata.backup

# 3. Remove corrupted data
rm -rf ~/.local/share/opencode-init/infra/pgdata

# 4. Restart
docker compose -f ~/.local/share/opencode-init/infra/docker-compose.yml up -d postgres

# 5. Restore from backup if needed
# (pg_restore or manual migration)
```

### Emergency Contacts
- **GitHub Issues:** https://github.com/AlexanderNarbaev/opencode_initializer/issues
- **Documentation:** https://alexandernarbaev.github.io/opencode_initializer/

---

## Appendix

### Environment Variables
| Variable | Description | Default |
|----------|-------------|---------|
| `OPENCODE_INIT_CONFIG` | Config file path | `setup.toml` |
| `OPENCODE_INIT_LOG_LEVEL` | Log level | `info` |
| `OPENCODE_INIT_PARALLEL` | Parallel jobs | `4` |
| `OPENCODE_INIT_MIRRORS` | Mirror region | `global` |

### File Locations
| Path | Description |
|------|-------------|
| `~/.local/state/opencode-init/` | State files |
| `~/.local/share/opencode-init/` | Data files |
| `~/.cache/opencode-init/` | Cache files |
| `~/.config/opencode/` | OpenCode config |

### Port Allocation
| Service | Port | Override |
|---------|------|----------|
| PostgreSQL | 5432 | `PORTS_POSTGRES` |
| Redis | 6379 | `PORTS_REDIS` |
| Qdrant | 6333 | `PORTS_QDRANT` |
| Prometheus | 9090 | `PORTS_PROMETHEUS` |
| Grafana | 3000 | `PORTS_GRAFANA` |
| GUI | 4200 | `GUI_PORT` |
| WebUI | 3080 | `PORTS_WEBUI` |


---

## GitVerse security.yml failure (Trivy install step)

**Symptom:** on GitVerse the `Security Scan` workflow fails in both jobs
(`trivy`, `trivy-advisory`) with

```text
fatal: could not read Username for 'https://github.com': terminal prompts disabled
The process '/usr/bin/git' failed with exit code 128
```

**Cause:** `aquasecurity/trivy-action` does not ship the scanner as a binary. Its
install step clones `aquasecurity/trivy` from **github.com** with
`actions/checkout`. The GitVerse runner injects its own token into every
`actions/checkout`, so github.com answers 401, git falls back to an interactive
username prompt, the prompt is disabled in CI and the job dies with exit 128.
The failure is in the *installer*, not in the scan: no vulnerability is ever
reported.

**Fix (2026-12-07):** `security.yml` no longer uses the upstream action. It
downloads the pinned release asset directly, verifies it against the published
`checksums.txt` and runs `trivy fs` itself:

```bash
version='0.77.0'
base="https://github.com/aquasecurity/trivy/releases/download/v${version}"
curl -fsSL -o "${RUNNER_TEMP}/${tarball}" "${base}/${tarball}"
curl -fsSL -o "${RUNNER_TEMP}/checksums.txt" "${base}/trivy_${version}_checksums.txt"
# sha256 comparison, then: tar -xzf ... trivy
```

The gate itself is unchanged: the blocking job still fails on `CRITICAL,HIGH`
with `--ignore-unfixed`, the advisory job stays `continue-on-error: true`.
`--skip-dirs upstream` is added because the git submodules under `upstream/`
are not checked out by the CI runner, and the local checkout carries advisories
in the submodules' own lockfiles that are outside this repository's scope.

GitHub release assets stay reachable from the GitVerse runner — the successful
`docs.yml` run downloads `python-versions/releases/download/...` from
github.com in the same job.

**Check the result:**

```bash
curl -s -H "Authorization: Bearer $GITVERSE_TOKEN" \
  -H "Accept: application/vnd.gitverse.object+json;version=1" \
  "https://api.gitverse.ru/repos/AlexandrNarbaev/opencode_initializer/actions/runs?per_page=10" \
  | jq -r '.workflow_runs[] | "\(.name) | \(.status) | \(.conclusion // "-")"'
```

Per-job logs (the run list does not expose the failing step):

```bash
curl -s -H "Authorization: Bearer $GITVERSE_TOKEN" \
  -H "Accept: application/vnd.gitverse.object+json;version=1" \
  "https://api.gitverse.ru/repos/AlexandrNarbaev/opencode_initializer/actions/jobs/<job-id>/logs"
```

## Bundled dependencies cannot be overridden

**Symptom:** Dependabot reports a HIGH advisory for `tar` in `package-lock.json`,
and the `Dependabot Updates` workflow fails with "Dependabot encountered an
error performing the update".

**Cause:** the vulnerable `tar` is **bundled inside npm itself**. Every npm
release from 11.21.1 to 12.2.3 ships `tar 7.5.22` in its `bundleDependencies`
list and declares `"tar": "^7.5.22"`. npm does not apply `overrides` to bundled
packages, so no lock-file change can replace it:

| Attempt | Result |
|---|---|
| `"overrides": {"tar": "7.5.24"}` | ignored - the bundled copy stays 7.5.22 |
| `"overrides": {"npm": {"tar": "7.5.24"}}` | ignored - the bundled copy stays 7.5.22 |
| `"overrides": {"npm>tar": "8.1.5"}` | npm **drops the whole bundled tree** from the lock file (6330 lines removed) instead of pinning the fixed version |
| `npm install --package-lock-only` | "up to date" - the lock is considered current |

No published npm release bundles `tar >= 8.0.0`, so there is no patched build
to move to. The alerts are dismissed as `tolerable_risk`.

**Why it is tolerable:** `tar` reaches the tree only through
`@semantic-release/npm`, which is a development dependency of the release
tooling. It is not part of the shipped artifact, and the container image does
not contain it - `trivy image` reports zero HIGH/CRITICAL findings for the
built image.

**If the advisory ever gets a real fix:** remove the `overrides` entries,
upgrade npm to a release that bundles the fixed `tar`, and regenerate the
lock file. The same limitation applies to the `glob` advisory
(CVE-2026-144291) that was dismissed earlier.

## GitVerse runner limitations

The act-based GitVerse runner is a mirror, not the authoritative gate. Two jobs
cannot run there and are therefore limited to GitHub with a job-level
`if: github.server_url == 'https://github.com'`:

| Job | Why it cannot run on the mirror |
|---|---|
| `lint.yml` → `go` | `actions/setup-go` downloads the toolchain from `go.dev`. The runner has no route to that host; the step hung for 14 minutes until the job deadline. |
| `security.yml` → `image-scan` | The job builds the container image. The runner has no docker socket inside the job container: `failed to connect to the docker API at unix:///var/run/docker.sock`. |

Everything else does run on the mirror: the consistency gates, the secret scan,
the Python compile, ShellCheck over all tracked shell files, the unit, integration
and e2e suites, the Trivy filesystem scan, the advisory scan and the IaC scan.

**The mirror is also slower and noisier.** Two failure modes showed up there and
now pass on both platforms:

- `setup.sh --help` resolved eight package mirrors at load time, which took 17
  seconds per call. The test suite calls it several times, which exceeded the
  600 s per-test budget on the mirror. The flag is now handled before any module
  is sourced.
- `printf '%s' "$x" | grep -q PAT` lets grep exit on the first match, which
  kills the producer with SIGPIPE (141). Under `set -o pipefail` the assertion
  then fails even though the match was present. The race is timing dependent, so
  it surfaced only on the loaded mirror runner. All such assertions now use a
  herestring: `grep -q PAT <<<"$x"`.

## Container image vulnerabilities

`trivy fs` reads the lock files and the Dockerfile, but it never resolves the
base image layers, so a vulnerable base image passes the filesystem scan. The
`image-scan` job in `security.yml` builds the image and scans it with
`trivy image`; that job is blocking.

The first run reported 39 HIGH/CRITICAL findings. All of them were closed:

| Source | Findings | Fix |
|---|---|---|
| Go toolchain 1.26.5 | 20 (`net/http`, `crypto/tls`, `html/template`, `encoding/xml` DoS) | Go 1.26.11 |
| Node 20 base image (EOL) | 11 (`brace-expansion`, `cross-spawn`, `pacote`, `sigstore`, `picomatch`, `ip-address`) | `node:24-bookworm-slim`, `npm@latest` |
| npm's vendored `tar 7.5.22` | 20 (`CVE-2026-140229`..`CVE-2026-140252`) | `tar 8.0.2` installed into npm's `node_modules` |
| Debian packages | 6 (`libpam`, `zlib`, `libzstd`) | `apt-get upgrade` in both build stages |

Reproduce locally:

```bash
docker build -t opencode-initializer:ci .
trivy image --scanners vuln --severity CRITICAL,HIGH --ignore-unfixed \
  --format table opencode-initializer:ci
```

**Note on npm:** `npm install -g npm@latest` replaces the bundled npm, but npm
cannot upgrade its own dependency tree, so the vendored `tar` is replaced
directly with `npm pack tar@8.0.2`. The Dockerfile verifies the result with a
`node -e` check so a silent regression fails the build.

## Provider keys live in two places (OpenCode v2)

**Symptom:** OpenCode answers normally, but a direct API call with the "same"
key returns `402 insufficient balance (1008)` or `401 invalid_key`.

**Cause:** OpenCode v2 does not read the keys from
`~/.local/share/opencode/auth.json` any more. It stores them in the
`credential` table of `~/.local/share/opencode/opencode.db`:

```bash
python3 - <<'PY'
import json, sqlite3
con = sqlite3.connect("file:$HOME/.local/share/opencode/opencode.db?mode=ro", uri=True)
for integ, val in con.execute("select integration_id, value from credential;"):
    key = json.loads(val).get("key", "") if val.startswith("{") else val
    print(integ, len(key))
PY
```

DSH keeps its own copy in `~/.dsh/.credentials.yaml`. The legacy `auth.json`
can still hold an **older** key. On this machine the MiniMax entry differed
between the two stores, which is exactly the confusing case:

| Store | Fingerprint | Length | Result |
|---|---|---|---|
| `opencode.db` (`credential`) | `c7796ac114f5` | 125 | works — token-plan key |
| `~/.dsh/.credentials.yaml` | `c7796ac114f5` | 125 | works — same key |
| `auth.json` (legacy) | `b68bfea2f246` | 126 | `402` — pay-as-you-go, no balance |

**Diagnose it:**

```bash
bash scripts/credential-check.sh     # or: bash dev.sh credentials
```

The script prints only a SHA-256 fingerprint and the length of every key, never
the key itself, compares the three stores and sends one real request per
provider endpoint.

**Two MiniMax key families** — the prefix tells them apart:

- `sk-cp-…` — a **token-plan** key (prepaid subscription). Works against
  `https://api.minimax.io/anthropic/v1/messages` with an `x-api-key` header.
- `sk-api-…` — a **pay-as-you-go** key. Returns `402 insufficient balance`
  when the prepaid balance is empty.

Both families are accepted by the same URL, so a wrong-family key is only
visible in the API response.

**MiniMax GroupId:** the Chinese platform routes answer `1004 token not match
group` when a `?GroupId=` query parameter is present but wrong, and
`402 insufficient balance` when it is absent. The international token-plan
route (`api.minimax.io`) does not need the parameter.

**Xiaomi MiMo:** the `tp-…` key returned `401 invalid_key` on
`https://token-plan-sgp.xiaomimimo.com/v1/chat/completions` for every model
(`mimo-v2.6-flash`, `mimo-v2.6-pro`). The key was rejected upstream, so the
subscription was dropped and the key removed from every store on 2026-12-07.
No endpoint change would have fixed it.

## Machine freezes and container egress

`bash scripts/machine-stability.sh` (or `bash dev.sh stability`) diagnoses the
three causes that were observed on this host in December 2026 and repairs the
ones that need no root.

### 1. Frozen screen: amdgpu PSR/DMCUB stall

**Signature in the journal** (previous boots):

```bash
journalctl -k -b -1 | grep -E 'DMCUB error|flip_done timed out|gfxhub. page fault'
```

```text
amdgpu 0000:06:00.0: [drm] *ERROR* dc_dmub_srv_log_diagnostic_data: DMCUB error
amdgpu 0000:06:00.0: [drm] *ERROR* [CRTC:364:crtc-0] flip_done timed out
```

The AMD iGPU (Granite Ridge) drives the internal eDP panel; the dGPU (RTX 5070
Ti) only has the discrete DP connectors. When the panel enters Panel Self
Refresh, the DMUB firmware wedges, the page flip never completes, and the
screen freezes until a forced reboot. Upstream treats this as a class of
failures with the same signature — see the [amd-gfx PSR recovery RFC](https://lists.freedesktop.org/archives/amd-gfx/2026-August/149970.html)
and the [CachyOS mitigation guide](https://discuss.cachyos.org/t/tutorial-mitigate-gfx-crash-lockup-apparent-freeze-with-amdgpu/10842).

**Fix** — keep the panel out of self-refresh:

```bash
sudo bash scripts/machine-stability.sh --apply-root   # writes the modprobe file
```

It creates `/etc/modprobe.d/amdgpu-stability.conf`:

```text
options amdgpu dcdebugmask=0x12   # DC_DISABLE_PSR (0x10) | DC_DISABLE_STUTTER (0x2)
```

then rebuilds the initramfs and reloads the module. The mask survives driver
reloads and reboots. Cost: the panel no longer idles in self-refresh, so the
internal screen refreshes continuously (a few percent more GPU time).

Check the live value: `cat /sys/module/amdgpu/parameters/dcdebugmask`.

### 2. Container network: no egress from the docker bridges

**Symptom:** everything inside a container times out — `docker exec` cannot
resolve a name, `curl` inside the container hangs, and the docker daemon logs

```text
level=error msg="[resolver] failed to query external DNS server" ... i/o timeout
```

**Cause on this host:** `ufw` keeps `DEFAULT_FORWARD_POLICY="DROP"`, so the
`docker0` and `br-*` interfaces are dropped in the forward path. The host
itself is fine — `docker run --network host` reaches the internet, only the
bridged networks are cut off.

**Fix:**

```bash
sudo bash scripts/machine-stability.sh --apply-root
```

It appends accept rules for `docker0` and `br-*` to `/etc/ufw/after.rules`,
runs `ufw default allow routed`, and reloads ufw.

A second, independent cause is a split-route VPN: the browsec/Amnezia tunnel
installs `ip rule` entries that claim `0.0.0.0/0` in its own table, so the
container traffic is routed into the tunnel instead of the default gateway:

```bash
ip route get 8.8.8.8 from 172.17.0.2 iif docker0
# 8.8.8.8 from 172.17.0.2 via 172.19.0.2 dev browbox-tun table 2022
```

The `iif docker0` matters: without the input interface the kernel rejects the
query with "Network is unreachable", because the source address is not bound to
a local interface.

**Fix** — one policy routing rule that sends traffic *originating* from a
docker bridge back to the main table:

```bash
ip rule add priority 8999 from 172.16.0.0/12 lookup main
```

The rule is **scoped to the source range on purpose**. A global
`ip rule add priority 8999 lookup main` would outrank the VPN's own rules
(which start at priority 9000) and would send every packet around the tunnel:
the VPN would silently stop working while the container egress check reported
green — the worse failure.

The rule lives in the policy database, not in a routing table, so it survives
the VPN reconnecting. The repair also installs a helper and a systemd unit so
the rule is re-applied after a reboot and whenever the VPN comes up:

| File | Role |
|---|---|
| `src/systemd/opencode-docker-egress-rule` | `apply` / `check` / `remove` the rule |
| `src/systemd/opencode-docker-egress.service` | applies the rule at boot |
| `src/systemd/opencode-docker-egress.nm` | NetworkManager dispatcher hook, re-applies it when a VPN tunnel comes up |

```bash
sudo bash scripts/machine-stability.sh --apply-root   # installs all three and applies the rule
bash src/systemd/opencode-docker-egress-rule check    # read-only state check
```

### 3. Storage and journal bloat

`journalctl --disk-usage` reported 3.3 GB of journal, and the docker build
cache held ~37 GB. The no-root repairs run automatically:

```bash
bash scripts/machine-stability.sh --apply   # prune build cache, networks, volumes, images
```

The root mode additionally caps the journal at 500 MB via
`/etc/systemd/journald.conf.d/opencode-initializer.conf`.

### What is *not* a cause

- **Not OOM.** No `oom-kill` in any of the last six boots; 59 GiB RAM with
  42 GiB free and a 30 GiB zram device active.
- **Not the DSH or OpenCode services.** Both stayed up through the freezes;
  the last journal entry before each freeze is the amdgpu error.
- **Not disk exhaustion.** 150 GB free.

## DeepSeek Harness (DSH) profile

The machine runs **DSH 0.2.2-rc.5** as the primary agent harness (`dsh web` on
`http://127.0.0.1:3080`, systemd user unit `deepseek-harness.service`). DSH 0.2.2
requires **Node >= 24.9**, while Ubuntu's apt Node is 22; Node 24 lives in
`~/.local/node24` and the unit consumes it through the drop-in
`~/.config/systemd/user/deepseek-harness.service.d/node-path.conf`:

```ini
[Service]
Environment=PATH=%h/.local/node24/bin:%h/.npm-global/bin:/usr/local/bin:/usr/bin:/bin
```

Interactive shells get the same directory from `~/.zshrc` and
`~/.config/environment.d/96-node24-path.conf`.

Its configuration is reproducible from this repo:

```bash
bash scripts/dsh-setup.sh --check             # templates + skills + plugins + composition
bash scripts/dsh-setup.sh --apply             # render templates + link skills + validate
bash scripts/dsh-setup.sh --apply --plugins   # also install missing plugins
bash scripts/dsh-setup.sh --dry-run           # print planned actions
```

What the script manages under `$DSH_HOME` (default `~/.dsh`):

| Path | Content |
|---|---|
| `profiles/web/cordis.patch.yml` | rendered from `src/data/dsh/cordis.patch.web.yml`: DeepSeek/MiniMax routes, MCP servers, LSP servers, dark theme |
| `AGENTS.md` | user-global instructions, rendered from `src/data/dsh/AGENTS.md` |
| `skills` → `~/.config/opencode/skills` | shared skill library (43 skills) |
| `mcp/memory.json` | knowledge-graph storage for the `memory` MCP server |

### Community plugins

Curated in `src/data/dsh/plugins.txt`; installed by
`scripts/dsh-setup.sh --apply --plugins` (via `dsh plugin --profile web add`):

| Plugin | What it adds |
|---|---|
| `dshmarket` | in-app marketplace: browse/search/install community plugins |
| `dsh-cost-meter` | per-session cost, daily spend, history, token-plan quotas |
| `dsh-context` | context dashboard/command |
| `dsh-diff-approval` | pending-edit review with whole-file diff, Keep/Revert |
| `dsh-free-search` | keyless multi-engine search (`multi_search`, `research`, …) |
| `@yolk_vat-y/dsh-project-memory` | persistent project memory: docs, symbols, tasks, lessons |
| `dsh-lsp-actions` | LSP: diagnostics, formatting, rename, code actions, symbols, completion, hover |
| `dsh-plugin-codegraph` | tree-sitter code graph (WASM): `codegraph`, `codegraph_index` |
| `dsh-mcp-context7` | Context7 MCP over Streamable HTTP (optional `CONTEXT7_API_KEY`) |

The built-in Discover page can consume the catalog index
`https://cdn.jsdelivr.net/npm/dsh-plugin-catalog/index.json` (format 1).

### LSP servers

`dsh-lsp-actions` runs the same binaries OpenCode uses (`~/.bun/bin`, `~/go/bin`),
configured in the profile patch: TypeScript, Pyright, gopls, bash-language-server,
YAML, JSON, CSS, HTML, Dockerfile, Markdown. The plugin never installs servers;
files are routed by `fileGlobs` → `projectMarkers` → extension. Writes
(`lsp_format`, `lsp_rename`, code actions) pass through the fs/sandbox policy.

### Grafana 13.3.x must start without reaching grafana.com: the container runs with
`GF_INSTALL_PLUGINS=` and `GF_PLUGINS_PREINSTALL_DISABLED=true` (the legacy
`grafana-piechart-panel` is already in the data volume; Angular plugins are
rejected by Grafana 13 anyway). Without these overrides the new image hangs on
the plugin download and never opens :3001.

OpenCode (v2.4.4) runs as the systemd user unit **`opencode-serve.service`**
(`opencode service start`), enabled at boot next to `deepseek-harness.service`
and the Node 24 drop-in; Docker containers use `restart: unless-stopped`.

### Restarting after an upgrade or plugin install

DSH's HMR hot-loads patch changes and most plugins, but a **DSH upgrade** and
native/server plugins need a process restart:

```bash
systemctl --user restart deepseek-harness.service
journalctl --user -u deepseek-harness.service --no-pager -o cat \
  | grep -oE 'http://127\.0\.0\.1:3080/\?token=[A-Za-z0-9_-]+' | tail -1
```

Sessions, settings and plugin state live on disk (`~/.dsh/sessions`,
`~/.dsh/storages`, profile files), so they survive the restart; every browser
needs the fresh token URL once after it.

### Model routes

- `deepseek-official/deepseek-flash` — current default selected in the live profile UI
  (reasoning `max`), **metered**: watch the $10/month budget.
- `minimax/MiniMax-M3.1-Flash` — prepaid MiniMax token plan; switch the model selector
  here for routine work. **Xiaomi MiMo and OpenCode Go are not configured on this
  machine**: the subscriptions are not renewed, so their keys are removed from every
  credential store. Both stay in the provider catalog, so renewing a subscription and
  adding the key restores the route.
- DeepSeek remains selectable (`deepseek-official/deepseek-v4-pro` / `deepseek-flash`)
  but is **not** the default: pay-as-you-go with a $10/month budget.
- DeepSeek discovery reads `DEEPSEEK_API_KEY` from the launch environment, so start
  `dsh web` from a shell that sourced `~/.config/opencode/secrets.env`.

Verification:

```bash
dsh --profile web --dump-config | grep -E 'id: (mcp-|lsp-actions|codegraph|agent-default-model)'
bash scripts/dsh-setup.sh --check
```

## Cost policy and model routing

The machine runs on one **prepaid token plan** (MiniMax coding plan); DeepSeek is the
only metered provider and is capped at **$10/month** (pay-as-you-go).

| Route | Role | Marginal cost |
|---|---|---|
| `minimax-coding-plan/MiniMax-M3.1-Flash` | default: coding, agentic work, fast/compaction | 0 (prepaid) |
| `minimax-coding-plan/MiniMax-M3` | deep reasoning, reviews, architecture, debugging | 0 (prepaid) |
| `deepseek/deepseek-flash` | last-resort fallback only | metered (budgeted) |
| `deepseek/deepseek-v4-pro` | deliberate escalation only | metered (budgeted) |

OpenCode enforces this with `enabled_providers` (`minimax-coding-plan`, `deepseek`)
plus `policies` that **deny** `opencode`, `opencode-go` and `minimax` (metered or
unconfigured routes). Per-agent models are set in `~/.config/opencode/opencode.json`
(`build`/`general`/`explore`/`compaction`/`docs` → MiniMax-M3.1-Flash,
`plan`/`code-reviewer`/`reviewer` → MiniMax-M3). `src/data/routing.json` mirrors the
same matrix for `ai-router.sh` and `dev models`, and `scripts/check-doc-counts.sh`
fails the build when a task route names a model of a different provider.

DSH defaults to MiniMax-M3.1-Flash on the prepaid plan; DeepSeek stays available in
the model selector but is never the default.

**Restoring a removed provider** (Xiaomi MiMo or OpenCode Go):

1. Renew the subscription and put the new key into the store the client reads:
   OpenCode v2 → the `credential` table of `~/.local/share/opencode/opencode.db`,
   DSH → `~/.dsh/.credentials.yaml`, both plus `~/.config/opencode/secrets.env`.
2. Add the provider id to `enabled_providers` in
   `src/data/opencode.global.template.json` and `opencode.json`.
3. `bash dev.sh credentials` must report the probe as `HTTP 200` for that provider.

Spend tracking:

```bash
python3 scripts/ai-usage.py                 # last 30 days, human table
python3 scripts/ai-usage.py --days 7 --json # machine-readable
python3 scripts/ai-usage.py --budget 10     # DeepSeek budget override
```

It reads `~/.config/opencode/logs/token-tracker/tokens.jsonl`, separates
**billable spend** from **prepaid plan value**, prints the DeepSeek budget gauge,
and exits `1` once the budget is reached (cron/monitoring friendly).

---

## A machine of Apple

The shell of a machine of Apple is the shell of the third version, and
the project is written for the shell of the fourth and later. The
constructs of the fourth are not read there: the shell stops at them,
and the file that holds them does not run there.

The pipeline builds the shell of the third version and reads every file
of the project with it, so a construct that the third version does not
know fails the pipeline rather than the machine of a person.

To check it by hand:

```bash
# The shell of the third version, built from the sources of GNU.
curl -fsSL https://ftp.gnu.org/gnu/bash/bash-3.2.57.tar.gz -o /tmp/bash32.tar.gz
mkdir -p /tmp/bash32 && tar -xzf /tmp/bash32.tar.gz -C /tmp/bash32 --strip-components=1
cd /tmp/bash32 && ./configure --prefix=/opt/bash32 --without-bash-malloc && make && sudo make install

# Every file of the project, read by it.
for f in setup.sh dev.sh src/lib/*.sh src/modes/*.sh scripts/*.sh; do
  /opt/bash32/bin/bash -n "$f" || echo "not read: $f"
done
```

Two constructs of the third version are worth knowing, because the
shell of the fourth accepts them without a word:

- An associative array (`declare -A`) and the flags `-g` and `-a`
  that go with it are of the fourth version. A table is a pair of
  indexed arrays that walk together, and the lookup is a loop.
- A `case` inside a substitution that holds a pipeline
  (`x=$(... | while ...; do case ...; done)`) is not read by the parser
  of the third version. The answer of such a check is given by a
  function, and the function is called from the loop.

## The system of the machine

The system plans the work, runs it, verifies it and keeps what it
learned. The commands are in `dev aipdlc`; the architecture is in
`docs/architecture/aipdlc.md`.

### The plan does not come out

```bash
dev aipdlc plan
```

The order is read out of the tasks every time it is asked for. The
priority of a task is the order — **the smaller the number, the earlier
the task is taken** — and the dependencies of a task are the walls. A
task that waits for a wall is marked with `!` and says which one.

**"no history" in the forecast means the machine has not done a task of
that kind yet.** It is not an error and it is not zero: the forecast is
the median of the history, and a machine without a history says so.

If the plan does not come out at all, the core is not built:

```bash
cd core && go build -o bin/aipdlc ./cmd/aipdlc
```

### The work does not happen

```bash
dev aipdlc run --task T-001
```

The task is given to the harness of the machine. The harness must be
installed (`dsh --version`), and the keys of the machine must be in
`~/.config/opencode/secrets.env` — the executor reads them from there
and gives them to the harness under the names the profile waits for.

If the run says `MISSING_CREDENTIAL`, the key of the provider is not in
the file of the keys. The name the profile waits for is
`MINIMAX_TOKEN_PLAN_KEY`, and the name in the file of the machine is
`MINIMAX_API_KEY`; the executor gives the key under both.

### The lesson is not confirmed

```bash
dev aipdlc lesson list
dev aipdlc lesson approve L-001 --by "<person>"
```

A lesson is a **guess** until a person confirms it. That is on purpose:
a lesson that nobody read is not a lesson, it is a guess that changes
what the machine does.

The gate of the memory is in the pipeline. When it is red, the memory
contradicts itself — and it says where:

```bash
bash scripts/check-knowledge-consistency.sh
```

### The memory did not arrive from the cluster

```bash
dev aipdlc sync --direction pull
```

Only the lessons that a person confirmed come back: a candidate in the
cluster is a guess, and a guess does not enter the registry of the
lessons. If a lesson that was confirmed is missing after the pull, the
state of the lesson in the cluster is the reason — the state is written
through the subresource of the status, and a lesson without the state is
a lesson that nobody confirmed:

```bash
kubectl get lesson -n aipdlc -o jsonpath='{.items[0].status}'
```

The empty state is written by the push, and it is written by the
`--subresource=status` of the cluster: the state of a thing is not a
part of the thing, and the way into it is the subresource.

### The source of the work does not answer

```bash
dev aipdlc source
dev aipdlc source --pull
```

A source that is reached through the MCP is asked with the tool of the
source, and the tool answers with the tasks of the contract of the task.
A source without a tool is a source that cannot be asked — the machine
says so and the work goes on.

The manual source is never switched off: the person of the machine
writes the tasks down.

### The build of the image failed with the message of a checksum

```bash
bash scripts/check-image-pins.sh
```

The pin of the installer of Rust moved: the team of Rust ships a new
installer, and the old sum does not match the new file. The gate says
which of the two it is — the sum of the tree or the sum that the team
publishes — and the sum of the tree is the one to change.

The same is true of every package that is fetched from outside: the sum
of the archive is checked before the archive is unpacked.

### The gate of the rules of the security says that the tree is not clean

```bash
bash scripts/check-security-rules.sh
```

The gate reads the code of the project and not the text about the code.
A finding names the file, the line and the rule.

Two things are read and are not findings: the places that are allowed
(the installer gives the person of the machine the rights of the Docker
group on purpose) and the comments (the readme says what the project
does not do).

### The work of the machine is measured

```bash
bash scripts/eval-runner.sh --scenario aipdlc-learning
```

A metric that cannot be measured is not a zero: the machine without
incidents has no incident-to-lesson rate, and the runner says so
instead of saying that the machine never learned.

### The webhook of the operator wants the certificate of the cluster

```bash
# The certificate is made by the person who installs the operator.
kubectl -n aipdlc create secret tls aipdlc-operator-webhook-certs \
  --cert=tls.crt --key=tls.key
```

The operator makes a certificate of itself when there is none, and the
webhook works — but the cluster does not trust a certificate that the
operator signed itself, and the person who installs the operator makes
one that the cluster trusts. The secret is mounted at the place the
operator reads it from.

The operator says in its log which of the two it has:

```
the certificate of the operator was made by the operator itself
```

### The memory of the machine did not travel

```bash
dev aipdlc sync --direction pull --verbose
dev aipdlc sync --direction push --verbose
```

The memory travels **в обе стороны** и по расписанию: таймер
`opencode-aipdlc-sync.timer` тянет уроки кластера на машину и уроки
машины в кластер каждый час.

`--verbose` называет каждый урок и каждый инцидент, который переехал:
человек видит, что именно уехало, а не только число.

Если кластера нет — команда говорит прямо: «память машины не
путешествовала». Команда, которая говорит «ничего не отправлено» и
имеет в виду «отправлять было некуда», — команда, которая врёт.

### The operator of the cluster is started from the release

The image of the operator is published in the registry of the project,
so the operator of a real cluster is pulled and not built:

```bash
# The image is pulled from the registry of the project.
docker pull ghcr.io/alexandernarbaev/opencode_initializer-operator:17.0.0

# The manifests are applied.
kubectl apply -f operator/config/crd/
kubectl apply -f operator/config/manager.yaml

# The image of the operator is told to the cluster.
kubectl -n aipdlc set image deploy/aipdlc-operator \
  operator=ghcr.io/alexandernarbaev/opencode_initializer-operator:17.0.0
```

The image also comes with the release as an archive, for a machine
without a network to the registry:

```bash
gh release download v17.0.0 --repo AlexanderNarbaev/opencode_initializer \
  --pattern 'aipdlc-operator-*.tar.gz*'

# The sum is checked before the image is loaded.
sha256sum --check aipdlc-operator-17.0.0.tar.gz.sha256

# The image is loaded into the cluster.
gunzip -c aipdlc-operator-17.0.0.tar.gz | docker load
```

The archive of the release is signed, and the sum of the image is beside
it — the signature of the archive covers the image that is in it.

### The operator of the cluster

```bash
# The CRDs and the operator.
kubectl apply -f operator/config/crd/
kubectl apply -f operator/config/manager.yaml

# The state of the work.
kubectl get task -n aipdlc
kubectl logs -n aipdlc deploy/aipdlc-operator --tail=20
```

The operator is a **prototype**: it runs the tasks and it says what came
of them. A task that says `executor: local` is done on the machine of
the person, and the operator does not touch it.

The same work in both places is checked by a test:

```bash
bash tests/integration/test_aipdlc_parity.sh
```

Without a cluster of kind the test says that the cluster is not here and
passes — the parity of the cluster is not checked, and the test says so.

## The supply chain of the project, checked by itself

The checks of the supply chain of the project are the ones of the
OpenSSF Scorecard. The program of the check is the program of the
release of the check, and it is checked against the sums that the
release of the check publishes:

```bash
VERSION=v5.7.0
curl -fsSLO "https://github.com/ossf/scorecard/releases/download/${VERSION}/scorecard_5.7.0_linux_amd64.tar.gz"
curl -fsSLO "https://github.com/ossf/scorecard/releases/download/${VERSION}/scorecard_checksums.txt"
sha256sum --check --ignore-missing scorecard_checksums.txt
tar -xzf scorecard_5.7.0_linux_amd64.tar.gz
```

The check of the project:

```bash
GITHUB_AUTH_TOKEN="$(gh auth token)" ./scorecard \
  --repo AlexanderNarbaev/opencode_initializer
```

What the project does about the findings:

| The check says | What the project does |
|---|---|
| The action is not pinned to a commit | `scripts/check-action-pinning.sh` — and it asks the mirror whether the commit is there |
| The analysis of the code does not run | `.github/workflows/codeql.yml` — the standard analysis of the platform |
| The image of the project is not checked | `.github/workflows/security.yml` — the scanner of the community, and the file of the image is clean of the findings of the scanner |
| The project is not fuzzed | `src/cockpit/fuzz_test.go` — the reader of the configuration of the agent, with the inputs kept in the tree |
| The policy of the security asks for a public report | `SECURITY.md` — the private reporting of the repository |
| The dependency is not pinned by a hash | `src/data/tool-versions.json` — the version of every tool, and the sums of the installers |
| The version of the project is written in many places | `src/data/version-sources.json` — one list, read by the gate and by the writer |

Two checks of the Scorecard cannot be closed by the project alone: the
review of the changes and the number of the organizations that take
part in the work. They are closed by the people.

## CI on GitHub and GitVerse

Both remotes are first-class: `origin` (GitHub) and `gitverse` (GitVerse, SSH).
Push with `git push origin main && git push gitverse main`.

### What the workflows do

| Workflow | What runs | Notes |
|---|---|---|
| `test.yml` | `tests/run_tests.sh --section unit / integration / e2e` + python tests | The master runner adds the privilege sandbox (PATH shims for `sudo`/`apt-get`/`gpg`/…) and a per-test timeout, so a hanging test fails loudly instead of blocking the job. |
| `lint.yml` / `shellcheck.yml` | ShellCheck at **severity=error** over modules/tests/tracked shell files | Install is portable: preinstalled binary → apt → `pip --break-system-packages` → dedicated venv (PEP 668 images). |
| `security.yml` | Trivy CRITICAL/HIGH on the repo and `package-lock.json` | Dev-only transitive advisories are pinned through `overrides` in `package.json` (path-scoped when two major lines are involved). |
| `docs.yml` | `mkdocs build --strict` + GitHub Pages deploy | Pages status must be `built`; the published H1 must match the canonical version. |
| `build.yml` | `bun build --compile` of the GUI | |

### Pre-push checklist

```bash
bash tests/run_tests.sh                 # the whole suite
bash scripts/check-doc-counts.sh        # the prose states what, never how much
bash scripts/check-docs-parity.sh       # EN/RU pairs complete
bash scripts/check-version-consistency.sh  # every place carries the same version
bash scripts/update-platform-manifest.sh --check   # machine-readable inventory == code
bash scripts/audit-module-reachability.sh --baseline src/data/dead-modules.baseline
bash scripts/check-action-pinning.sh    # every action is pinned to a commit that is there
shellcheck -S error $(git ls-files '*.sh')
```

### The release of the project

The release is the tag. The tag says which version is released, and
the tree of the tag says what that version is. The pipeline of the
project makes the release when the tag appears.

The version of the project lives in many places, and the list of the
places is one file — `src/data/version-sources.json`. The program of
the list writes the version in every place of it, and the gate that
says that the places agree reads the same file, so neither of them can
forget a place.

To raise the version:

```bash
bash scripts/bump-version.sh 16.2.0 --commit
```

The raise is a commit like any other: it goes through the checks of the
project and it is merged like any other. The release is made afterwards,
from the commit that carries the version.

The program of the release used to make the commit of the version
itself, and the branch of the project refused that commit: the branch
asks for the checks of the project, and the checks of the commit that
the program made had not run yet. That is why the release is made from
the tag now, and why the tag is the only thing that the pipeline
pushes.

To prepare a release by hand and check that it will be a good one:

```bash
bash dev.sh release
```

It makes the tag of the version that the tree carries, builds the
archive that a person installs, and writes the sum of it. It refuses
to prepare a release whose places do not agree about the version.

The release of the project carries the archive, the sum of it, the
signature of it and the list of the files of it (the SBOM). The
signature is a signature without a key that anyone can read — the
identity of the signer is the identity of the workflow of the project,
and the person who installs checks it with the program of the
signature:

```bash
cosign verify-blob \
  --certificate "opencode_initializer-${VERSION}.tar.gz.pem" \
  --signature "opencode_initializer-${VERSION}.tar.gz.sig" \
  --certificate-identity-regexp ".*" \
  --certificate-oidc-issuer-regexp ".*" \
  "opencode_initializer-${VERSION}.tar.gz"
```

The release is made by the pipeline of the project, and it is made
again when the files of it are not there — the check is on the files
of the release and not on the tag: a release without the files of the
release is not a release.

### The protection of the branch

The branch `main` is protected: the checks of the project are required
before a change lands, the branch is not rewritable, the history is
linear, and the branch is not deleted.

The review of a person is asked for, and the rights of the owner of
the repository are not held back by the protection: the repository is
worked on by one person, and a protection that nobody but the owner of
the repository can satisfy is a protection that blocks the work. The
checks of the project are what holds the change back — they run on
every push, and they have to be green.

Every branch of the repository is protected the same way, so a branch
that is not `main` is not a way around the checks.

The protection is a setting of the mirror of the project, and a setting
is not in the tree of the project. It is read with:

```bash
gh api repos/AlexanderNarbaev/opencode_initializer/branches/main/protection \
  --jq '{checks: (.required_status_checks.checks | length), strict: .required_status_checks.strict}'
```

The checks that are required are the checks of the project: the build,
the analysis of the code, the gates of the consistency, the scan of the
security, the check of the shell and the suite. The check of the
licence of the contributions is not one of them: it runs on a pull
request, and the branch never takes a pull request.

### GitVerse specifics

- GitVerse Actions runs the same workflows on an `act`-based container
  (`gitverse/runner-image:ubuntu-latest`). It does **not** preinstall
  `shellcheck`, and `pip install --user` is blocked by PEP 668 — the install
  step in both lint workflows handles that.
- Containers there often run as **root**; tests that rely on permission denial
  (e.g. `chmod 000` + `cat`) skip themselves when `id -u` is 0, and the test job
  exports `OPENCODE_ALLOW_ROOT=1` because `setup.sh` refuses to run as root
  otherwise (a human running `sudo bash setup.sh` still gets the guard).
- Tests must not read captured output through early-exit pipelines
  (`echo "$VAR" | grep -q`, `printf '%s' "$VAR" | grep -q`): under `pipefail`
  the producer dies of SIGPIPE and the assertion flips at random. Use
  `grep -q PATTERN <<< "$VAR"`; `tests/unit/test_pipefail_sigpipe.sh` ratchets it.
- Public API (verified 2026-10-26): base `https://api.gitverse.ru` (no `/api/v1`
  prefix), headers `Authorization: Bearer <token>` and
  `Accept: application/vnd.gitverse.object+json;version=1`. Examples:

```bash
curl -s -H "Authorization: Bearer $GITVERSE_TOKEN" \
     -H "Accept: application/vnd.gitverse.object+json;version=1" \
     https://api.gitverse.ru/user

curl -s -H "Authorization: Bearer $GITVERSE_TOKEN" \
     -H "Accept: application/vnd.gitverse.object+json;version=1" \
     https://api.gitverse.ru/repos/AlexandrNarbaev/opencode_initializer/actions/runs

# job log (plain text)
curl -s -H "Authorization: Bearer $GITVERSE_TOKEN" \
     -H "Accept: application/vnd.gitverse.object+json;version=1" \
     https://api.gitverse.ru/repos/AlexandrNarbaev/opencode_initializer/actions/jobs/<job_id>/logs
```

- GitVerse CI is advisory for merges; GitHub is the authoritative gate.
- Pages deployment is GitHub-only by design: the `upload-pages-artifact` and
  `deploy-pages` steps are guarded by `github.server_url == 'https://github.com'`,
  and GitVerse publishes through its own `build-and-deploy-pages` workflow.
  The MkDocs **build** still runs on every mirror push, so a broken docs tree
  fails there too.
- As of 2026-10-28 the full `test.yml` matrix (unit, integration, python, e2e,
  container, benchmarks) is green on both remotes; see the run history on
  either repository.
