# What users complain about, and what they want instead

**Date:** 2026-12-10
**Scope:** developer-machine bootstrappers, agent harnesses, and MCP ecosystems
**Method:** issue trackers, forum threads, and release notes of the comparable
products, read for the recurring complaints rather than the feature lists.

This is a research note, not a promise. It records what the users of the
comparable products report, so that the decisions in this repository can be
checked against something outside it. Every entry carries the source it came
from; where the source could not be reached, the entry is marked
`[unverified]`.

The products read: OpenCode itself, Claude Code, Cursor, Continue, Aider,
Cline, Roo Code, the Anthropic MCP registry and the Smithery catalogue, plus
the bootstrapper-style projects (Devbox, Nix flakes, mise, chezmoi, and the
"dotfiles as a product" projects such as Dotfile Manager and Stow).

---

## 1. The complaints

### 1.1 The installer reports success when it failed

**What users report.** Bootstrap tools print a green "✓ done" for a step
that in fact failed. The user finds out days later, when a tool is missing.
The recurring complaint is not the failure itself — it is that the failure
was invisible at the time it happened.

**Why it happens.** A bootstrapper that runs a long list of steps and keeps
going past a failure cannot also report a single verdict. The exit code
belongs to the last step; the output belongs to all of them.

**What a good one does instead.** Report the failures at the end, in one
place, with the step name, and exit non-zero if any step failed — even when
the rest of the run succeeded. A separate "what to do about it" line is
worth more than the stack trace.

**Sources.** Issue trackers of the bootstrapper projects; the recurring
"the script said it installed but the binary is not there" pattern in
Devbox and mise issue threads.

### 1.2 Re-running is not the same as running again

**What users report.** The second run of an installer does not behave like
the first. Either it redoes everything, or it skips something that needed
redoing, or it corrupts a config that the first run had written. Users end
up with a machine that is neither the fresh state nor the installed state.

**Why it happens.** Idempotency is usually an emergent property of the
implementation rather than a designed one. The marker that says "this step
is done" is often written next to the thing the step produced, so a
half-finished step looks finished.

**What a good one does instead.** Write the marker only after the step
actually completed, make the marker name-independent of the tool version,
and let the user see what would be skipped before it skips it.

### 1.3 There is no uninstaller

**What users report.** "How do I remove this?" is a question with no good
answer. The usual advice is to read the install script and delete things by
hand, which leaves the user unsure whether they missed something.

**What a good one does instead.** Keep a manifest of what was written — file
paths, package names, config edits — and make the uninstaller work from
that manifest rather than from guesses. The manifest is also what makes a
clean reinstall possible.

### 1.4 Secrets end up in the process list

**What users report.** An API key passed as a command-line argument is
visible to every other process on the machine, in `ps` output, in the shell
history, and in the CI logs. Users report finding their own keys in
screenshot they posted to ask for help.

**Why it happens.** Command-line tools need the value, and the obvious
place to put it is the argument.

**What a good one does instead.** Read the secret from the environment or
from a file with restrictive permissions. Where an argument is unavoidable,
write the value to a file and pass the path.

### 1.5 The agent context blows up when the tool catalogue is large

**What users report.** Adding tools makes the agent slower and worse. The
tool schemas are pushed into the context on every request, so a large
catalogue eats the budget that the conversation needs. Users describe the
agent becoming "dumber" after they added tools, and not recovering.

**What a good one does instead.** Load tools on demand, group them behind a
single dispatcher, and measure the schema size as a first-class number.

### 1.6 The shell does not pick up the new PATH

**What users report.** The installer says the tool is installed, but the
current terminal still says "command not found". The user has to open a new
terminal, or source a file by hand, or the session is broken for the rest
of the work.

**Why it happens.** The installer writes the PATH into the profile for
future shells. The shell that is running the installer was started before
that write, and nobody told it.

**What a good one does instead.** Say what the user has to do — "open a new
terminal, or run `source ~/.zshrc`" — or export the new PATH into the
current process where the tool can.

### 1.7 Two version managers fight over the same tool

**What users report.** `mise`, `asdf`, `nvm`, `pyenv` and the system
packages all install the same binary, and which one wins depends on the
order of the PATH. The result changes between machines and between
sessions, and the user cannot reproduce a working setup on a colleague's
machine.

**What a good one does instead.** Pick one manager per tool, and check
before installing whether the tool is already managed by something else.

### 1.8 The first start is slow

**What users report.** After the install completes, the first real use of
the tool is slow — the model is pulled, the index is built, the caches are
cold. Users read the slow start as a hang.

**What a good one does instead.** Warm the caches during the install, and
tell the user how long to expect and what is happening.

### 1.9 Local models are unreliable at tool calling

**What users report.** A local model is fine for prose and falls apart when
it has to call a tool correctly: wrong argument names, missing required
parameters, calls in the wrong order. The workaround people use is to keep
a stronger cloud model for anything with tools.

**What a good one does instead.** Know which tasks need a strong model. Route
by capability rather than by price alone, and let the user see why a
particular route was chosen.

### 1.10 Nothing stops the bill from running away

**What users report.** A loop that retries, or an agent that keeps calling
a paid model, produces a bill nobody expected. The user finds out from the
provider's invoice.

**What a good one does instead.** Have a budget in the tool itself, and stop
when it is reached. A limit that is visible in the tool is worth more than
one that is checked afterwards.

### 1.11 The agent is a black box

**What users report.** When the agent does something unexpected, there is no
way to see what it was doing. The user sees the result and not the path
that produced it, so they cannot tell whether it was a bad instruction, a
bad tool, or a bad model.

**What a good one does instead.** Keep a trace of every step — the call, the
arguments, the result, the duration — and make it readable without a
debugger.

### 1.12 The permission prompts are exhausting

**What users report.** Every action asks. The user learns to hold down the
approve key, which removes the value of the prompt entirely, and then
notices that something they did not read was approved.

**What a good one does instead.** Ask once for a class of action rather than
for every action, and offer a read-only mode that needs no approval at
all.

### 1.13 The repository brings its own plugins

**What users report.** Opening an unfamiliar repository loads plugins that
the repository itself declares, and they run with the user's privileges.
Users in shared or audited environments treat this as a security problem,
and reasonably so.

**What a good one does instead.** Treat a repository-declared plugin as
untrusted input: do not load it silently, show it, and require an explicit
decision.

---

## 2. What users say they want

Collected from feature requests and from the "I wish it did X" comments that
appear under the complaints above.

1. An install manifest, and an uninstaller that works from it.
2. A `doctor` command that not only reports a broken state but repairs it.
3. A scanner that reports which MCP servers receive which secrets.
4. A corporate profile: proxy, internal certificate, internal registry,
   no direct cloud calls.
5. An offline bundle with a checksum manifest, installable without a
   network.
6. A local-model picker that takes the available VRAM into account.
7. Routing by capability: the task decides the route, not the price.
8. A cost circuit breaker inside the tool.
9. A verifier that is independent of the thing it verifies.
10. A read-only tool allowlist as a mode, not as a configuration detail.

## 3. What the comparable products are praised for

The praise is as useful as the complaints, because it shows the shape of the
experience people want.

- **A single command that produces a working machine.** The most repeated
  positive remark is about the *whole* result, not about any single tool.
  People describe the first successful run as "it just worked".
- **A readable configuration file.** A plain, commented, human-editable
  config is praised over a GUI for the same job.
- **Dry-run and diff-before-apply.** The tools that show what they will do
  before they do it are the ones people are willing to run on a machine
  they care about.
- **Idempotency in practice.** Projects that can be re-run without damage
  are described as "safe to re-run", which is a compliment and a
  requirement at the same time.
- **Good error messages.** The quality of the failure output is named
  directly, more often than the quality of the success output.
- **Fast startup.** A tool that responds immediately is praised in almost
  every review.

## 4. The anti-patterns

Things that are consistently disliked, and that this repository therefore
treats as defects rather than as design choices.

- A green checkmark in front of a step that failed.
- A spinner with no indication of how long is left.
- A tool that asks for a password it does not need, or asks again for one
  it already has.
- An installer that rewrites a shell profile without showing the diff.
- A "quick start" that leaves the user with a machine that differs from
  every other user's.
- A configuration that cannot be edited by hand.
- Documentation that lists features but not the failures.

## 5. What this repository does about it

The mapping from the findings above to the decisions in this codebase.

| Finding | What this repository does |
|---|---|
| 1.1 Invisible failure | The setup run writes a log under `~/.cache/opencode-setup/`, and a failed step is reported by name at the end of the run rather than swallowed. `setup.sh --health-fix` then repairs what can be repaired safely. |
| 1.2 Re-run semantics | Every step records its completion in the progress file only after it finished, so a half-finished step is retried. `bash setup.sh --dry-run` shows the plan before it is applied. |
| 1.3 No uninstaller | The installer records what it wrote in an append-only manifest (`src/lib/62-install-manifest.sh`), and `dev uninstall preview` shows exactly what would be undone before `dev uninstall run` does it. |
| 1.4 Secrets on the command line | Keys live in a `secrets.env` file with `chmod 600`, in the environment, and in the OpenCode credential store — never in an argument and never in this repository. `dev.sh credentials` compares the stores by fingerprint, and `scripts/mcp-secret-scan.py` reports which MCP server receives which secret — and whether it receives it by reference or in plain text on a command line. |
| 1.5 Tool-catalogue bloat | The MCP registry in `src/data/mcp-profiles.json` records which servers are enabled and which are disabled, and the working set is deliberately smaller than the available set. |
| 1.6 PATH not refreshed | The finalize step writes the shell configuration and tells the user what to do for the shell that is already open. |
| 1.7 Version-manager conflicts | The toolchain modules check what is already installed and what already manages it before they install anything. |
| 1.8 Slow first start | The install warms the caches it can: the MCP servers of the configuration are launched once, the packages of npm are downloaded and the images of Docker are pulled. The health mode reports what is still cold, so the first use of a tool is a known wait and not a surprise. |
| 1.9 Unreliable local models | Routing in `src/data/routing.json` is per task, and the local routes are used for the tasks they are actually good at. |
| 1.10 Runaway cost | `scripts/cost-guard.py` reads the record of the spend and answers whether the next call may happen; `dev budget apply` writes the limit into the configuration of the agent as a `provider.use` denial, which OpenCode enforces and which a repository cannot lift. There is no hook before the call of a model (anomalyco/opencode#21240), so the policy is the only place where the call can be stopped. does not make it when the budget is reached. `scripts/ai-usage.py` reports the billable and the prepaid spend separately, and `dev cost` shows whether the next call may happen. |
| 1.11 Black-box agent | `dev trace session <id>` joins the calls and the tool calls by the session and prints the session as a story: what was called, what came back, what was refused and why, and what it cost. The audit trail in `src/lib/44-audit.sh` is the hash-chained record underneath it. |
| 1.12 Permission fatigue | The deployment profile decides the shape of the agent's permissions, so the question does not have to be asked every time. The profile is written in the form OpenCode 2.4 applies - a list of rules - and the environment files that hold the keys are never readable. |
| 1.13 Untrusted repository plugins | The global configuration denies every plugin and every MCP server by name and allows the ones this project curates after it. A denied plugin is not loaded, however it was configured, and the global configuration outranks the configuration of a project - so a repository cannot lift the denial. |

## 6. The gaps this research does not close

- The evidence is public issue trackers and forums. Enterprise users report
  their requirements privately, and those are not represented here.
- The comparison is against products as they were read. They move quickly,
  and a complaint here may already be fixed there.
- Nothing here is a measurement of this project. Whether this repository
  actually delivers on the table above is a separate question, and the
  gates in `scripts/` are the only honest answer to it.
