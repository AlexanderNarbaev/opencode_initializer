## [Unreleased]

## [17.1.0] — 2026-12-28

### AIPDLC W10 · Linux x86-64

[Скачать ZIP](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip) · [SHA-256](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip.sha256)

Распакуйте ZIP в пустой каталог и откройте `README.ru.md`. Для первого запуска не нужны сеть, аккаунт модели или установка среды. Корпоративные протоколы остаются на площадке.

- Run the offline pilot and compare dated catalog observations in a browser.
- Test PostgreSQL identity binding, concurrent publication, recovery and role revocation.
- Preserve required context, replay routing decisions and review the cost of retries, mentoring and escaped defects.
- Import authorized Jira, YouTrack, JUnit and Prometheus exports tied to a revision. Check sensitive paths before delivery.
- Exercise replanning and confirmed learning in kind. Human decisions remain separate from automated checks.

The owner accepted the verified local W10 scope at `b5f0e82387fb`. External deployment, production approval, model ranking and return on investment remain open.

## Earlier development history

### Features

* **model-derived limits:** `scripts/model-limits.py` reads the models.dev catalog and reconciles `src/data/routing.json`. `sync` rewrote 16 values: `context` corrected from hand-typed numbers (e.g. deepseek-v4-pro 1000000 -> 1048576, minimax 512000 -> 1000000) and `max_output_tokens` added for 13 models; `output` (the price field) is never touched; local-only models (ollama tags, groq) stay as explicit overrides. `check` fails on drift. Verified offline with `tests/fixtures/models-dev.fixture.json` and live against the catalog.
* **agentic service stack:** `deploy/agentic-stack/docker-compose.yml` (qdrant v1.20.0, postgres 17, redis 7, memorylayer, optional chromadb) — loopback-only, `no-new-privileges`, CPU/RAM caps, healthchecks, log rotation; `scripts/stack.sh` manages the services in both "adopted" (existing `opencode-*` containers) and compose modes. Live on this machine: qdrant 1.20.0, postgres 17.11, redis, memorylayer (healthy).
* **new MCP servers wired and connected:** `qdrant` (`mcp-server-qdrant`, collection `opencode-memory`), `postgres` (`@modelcontextprotocol/server-postgres`), `codegraph` (`@colbymchenry/codegraph serve --mcp`) — all three confirmed by `mcp connected` in the runtime log.
* **LSP servers:** ten explicit servers with absolute commands (typescript, pyright, gopls, bash, yaml, json, css, html, dockerfile, markdown); `install-agentic-stack.sh` step 10 installs the bun packages plus `gopls`, and verification counts the binaries. `opencode debug config` confirms all ten are in the effective config.
* **dead code removed:** the 64 quarantined modules and their 19 tests/benchmarks are deleted; `src/data/removed-modules.json` records each module with its last commit for recovery. `src/lib` is 97 modules, 97 reachable, 0 dead.
* **tests:** `tests/unit/test_model_limits.sh` (16) and `tests/unit/test_deploy_stack.sh` (30).

* **slash commands (v2):** `src/commands/{plan,review,test,commit}.md` shipped and installed to `~/.config/opencode/command/` by installer step 9. The three inherited commands (`/devcontainer`, `/workspaces`, `/worktree`) called tools from the v1 `opencode-devcontainers` plugin, which does not load on 2.1.4, and were retired to the recovery dir. Verified live: `opencode run "/plan ..."` expands the template and runs under the read-only `plan` agent.
* **tests:** `tests/unit/test_commands.sh` (23 assertions: frontmatter, primary-agent rule, non-empty template, no references to non-existent v2 tools, installer wiring).
* **governance plugin (v2):** `src/plugins/governance.js` restores for OpenCode 2.1.4 what the v1 hooks only stubbed — `~/.config/opencode/hooks/10-pii-check.sh` and `50-audit-log.sh` printed "no module" and did nothing. The plugin implements the real v2 API (`export default { id, setup(ctx) }`, `ctx.tool.hook("execute.before"/"execute.after")`, `ctx.event.subscribe()`): SHA-256 hash-chained audit in `~/.cache/opencode/audit/audit.jsonl`, secret/PII redaction before anything is written, and a dangerous-command guard (`rm -rf /`, `mkfs`, raw disk writes, force-push to main) with `OPENCODE_GOVERNANCE=off` / `OPENCODE_GOVERNANCE_BLOCK=off` switches. Verified live: a real session produced `plugin.load → tool.execute.before → tool.execute.after` with a valid hash chain.
* **installer:** `scripts/install-agentic-stack.sh` gained step 8 (governance plugin install + `node --check`), so `--check` now verifies the plugin too.
* **quarantine:** 64 modules that no entrypoint could reach moved to `src/lib/experimental/` with a README that documents why and how to revive them. `src/lib` is now **97 modules, 97 reachable, 0 dead**; `src/data/dead-modules.baseline` is intentionally empty, so CI fails on the first NEW unreachable module. 76 test/benchmark references were rewritten to the new path.
* **tests:** `tests/unit/test_governance_plugin.sh` (32 assertions: redaction, dangerous-command verdicts, hash chain, v2 hook registration, event subscription, cleanup, disable switch).

* **orchestrator:** `setup.sh --agentic` installs the OpenCode v2 stack through `scripts/install-agentic-stack.sh`; `--agentic-check` verifies it. `--dry-run` became a modifier instead of a mode, so `--agentic --dry-run` plans instead of silently falling through to the full bootstrap.
* **cli:** `dev stack check|install|plan|template` — the v2 stack from the post-install CLI; `dev marketplace list|json|check|search` — curated plugin/MCP/skill registries (`src/data/marketplaces.json`): OpenCode ecosystem, official MCP Registry, Smithery, anthropics/skills, skills.sh and the npm search API. `check` probes every URL, `search` queries live npm for `opencode-plugin*`.
* **agents:** global config gains two subagents — `reviewer` (diff review with BLOCKER/MAJOR/MINOR findings) and `docs` (EN/RU documentation) — in the live config, the template and the repo config.
* **dead-code ratchet:** `scripts/audit-module-reachability.sh` walks the real reference graph from `setup.sh`, `dev.sh`, `src/modes/*` and `scripts/*`; reports 97 reachable / 64 dead / 60 dead-but-tested and supports `--json`, `--strict` and `--baseline`. `src/data/dead-modules.baseline` freezes the current set and `.github/workflows/lint.yml` now fails only when a NEW unreachable module appears.
* **data:** `plugins.json` records the empirically verified V2 plugin set (`channels.v2.status = verified-partial`, binary 2.1.4) instead of `blocked-no-community-plugins`.
* **tests:** `tests/unit/test_module_reachability.sh` (13 assertions) and `tests/unit/test_marketplace.sh` (16 assertions).

* **stack:** `scripts/install-agentic-stack.sh` — idempotent installer/verifier for the OpenCode **v2.1.4** agentic stack: npm global prefix, Bun, uv, six Bun-installed MCP servers (filesystem/memory/sequential-thinking/context7/playwright/chrome-devtools), three uv-installed MCP servers (git/fetch/time), 43 global skills, and the rendered global config. `--check` is hermetic (no writes, no npm invocation), `--dry-run` prints the plan and exits 0 without changes.
* **stack:** `src/data/opencode.global.template.json` — canonical global config template (`__HOME__`-parameterized) with the verified V2 shape: flat `mcp` map, flat `plugin` array, `enabled_providers` limited to the authenticated providers (`opencode-go`, `minimax-coding-plan`, `minimax`, `xiaomi-token-plan-sgp`, `opencode`), six agents, compaction policy.
* **config:** V2 compatibility is now empirical, not assumed: plugins that actually load on 2.1.4 are `@tarquinen/opencode-dcp`, `opencode-token-tracker`, `opencode-auto-fallback`, `opencode-supermemory`, `opencode-swarm`, `opencode-goal-plugin`, `opencode-orchestrator`; the V1-only set (`opencode-codegraph`, `opencode-vibeguard`, `opencode-devcontainers`, `opencode-scheduler`, `opencode-background-agents`, `opencode-conductor`, `opencode-zellij-namer`, `opencode-websearch-cited`, `opencode-daytona`) fails with `Plugin must export a default definition with an id and an effect or setup function` and is removed from the live configs. Documented in `AGENTS.md`.
* **config:** working MCP set is `context7`, `sequential-thinking`, `memory`, `git`, `time`, `grep` (remote) and `chrome-devtools`; `filesystem`/`fetch`/`playwright` are disabled as duplicates of builtin tools (context economy), `github`/`brave-search`/`notion`/`sentry` pending credentials, `sqlite` disabled because the upstream Python server is incompatible with the current MCP SDK (`Server has no attribute list_resources`).
* **gates:** `scripts/check-version-consistency.sh` — one canonical version (from `package.json`) enforced across `.version`, `SCRIPT_VERSION`, `pyproject.toml`, `apm.yml`, `CLI_VERSION`, the `setup.sh` header and the README/docs H1; wired into `lint.yml` and the pre-commit config.
* **tests:** `tests/unit/test_agentic_stack_installer.sh` (18 assertions) — template validity, `--check` hermeticity, `--dry-run` contract, version-gate agreement.

### Added

* **The order of the work is in the cluster too.** The order is read out
  of the tasks every time it is asked for, and the order is the priority:
  the smaller the priority, the earlier the task is taken. The person of
  the machine changes the priority of one task, and every task that was
  behind it comes one place closer — at once, without anybody asking the
  cluster to change anything.

  The place of the task in the order and the walls it waits for are in
  the state of the task, and the walls that fell are not walls any more.

* **The person confirms a lesson where it was written down.** The lessons
  of the cluster are the lessons of the machine, and a person may
  confirm a lesson in the cluster: the state of the lesson is written
  through the subresource of the status, and the rule of the lesson
  reaches the checks of the next task.

  The rules of the machine travel with the checks: the operator reads
  them from the lessons of the cluster and gives them to the pod of the
  checks. A rule that a person confirmed after the operator started is a
  rule that the cluster applies.

* **The lesson that a person confirmed is applied, and not only written
  down.** The rule of the lesson names a check of the project, and the
  check runs with every verdict. A rule that cannot be run is a rule that
  is not applied, and a lesson that is not applied is a lesson that was
  written down and forgot.

  The cycle of the machine is closed:

  ```
  incident → the lesson is proposed → a person confirms it
            → the rule of the lesson names a check
            → the check runs with every verdict
            → the violation of the rule is a red verdict again
  ```

* **The task may come from an issue of the project on GitHub.** The
  person names the issue, and the task is the issue: its title, its text
  and the lines of it that are marked. The work of the machine begins
  where the work of the person is written down.

* **The memory travels on its own.** The memory is one memory, and the
  two places that hold it are the machine of the person and the cluster.
  The timer travels the lessons every hour, so that the person does not
  have to remember to.

  The timer is not installed where there is no cluster to travel to: a
  timer that fails every hour is a timer that fills the journal of the
  machine with failures.

* **The forecast says how wide the history is around it.** The middle of
  the history is the forecast, and the range is the spread of the history
  around it. The person is told the spread, because a forecast without a
  spread is a promise that the machine cannot keep — and a person who was
  told only the middle would believe that the work always takes exactly
  that long.

* **The state of the machine says what the memory of the cluster holds.**
  The memory is one memory, and the person has to see both of the places
  that hold it — otherwise the person does not know whether the lesson
  they confirmed is in the cluster or only here.

* **The task of the cluster can be verified from the machine.** The person
  asks "is the work of that task good enough" about a task that the
  cluster holds, and the answer comes from the cluster — not from a file
  that may name another task.

* **The state of the machine says what the cluster holds.** The machine
  has one memory and two places, and the person has to see both: the work
  of the machine of the person and the work of the cluster.

  The cluster that is not there is said and is not an error — a person
  who works without a cluster is not broken.

* **The images of the machine are published in the registry of the
  project.** The image of the operator of the cluster and the image of
  the agent of a task are pushed to the registry of the project, so that
  a person who installs the operator of a real cluster does not build
  it — the image is pulled, and the manifests are applied.

  The image of the release is the image of that release, and the image
  of the main branch moves.

* **The gate says that the servers of the tools are there.** The
  configuration of the agent names the servers of the tools, and the
  machine asks them. A configuration that names a program that is not
  there is a configuration that promises something the machine cannot
  keep: the agent asks the server and gets nothing, and the person
  learns about it from the log of the agent.

  The gate reads the configuration of the machine and the template of
  the project — a template that names a program that nothing installs is
  a template that makes the machine wrong. This is the second time that
  a server of the configuration was not there; the gate says it before
  the person does.

* **The work of the machine comes from the issues of the project on
  GitHub.** The server of the tools that talks to GitHub is installed
  from the archive of its release and checked against the sum of that
  archive — the version and the sum are named in the registry of the
  tools of the project.

  The configuration of the agent pointed at a server that nothing
  installed, so the server was never there and the source of the work
  was a plan that named nothing.

  The tracker names the text of the issue the body and the number of the
  issue the number, and the contract of the task calls the text the
  description and the identity the id. The translation happens in one
  place, and the task that comes out of the tracker is a task of the
  contract: its acceptance is the lines of the issue that are marked.

  The token of the person is taken from the command line of GitHub and
  given to the server in its environment. The token is not printed and
  it is not written anywhere.

* **The memory of the machine travels to the cluster with one key.** The
  lessons that a person confirmed on the machine are the lessons of the
  cluster as well, and the person presses one key to send them there.
  The memory is one memory, and the places that hold it are two.

  The panel of the terminal asks the core of the system to do the work:
  the panel does not talk to the cluster itself — a second way to change
  the memory of the machine is a second way that does not check
  anything.

* **The plan says why every task is where it is.** The order of the work
  is read out of the tasks every time it is asked for, and the person of
  the machine changes the priority at any moment. The person has to be
  able to see why the order is the order it is: the priority is the
  order, the walls are the waits, and the forecast is what the history
  of the machine says.

  A plan that cannot be explained is a plan that cannot be trusted.

* **One place where the person of the machine sees the state of the
  machine.** The command `dev aipdlc status` says what is going to be
  done, what the machine learned, what waits for a person, what went
  wrong, and the rules the machine works by — and it says how to
  confirm a lesson that waits.

  The command reads the registry and it does not change it: the state
  is read, and a reading that changes what it reads is not a reading.

* **The operator says what it did, in the events of the cluster.** The
  events are what a person reads with `kubectl describe`: the events say
  what happened to the task, in the words of the operator, and not only
  in the log of the pod — which is gone when the pod is gone.

* **The panel of the web shows what went wrong and what the machine does
  about it.** The incidents are the things that went wrong, and the
  checklist is what the machine does because of them. The panel shows
  both: a person who sees the incident and does not see the rule cannot
  say whether the machine learned anything.

  The three routes of the machine that the panel did not read — the
  tasks, the incidents and the checklist — are read now.

* **The contracts and the core are checked for speaking the same
  shapes.** The shape of a thing is written twice — in the contract and
  in the core — and the two are written by hand, so they drift. A shape
  that drifted is a shape that one of the two sides does not read: the
  panel writes a task that the core does not understand, and the error
  is found by the person whose work stopped.

* **The tree of the project holds nothing that the rules forbid.** The
  registry of the rules was there and nothing read it — the file named
  what is not to be in the tree, and nothing checked the tree.

  The rules were calibrated before they were used: they named dangers
  so wide that they found every danger of the project in the notes of
  the release and in the comments of the code. A rule that cannot be
  met without forbidding the work of the machine is a rule that is
  turned off, and a rule that is turned off is not a rule.

  The gate reads the code and not the text about the code, and it reads
  the places that are allowed — the installer gives the person of the
  machine the rights of the Docker group on purpose.

* **The work of the machine is measured, and the measurement says what it
  does not know.** The registry of the scenarios says what is measured
  and how much every measurement weighs; the runner says what the
  measurements are, at this moment, in the state of the machine.

  A metric that cannot be measured is not a zero: the machine without
  incidents has no incident-to-lesson rate, and a score that says zero
  would say that the machine never learned — which is not the same as
  saying that there was nothing to learn from.

  The runner reads the state and does not change it: the evaluation is a
  reading, and a reading that changes what it reads is not a reading.

* **The person confirms a lesson from the panel of the web.** The
  buttons are only on the lessons that wait for a person, and the person
  is asked for their name: a lesson that nobody confirmed is a guess,
  and the name of the person who confirmed it is part of the lesson.

  The panel does not write the registry itself: the tool of the registry
  does it, and the tool checks the answer. A panel that writes the
  registry directly is a second way to change the memory of the machine,
  and the second way does not check anything.

* **The image of the operator of the cluster travels with the release.**
  The operator of a real cluster can be started without building it: the
  image is loaded into the cluster and the manifests are applied.

  The image is inside the archive of the release, and the archive is
  signed. The sum of the image is beside it, for the person who loads it
  into a cluster.

* **The panel of the terminal shows the lessons of the machine.** The
  lessons that a person confirmed and the lessons that wait for a person
  are told apart: a candidate is a guess, and the person of the machine
  has to see which of the two they are looking at.

  The panel also finds the tree of the project again. The panel is
  started from anywhere — from the home of the person, from the
  directory of a temporary file — and the tree of the project is where
  the panel was built. The name of the tree is read from the
  configuration of the machine.

* **The packages of the image are fetched by their archive and checked
  against its sum.** The name of a package is a name that moves, and the
  archive of the package is the program that runs on the machine. The
  sum of the archive is checked before the archive is unpacked.

  The same holds for the harness of the agent: it is fetched by its
  archive, the archive is checked against the sum that the registry of
  the tools holds, and only then it is installed.

* **The pins of the images are checked for being current.** The images
  of the project are pinned by their hashes: a name of an image is a name
  that moves, and the image of the build is the program that builds the
  tree.

  A pin that is old is not a pin that is wrong — it is a pin that stops
  the build. The build of the image fails with the message of the
  checksum, and the person who reads it does not know that the pin moved
  and not the tree. The gate compares the pin with the sum that the team
  of Rust publishes, and it says which of the two it is.

* **The resources of a task go with the task.** A task that is deleted
  and leaves its job behind is a task whose agent keeps working for a
  task that is not there. The job of the task and the job of the checks
  of the task are deleted with it, and the mark of the operator is
  taken off the task.

* **The operator hears about the pods that died with their node.** The
  controller hears about the tasks that are changed, and it did not hear
  about the pods that were killed. A pod that was killed with its node
  is a task that waits for ever: the job of the task is there and nothing
  is running in it.

  The webhook of the operator says to the cluster that the pod of the
  agent may be started again, and the job tries again.

* **The machine reaches the sources of the work through the protocol of
  the tools.** The client of the servers of tools is written in the
  project and not taken from a library: the machine of the person may
  have no network and no registry, and the protocol is a small part of
  it — the hello, the list of the tools, the call of one of them.

  The answer of the source is checked against the contract of the task
  before it is written down: a task that does not fit is a guess of the
  source, and a guess does not enter the registry of the work.

  The server of the example source is in the project: it answers with
  the tasks of the contract, and it shows what a tracker of the issues
  has to answer.

* **The agent of a task runs without the rights of the root of the
  cluster.** The pod of the agent may not raise its rights, may not write
  outside its own temporary directory, may not use the rights of the
  kernel that the container would have by default, and runs as a person
  who is not the root. The tree of the project in the image belongs to
  that person, because a tree that belongs to the root is a tree the
  agent cannot read — and the checks that cannot read say nothing.

  Checked in a cluster of kind: the pod of the agent and the pod of the
  checks run under the hardened policy, seven checks answer with their
  details, and the verdict of the task is pass.

* **The images of the operator are pinned by their hash.** A name of an
  image is a name that moves, and the image of the build is the program
  that builds the tree. The packages of the images are named by their
  versions as well.

  The operator reads the log of the pod of the checks with a client of
  the cluster, and the client needs a shell — so the operator runs on the
  same small Debian as the agent, and not on the image without a shell.

* **The work of the machine comes from the sources.** A source of tasks
  is where the work comes from: the tracker of the issues, the tracker of
  the work, the queue of the builds. The source is one protocol and many
  systems — the machine asks the source for the tasks, and the source
  answers with tasks of the contract of the task.

  The sources are in the tree of the project: the list is the same on
  every machine, and every machine decides which of them are switched
  on. The person of the machine writes the tasks down, and that source is
  never switched off.

* **The panel of the terminal shows the plan of the work.** The plan
  comes from the core of the system, so the panel of the terminal, the
  panel of the web and the console show the same plan — they are the
  same program looking at the same registry.

  The tab of the plan is the last one: the tabs before it keep their
  numbers, and the person of the machine who learned them does not
  learn them again.

* **The operator of the cluster tells what it is doing.** The agent of a
  task is tried again when it fails: the agent is a program, and a
  program fails — it does not answer, the mirror is slow, the pod was
  killed. One failure is not a reason to say that the work cannot be
  done. The checks of the task are not tried again: the checks say what
  they said, and asking them again changes nothing.

  The operator serves the numbers of the machine: the tasks in every
  phase, the runs that were started, the verdicts that were made. The
  numbers are read with the other numbers of the cluster, and a metric
  that has no value is a metric that does not exist — the person of the
  machine asks a question and gets no answer, and no answer is not
  trusted.

* **The memory of the machine is one memory.** The lessons that a person
  confirmed on the machine of the person are the lessons of the cluster
  as well, and the lessons of the cluster are the lessons of the
  machine. The direction is chosen by the person who runs the command.

  Only the lessons that a person confirmed cross the border: a candidate
  is a guess, and a guess does not enter the registry of the lessons
  when it comes back. The person who confirmed the lesson travels with
  it — a lesson without the person who confirmed it is a guess in the
  cluster, and the memory of the machine would lose the lesson every
  time it crossed the border.

* **The verdict of the work is read out of the pod of the checks.**
  The pod of the checks answers with one marked line, and the line is
  the verdict with the answers of every check in it. The controller of
  the cluster reads that line from the log of the pod, and the person of
  the machine sees the same thing in the panel.

  A pod that said nothing did not verify anything, and the task is not
  done: a check that says nothing is not a check that passed. The
  controller says so instead of guessing.

  The image of the agent carries the tree of the project, because the
  checks of the task are the gates of the project and the gates read
  the tree they guard.

* **The system of the machine is described, and the decisions are
  written down.** The architecture of the system: the contracts, the
  core, the two executors and the memory. Two decisions are recorded —
  the language of the core and the place of the memory — and both say
  why the other way was not taken.

  The guide tells the story that the system exists for: a bug in the
  production, a lesson proposed out of it, a person who confirms it,
  and a checklist of the machine that grows by the item of the lesson.

* **The same work is the same work in both places.** The machine of the
  person and the cluster of the person are two places where the same
  work is done, and the work that comes out of it has to be the same: the
  same task, the same acceptance, the same verdict.

  The test runs one scenario in both places and compares what came out.
  A difference is not a warning — it is a failure: the two places are
  supposed to be one product.

* **The machine runs the work in the cluster.** The operator of the
  machine watches the tasks of the work and runs them: each task gets a
  pod of its own with the agent that the task names, and the status of
  the task says what came of it.

  The operator does not know how to do the work. It knows how to make a
  pod that does the work, and it knows how to say what came of it. The
  work itself is done by the same core of the system that does it on
  the machine of the person: the protocol of the run is the same in both
  places, and the lessons of the machine are the same lessons.

  The verdict of the work is made by the checks of the task, and the
  checks run in a pod of their own: the verdict is made by the machine
  and not by the model that did the work. A task whose checks could not
  be run is a task that is not done.

  The task waits for its walls in the cluster as it does on the
  machine, and the person of the machine pushes the task that matters
  forward by lowering its priority — and the operator re-plans the order
  at once.

* **The machine does the work of the machine.** The executor of a task
  gives the task to the harness of the machine — the one that knows the
  skills of the machine, the plugins of the machine and the memory of the
  machine — and collects what it leaves behind. The executor does not
  know how to do the work: it knows how to ask somebody who does.

  The task is told to the agent in the words of the person, and the
  acceptance of the task is told with it: the agent has to know what
  "done" means before it starts, and not after.

  The keys of the machine are read from the file where they are, and
  they are given to the agent under the names that the profile of the
  harness waits for: the key of the token plan of MiniMax has one name in
  the machine and another name in the profile. The keys are not printed
  and they are not written into the run — the run says what was done,
  and a key is not a part of it.

* **The panel shows what the machine will do and what it learned.** The
  person of the machine has to be able to see the order of the work and
  the lessons of the machine without leaving the panel: the order says
  which task waits for which, and the lessons say which are confirmed by
  a person and which are still guesses.

  The panel reads the plan from the core of the system and not from a
  second copy of the truth: the panel and the console cannot disagree,
  because they are the same program looking at the same registry.

* **The order of the work is read, not kept.** The core of the system is
  written in Go, and the order of the tasks is read out of them every time
  it is asked for. The priority of a task is the order, and the
  dependencies of a task are the walls: a change of the priority by the
  person of the machine is a change of the order at once, and nothing has
  to be recomputed by hand and nothing has to be kept in step.

  The plan says, for every task, why it is where it is — which wall it
  waits for — and a person who is told the order without the reasons
  cannot tell whether the order is right.

* **The verdict of the work is made by the checks.** The verifier runs
  the checks that the project already has — the gates that already run in
  the pipeline — and says what they said. The verdict is made by the
  machine and not by the model that did the work: the model says what it
  believes about its own work, and the checks say what is true about it.

  A check that was skipped says nothing: a machine that has no mirror has
  not failed anything, and a verdict that fails because a check could not
  run is a verdict that the person of the machine learns to ignore.

* **The machine keeps what it learned, and a person says that it may.**
  The system knows two things that the person of the machine does not have
  to keep in their head: what has to be done, and what the machine has
  learned from the things that went wrong.

  A lesson comes from an incident — a bug in the production, a failure of
  a check, a surprise of the person. The incident is read, and the
  sentence of what was not considered before is written down as a
  candidate. A candidate is a guess: it stays a guess until a person reads
  it and confirms it. Only then does it enter the registry of the
  lessons, and only then does the machine do something different next
  time: the checklist grows by the items of the lesson, the rules grow by
  the rules of the lesson, and the incident remembers the lesson it gave.

  The gate of the registry is in the pipeline: a lesson that nobody
  confirmed, a lesson that came from an incident that is not there, a
  task that waits for a task that is not there — the memory of the
  machine must not contradict itself.

* **The tasks of the work are a contract, and the order is read from
  them.** The contract of a task carries the priority, the walls and the
  checks. The order is read from the tasks every time it is asked for, so
  a change of the priority is a change of the order at once: the person
  of the machine pushes the task that matters forward, and the system
  takes it.

  The forecast of the work is what the history of the machine says. A
  machine with no history says that it has none: a number that is made up
  is worse than no number at all, because the person of the machine plans
  with it.

* **The release carries the file that says where it came from.** The
  provenance of the release is a file of the release now: it says which
  commit the archive was built from, which workflow built it, and which
  repository it belongs to. Without it the archive is a file on the
  internet; with it the file is the one that the project says it is.

* **The fuzzing of the project is a file of the project.** The
  continuous fuzzing of the project is the fuzzing of the reader of the
  configuration of the agent — the configuration is a file of the
  machine, and a file of the machine can hold anything. The file of the
  continuous fuzzing is the one the program of the continuous fuzzing
  looks for, and a project that has the fuzzing and does not have the
  file has a fuzzing that never runs.

  The file builds and runs the fuzzer of Go over the reader, and the
  inputs that the fuzzer found are kept in the tree of the project, so
  every commit plays them back.

* **The reader of the configuration of the agent is fuzzed.** The
  configuration is a file of the machine, and a file of the machine can
  hold anything — a comment that is not closed, a name that is not a
  name, a file that is not a file. The reader of the panel of the
  terminal must not fall over on any of them, and it is the reader a
  person opens when something does not work.

  The fuzzing ran for forty-five seconds — thirty-six million runs, four
  hundred and fifty-two inputs that the fuzzer found interesting — and
  the inputs are kept in the tree of the project, so every commit plays
  them back.

* **Both panels of the machine say what is wrong, and both of them
  say it the same way.** The program that finds the problems is one
  program now, and both panels ask it — the panel of the web and the
  panel of the terminal cannot disagree about the machine any more.

  The panel of the terminal had no such answer at all: it showed the
  state of the machine and never said what was wrong with it, and the
  person of the machine had to open the other panel to find out.

  The problems of the machine were also counted wrong: a server that
  the person turned off was a broken server, and a program that lives
  in a directory of the machine that the path of the session does not
  carry was a program that was not installed.

* **The size of the catalogue of the tools is measured by the
  diagnostics.** The complaint was "adding tools makes the agent slower
  and worse": the schema of every tool is pushed into the context of
  every request, and a large catalogue eats the budget that the
  conversation needs. The size was measured by a command that a person
  has to know about.

  The diagnostics say it now, as a number: how many servers the machine
  has and how many bytes their declarations are. The person of the
  machine has to know how large the catalogue is to decide whether to
  make it smaller.

* **The manager of a tool is named, and not guessed at.** `mise`,
  `asdf`, `nvm`, `pyenv` and the packages of the system all install the
  same program, and which one wins depends on the order of the PATH.
  The result changes between machines and between sessions, and the
  user cannot reproduce a working setup on a colleague's machine.

  The owner of a tool is read from the path of the program now, and the
  installer says so when the machine already has another manager for
  the tool the project installs.

* **The size of the catalogue of the tools is a number of its own.**
  Adding tools makes the agent slower and worse: the schema of every
  tool is pushed into the context of every request, and a large
  catalogue eats the budget that the conversation needs. The size of
  the catalogue was not measured at all.

  It is measured now: `dev context tools` counts the servers of the
  machine and the size of their declarations.

* **The keys of the providers are read from a file.** A key that is
  given as an argument is visible to every other process of the
  machine: it is in the list of the processes, in the history of the
  shell and in the log of the pipeline. The file of the keys is not.

* **The caches are warm when the installation ends.** A cold cache is
  not slow because the work is heavy - it is slow because the work is
  done at the moment the person needs the result. The same work done
  during the installation is invisible: the user is reading the summary
  of the steps, not waiting for the first call of the agent.

  The MCP servers of the configuration are launched once, the packages of
  npm are downloaded and the images of Docker are pulled. The health mode
  reports what is still cold, so the first use of a tool is a known wait
  and not a surprise.

* **The bundle carries uv as well.** The MCP servers that work without a
  network are the local ones, and they are launched through uvx - so
  without uv there are no local MCP servers at all on the machine
  without a network. uv is a single binary, which makes it the easiest
  thing on the list to carry.

  The MCP servers that come from npm are not installed on a machine
  without a network: npm asks the registry for the dependencies of a
  package, and the registry is not there.

* **The installer works on a machine that has never seen a network.**
  The offline bundle now carries a Python, a Node and an OpenCode, each
  verified against the checksum that the release published, and the
  installation on a machine without a network is the same installation.

  It was not. The bundle was created by copying the whole working
  tree, and the copy failed on a compiled cache file that could not be
  read - so the bundle was never created. The manifest listed itself,
  and the verification reported the bundle as corrupt. The archive was
  unpacked one directory too high, so the bundle was never where the
  rest of the run expected it. The Python of the bundle was looked for
  after the bundle was unpacked - and it was unpacked after the
  question "is there a Python" had been answered. The checksum of the
  OpenCode release was looked for a few lines ahead of the name of the
  asset, which is a few dozen lines behind it.

  The modes of the modules were "full", "reinit" and "update", so in
  the air-gap mode the modules did nothing - and the run said "done"
  for a step that had done nothing. The headless mode was a mode, so
  "--airgap --ci" cancelled the air-gap part: the bundle was never
  unpacked and the machine had no Python. The headless mode is a flag
  now, and can be combined with the others.

  A machine that is already root does not need sudo, and a sudo that is
  not installed failed the run over a package that was wanted, not
  needed. The escalation follows the machine now.

  The checks at the end of the run say "not applicable here" for the
  things a machine without a network cannot have, instead of counting
  them as missing - so the end of the run says something true.

  The installer also no longer stops on the first thing it cannot do:
  a package without a name, a variable that was never set, a reading of
  a configuration that does not exist. Each of those ended a run that
  was otherwise fine.

* **The panel shows the three things that needed a command and a reading
  of the output.** The budget - what has been spent against the limit and
  whether the next call may happen. What the agent did - the recent
  sessions with the model and the cost of each. And what each route can
  do - the measured capability of every route, with the sample the
  measurement came from.

  The last one says "not enough sessions to say" where the sample is too
  small, because a number taken from two sessions is not a measurement,
  and showing it as if it meant something is the mistake the whole
  capability registry exists to avoid.

  Suite: 428 passed, 0 failed, 7 skipped.
* **The route is chosen by what a model can do, not by the name of the
  task.** The complaint: "the local model is unreliable at tool calling",
  and the more general one behind it - a route was chosen by the name of
  the task, and the name of the task says nothing about whether the model
  behind it can do the thing.

  The machine already knew the answer and was not asked. The token
  tracker records every call; the governance plugin records every tool
  call. Joined by the session, they say how many tool calls a model
  actually makes per model call - and that is the number that decides
  whether a model is agentic, whatever its price list says.

  So the router turns a task into requirements, looks at the measured
  capability of every route, and picks one that satisfies them. A route
  whose capability was never measured is not chosen over one that was. A
  number taken from a handful of sessions is recorded as unknown rather
  than as a conclusion - five sessions that called no tool say the model
  cannot, and they say it just as little. And a route has to satisfy what
  the task needs: a route that satisfies most of it is not "mostly right",
  it is the wrong route.

  Among the routes that work, the prepaid one wins: the marginal cost of
  an agentic loop is what the budget is spent on. The router says what
  else it considered and why each of those lost.

  The registry is made of measurements, and it is re-measured from the
  logs of this machine. The gate fails when the registry names a route
  that neither the routing registry nor the provider catalogue has.

  Suite: 428 passed, 0 failed, 7 skipped.
* **The installer is now checked on a machine that has never seen it.**
  Every project of this kind is tested on the machine of the person who
  wrote it, where the toolchains are already there, the caches are warm
  and the shell has the right things in it. A machine that has never seen
  the installer is the only honest test of it.

  So the check runs in a container that starts from nothing: no
  toolchains, no caches, no configuration, no PATH entries. The installer
  runs, and then the result is inspected - not "the script exited 0", but
  "the environment it promised is there": the tools are there, the
  generated configuration is valid and in the shape OpenCode reads, and a
  second run changes nothing.

  It found a blocking defect. The configuration is generated by a Python
  program, and on a machine without Python the run died with "command not
  found" in the middle of the generation, with the machine half set up and
  no explanation of why. The installer now makes sure Python is there
  before it needs it - through the package manager of the machine, and
  without insisting on sudo when it is already root, because a container
  has no sudo - and says what to do when Python cannot be installed.

  The check runs in the pipeline as well, and it needs Docker: without a
  daemon it says so rather than failing.

  Suite: 426 passed, 0 failed, 7 skipped.
* **The local model is chosen by looking at the machine.** The complaint:
  "the local model is unreliable at tool calling, and the model I was told
  to use does not fit in the card."

  Both halves of that were decided without looking at the machine. The
  documentation listed sizes; the machine had a card; nobody compared
  them. A model that is too large does not run - it swaps to disk, and a
  model that is swapping to disk stops being able to call a tool. A model
  that is too small is fast and useless for the same reason.

  `dev models fit` looks at the card - how much memory it has and how much
  is free right now - and at each model - how many parameters it has and
  the quantisation it is stored in - and says which ones fit with room to
  spare. The recommendation is the largest that fits with headroom,
  because a model that exactly fills the card starts swapping under load.

  The sizes come from the routing registry, which is the source of truth
  for the rest of the routing too. Nothing is pulled without being asked
  for.

  Suite: 424 passed, 0 failed, 6 skipped.
* **A review that is independent.** The complaint: the same agent that
  wrote the change explains it, and the explanation comes from the same
  reasoning that made the mistake.

  The new `verifier` agent sees only the result and the contract, and
  nothing of how the result was produced. It has to check the result
  against the contract, and it cannot argue its way out of it.

  It reads and runs tests; it does not write. If it could write, it would
  fix the problem instead of reporting it - and the report is the thing
  that is wanted. The shell is denied in general and allowed for the
  tests, and the environment files that hold the keys are not readable
  for it either.

  If the result is correct, it says so plainly: a review that always
  finds a problem is as useless as no review at all.

  Suite: 422 passed, 0 failed, 6 skipped.
* **The agent is no longer a black box.** The complaint: "it ran, it
  changed things, and I cannot tell what it decided or why."

  The machine already recorded two halves of the story in two places - the
  token tracker writes every call, the governance plugin writes every tool.
  Neither half said what the agent was *doing*. The answer is in the join,
  and the join did not exist.

  `dev trace list` shows the recent sessions with the agent, the model,
  the provider and the cost. `dev trace session <id>` shows one session as
  a story: what it called, what came back, what was refused and why, and
  what it cost. `dev trace cost` shows the spend per route, which is the
  question a person asks when a bill is bigger than expected.

  A call is recorded twice - once before it runs and once after - and the
  report shows it once. A list where every action appears twice is a list
  nobody reads.

  The report writes nothing. It reads the records that are already there,
  and the paths can be pointed elsewhere, so it works on a container and
  on somebody else's archived machine too.

  Suite: 420 passed, 0 failed, 6 skipped.
* **The budget stops the work instead of describing it afterwards.** A
  loop that retries, or an agent that keeps calling a paid model, produces
  a bill nobody expected, and the user finds out from the provider's
  invoice. A budget that is only reported is not a limit - it is a
  measurement of a thing that already happened.

  `scripts/cost-guard.py` is the limit. It is checked before the call that
  would spend the money, and the call does not happen when the budget is
  reached. It reads the same spend record the report reads, so the two can
  never disagree.

  A prepaid route is never stopped: the money is already spent, and
  stopping the work would cost more than it saves. A provider with no
  budget is never stopped. The warning comes before the stop, so the limit
  is not a surprise. And a guard that cannot decide - no record, no
  registry - allows the call, because a guard that stops the work because
  it could not read a file is a guard that breaks the machine.

  `dev cost status` shows what has been spent and whether the next call
  may happen; `dev cost check` answers with an exit code.

  Suite: 416 passed, 0 failed, 6 skipped.
* **The diagnostic repairs what it can.** "The check tells me what is
  wrong, and then I have to work out how to fix it" is the complaint about
  a diagnostic that only reports, and the health check only reported.

  `bash setup.sh --health-fix` and `dev doctor --fix` now repair the things
  that are safe and reversible: a directory the installer creates is
  created again, a file with the wrong permissions is corrected - the
  secrets file has to be readable by its owner and by nobody else - a link
  that points nowhere is removed, a generated file is produced again from
  the source it comes from, and the shell profile is taught to load the
  secrets if it does not.

  The repair says what it did and what it did not do. Software that is
  missing is not installed: the installer knows the order the pieces have
  to go in, and a repair that downloaded a toolchain would be an install
  with extra steps.

  Five scripts and one check named an absolute path from one machine, so
  they failed on every other machine. The paths are derived now, from where
  the script lives and from the environment.

  Suite: 414 passed, 0 failed, 6 skipped.
* **A corporate machine works out of the box.** A company machine reaches
  the internet through a proxy, described by three things: the proxy address,
  the list of hosts reached without it, and the certificate the proxy
  presents. curl reads the first two and needs the third. npm, cargo, go
  and bun read none of them by default - each has its own setting, and none
  of them looks at the environment.

  So the download that worked for curl failed for npm, and the failure said
  "certificate verify failed" or "network timeout", and neither said
  anything about the proxy. That is the "it works on my machine, but not on
  the corporate one" complaint.

  The installer now reads the proxy from the environment and tells it to
  every tool that has its own setting for it, before anything is
  downloaded. The proxy address is never printed - a proxy URL often
  carries a password - and the host is printed instead. A certificate
  bundle that does not exist is ignored and the system trust store is used,
  because an unusable bundle would make every tool fail in a way that looks
  like a network problem rather than a configuration one.

  Suite: 406 passed, 0 failed, 6 skipped.
* **A scanner says which secret reaches which server.** A secret that is
  passed on a command line is readable by every other process on the machine,
  in the shell history, and in every CI log the command reaches. People find
  their own keys in screenshots they posted to ask for help.

  `scripts/mcp-secret-scan.py` reads the generated configuration and reports,
  for every MCP server, which environment variables it receives and whether
  a secret is exposed where the process list can read it. A secret passed by
  reference - the environment holds the value, the configuration names it -
  is reported as information, because that is the right shape and the reader
  wants to know which secret reaches which server.

  The scanner never prints the secret it found. A report that moved the
  secret from one place to another would have made things worse.

  It runs in CI, in the pre-commit hook, and as part of `dev doctor`.

* **The installation can be undone.** "How do I remove this?" is the
  question every bootstrapper eventually gets, and the answer without a
  record is to read the install script and delete things by hand - which
  leaves the user unsure whether they missed something.

  The installer now keeps a record: every file it creates, every package it
  installs, every file it modifies and every service it enables is written
  to a manifest, and `dev uninstall` works from that list rather than from
  guesses. A file that was already on the machine is copied aside before it
  is edited, and the removal puts it back the way it was; a file that was
  created after the install is not in the list and is not touched. The
  removal can be shown before it is done.

  The manifest is append-only and one entry per line, so a run that is
  killed halfway through leaves a record that can still be read. A run that
  cannot write it says so, rather than leaving the user to believe in a
  removal that cannot work.


* **`scripts/check-doc-links.sh`:** a new gate that resolves every relative link in
  `docs/` (416 links) and fails on a broken target. MkDocs resolves a suffix-less
  link such as `../architecture/index.md` to the localized file, but GitHub renders
  the raw Markdown, so a reader on GitHub got a 404. The gate accepts the
  localized variants (`<name>.en.md` / `<name>.ru.md`) and a directory index.
* **`scripts/scan-secrets.sh`:** a secret scanner that matches real credential
  shapes (`sk-…`, `sk-cp-…`, `tp-…`, `ghp_…`, `glpat-…`, `AKIA…`, `AIza…`) and
  reports only a 6+4 character fingerprint of a hit, never the key. The previous
  inline pre-commit hook matched every base64 integrity hash in
  `package-lock.json` (301 hits) and therefore blocked every lock-file commit.
  A test fixture opts out with a `secret-scan: fixture` marker on the line.
* **`tests/unit/test_consistency_gates.sh`:** 32 assertions over the three
  consistency gates (counts, links, version), including a live run of each.
* **`tests/unit/test_scan_secrets.sh`:** 14 assertions over the secret scanner.
* **CI:** `lint.yml` gained `secrets`, `python` and `go` jobs (the last one runs
  `gofmt` and `go vet`; `go test` is deliberately absent because
  `src/cockpit` has no `_test.go` file yet). `security.yml` gained an
  `image-scan` job that builds the container image and scans its layers - a
  filesystem scan never resolves the base image - and an advisory `iac-scan`
  job. `build.yml` gained a smoke test that starts the compiled GUI and checks
  that it serves an HTML page.

### Changed

* **The deployment profile decides what the agent may do.** The profile
  set the model policy and the audit rules, but not the permissions - so a
  corporate machine and a home machine got the same agent, and the
  corporate one asked a human about every write.

  The complaint this answers is permission fatigue: every action asks, the
  user learns to hold down the approve key, and the prompt stops meaning
  anything - and then something they did not read gets approved. An
  audited machine has the other half of the problem: it cannot ask a human
  about every write.

  So the profile decides the default shape of the permissions. A personal
  profile allows writes and asks about the shell. A corporate profile asks
  before it writes, so the audit has a record. An air-gapped profile
  refuses writes, shell commands and fetches altogether.

  Two rules hold in every profile: the environment files that hold the keys
  are never readable and never writable, and the agent cannot remove a file
  - a removal is not something an undo can bring back, and on an audited
  machine it would destroy the audit trail with it. The planning agent never
  writes in any profile.

  These are the starting point, not a cage: a different shape can be given
  to the agent afterwards, and a regeneration preserves it.

  Two defects were fixed on the way. The profile was spelled "airgapped" in
  the core module and "air-gap" in the wizard, and the second one silently
  became the default - so an air-gapped machine ran with the permissions of
  a home one. Both spellings are now accepted. And the Python unit tests
  were not run by the local test runner at all; they only ran in the
  pipeline, which is where a test gets checked too late to be useful.

  Suite: 411 passed, 0 failed, 6 skipped.
* **The second run is not the same as the first run - in the right way.**
  The progress file says that a step finished once. It said nothing about
  whether the result was still on the machine, so a second run skipped
  everything and left the machine in a state the user had not asked for: the
  tool they had removed was still missing, and the installer never noticed.

  A step is now skipped only when the marker is there *and* the thing it
  installed is still there. The check is about the presence of an artifact,
  never about whether a service is running - a machine whose database
  container is stopped is a machine with the database installed, and
  re-installing it because the container is down is its own kind of wrong.

  A step with nothing to check is skipped as before, so the change does not
  make every step re-runnable.

  Suite: 402 passed, 0 failed, 6 skipped.
* **The guided setup asks the right questions.** The wizard was a list of
  yes/no questions that ended in a summary nobody acted on: it showed a
  version from a release that no longer existed, asked for the key of a
  subscription that was not renewed, and never asked the two questions that
  decide the run - what kind of machine this is, and which model pays for
  the work.

  It now walks through four steps. The profile decides the rules the run
  obeys. The model route is chosen from the provider registry, so a provider
  that is not configured on this machine is not offered. The project folder
  and the git identity are asked, because the wizard runs before the
  orchestrator resolves them and the person setting the machine up is the
  one who knows both. The components are chosen in groups, because a person
  installing a toolchain does not know that the toolchain is split into
  seventeen modules. The plan is shown before anything changes, and the
  answers are written to the setup configuration so the next run starts
  from the same decisions.

  Two defects were fixed on the way. The key was read inside a command
  substitution, and Bash redirects the input of a substitution to the script
  being substituted - so the answers never arrived, and the wizard ran with
  every question unanswered. The answers now come from a duplicated
  descriptor, and the prompt goes to stderr so it does not end up in the
  captured value. And the key was written to the secrets file together with
  the word "captured", because the function printed both to stdout; only
  the secret goes to stdout now.

  The wizard states no counts of anything: it is the most-read text in the
  repository, and a count in it goes stale the moment the code moves.

  Suite: 397 passed, 0 failed, 6 skipped.
* **The container image no longer carries the .NET advisory.** The .NET SDK
  ships the `dotnet-user-jwts` tool built against
  `Microsoft.Bcl.Cryptography` 10.0.2, which is CVE-2026-128145 (HIGH). The
  fix is 10.0.16 - the runtime the SDK installs already carries it, but the
  tool keeps the older assembly in its own directory, and the version a
  scanner reads is the one recorded in the tool's `deps.json`.
  The tool is therefore refreshed from the official NuGet package: the nupkg
  is downloaded over HTTPS, its SHA-512 is checked against the digest the
  NuGet API publishes, and the assembly and the version in the `deps.json`
  are replaced together. The same shape as the npm `tar` replacement below
  it: a vendored package inside a tool that cannot be upgraded from the
  outside.
  Verified with Trivy 0.77.0: the image went from one unfixed HIGH finding
  to none, and the tool still behaves exactly as before.
* **The documentation no longer advertises the size of the project.** The prose
  used to carry the inventory - "97 modules", "1422-line orchestrator", "139
  tests", "23 providers", "416 links" - and a gate existed whose only job was
  to keep those numbers in step with the code. Every commit that touched the
  code had to touch the prose too, and the numbers went stale the moment the
  next commit landed.
  The policy is now the opposite: the prose states what the project does,
  never how much of it there is, and a reader who needs the exact inventory
  runs `dev list` or `bash scripts/audit-module-reachability.sh`, so the
  answer cannot be stale. `scripts/check-doc-counts.sh` was rewritten to
  enforce that - it rejects the claim in prose and in table rows, and skips
  only the code fences. Ports, language versions and file names stay: they
  are identifiers, not inventory.
  The structural checks that cannot go stale stay with it: the two canonical
  OpenCode configs describe the same stack, every `enabled_providers` entry
  exists in the provider catalog, every task route names a model of its own
  provider.
* **The machine-readable inventory is generated, not maintained by hand.**
  `src/data/platform-manifest.json` is a contract for tooling, so it keeps
  its counts - but they now come from `scripts/update-platform-manifest.sh`,
  and the CI job and the pre-commit hook fail when it drifts. The
  `check-setup-lines.sh` gate is gone: it existed only to keep a line count
  in the README in step with the file, which is exactly the treadmill this
  change removes.
* **The reachability probes fail fast.** `_curl` retried five times with a
  30 s connect timeout and an exponential backoff, so one unreachable host
  cost two and a half minutes. The preflight probes five hosts, so a machine
  behind a corporate proxy that blocks one of them spent more than four
  minutes before the run could continue - and the `--dry-run` mode blew its
  240 s budget. `_curl` now has a probe mode: one attempt, a short timeout,
  no retries. The download path keeps its retries, because a slow artifact is
  worth waiting for. Measured on this host: `--dry-run` went from over 240 s
  to 28 s, `--ci` from over 300 s to 18 s.
* **The version gate covers the documents.** `check-version-consistency.sh`
  now fails when a document declares a stale project version of its own. It
  caught twelve files claiming `v15.0.0` while the project was on `v16.1.0`,
  and `CITATION.cff` claiming `v1.1.0`.
* **The split-route VPN repair no longer breaks the VPN.** The old rule was a
  global `ip rule add priority 8999 lookup main`. Priority 8999 outranks the
  VPN's own rules, which start at 9000, so every packet would have been sent
  around the tunnel: the VPN would silently stop working while the container
  egress check reported green. The rule is now scoped to the source range -
  `ip rule add priority 8999 from 172.16.0.0/12 lookup main` - so only
  traffic that originates from a docker bridge bypasses the tunnel table.
  A helper (`src/systemd/opencode-docker-egress-rule`), a systemd unit and a
  NetworkManager dispatcher hook re-apply it after a reboot and whenever the
  VPN reconnects. `scripts/machine-stability.sh --fix-egress` performs only
  this repair, without reloading the amdgpu module.
  The diagnosis also names the real cause now: the egress check reports a
  split-route VPN table instead of blaming the ufw forward policy, and the
  route query carries `iif docker0` - without the input interface the kernel
  answers "Network is unreachable" and the cause stays invisible.
* **SIGPIPE race removed from every remaining assertion.** `printf '%s' "$x" | grep -q PAT`
  lets grep exit on the first match, which kills the producer with SIGPIPE (status
  141); under `set -o pipefail` the pipeline then fails even though the match is
  present. The race is timing dependent, so it only shows up on a loaded runner -
  the GitVerse act container timed out on it. All 20 remaining occurrences across
  the unit, integration and e2e suites now use a herestring
  (`grep -q PAT <<<"$x"`), which never closes the pipe early. Each affected test
  was run eight times to confirm the stability.
* **`setup.sh --help` no longer depends on the network.** 00-core.sh resolves eight
  package mirrors while it loads, so the help output made eight HTTP requests and
  took 17 seconds on a healthy link - and the act-based GitVerse runner timed the
  test out. The flag is now handled before any module is sourced: 17.5 s -> 6 ms.
  `tests/unit/test_setup_help_fast.sh` (12 assertions) locks the behaviour in with
  a bogus proxy, so a mirror probe can no longer succeed silently.
* **Container image hardened:** the new `image-scan` job found 39 HIGH/CRITICAL
  vulnerabilities in the image that the filesystem scan never saw, because it
  never resolves the base image layers. They are now all fixed:
  - Node 20 reached end of life, so the base image moved to `node:24-bookworm-slim`
    (and `node:24-alpine` in `docker-compose.yml` and the project scaffold);
  - the Go toolchain moved from 1.26.5 to 1.26.11 (20 `net/http`, `crypto/tls`,
    `html/template` and `encoding/xml` DoS CVEs);
  - `apt-get upgrade` in both stages picks up the fixed `libpam`, `zlib` and
    `libzstd` packages (CVE-2025-6020, CVE-2026-85091, CVE-2026-124851);
  - `npm install -g npm@latest` replaces the bundled npm, and npm's vendored
    `tar 7.5.22` is replaced with `8.0.2` (CVE-2026-140229..CVE-2026-140252).
  The image now scans clean and the `image-scan` job is blocking again.
* **Provider cleanup:** Xiaomi MiMo and OpenCode Go are no longer configured on
  this machine. Their subscriptions are not renewed, so the keys were removed
  from every credential store (the OpenCode v2 `credential` table, the legacy
  `auth.json`, `~/.dsh/.credentials.yaml`, `secrets.env` and
  `environment.d`) and both were removed from `enabled_providers`. They stay in
  the provider catalog, so renewing a subscription and adding the key restores
  the route. A backup of every store is in
  `~/.cache/opencode-recovery/credential-cleanup-<timestamp>/`.
* **`scripts/check-doc-counts.sh`** now verifies the MCP, LSP, plugin, module and
  orchestrator counts in both the English and the Russian documentation, the
  agreement between `opencode.json` and the global template, the
  `platform-manifest.json` summary, the presence of every `enabled_providers`
  entry in the provider catalog, and the provider/model pairing of every task
  route in `routing.json`.
* **`scripts/check-version-consistency.sh`** also checks `README.ru.md`, which
  still declared `v4.0.0` against the canonical `16.1.0`.
* **Documentation numbers corrected:** the docs advertised 24 MCP servers, 21
  plugins, 12 LSP servers, 64 modules, a 726-line orchestrator and 140 tests; the
  real numbers are 18 (10 active), 7, 10, 97, 1324 and 137. The counts are now
  derived from the code by the gate, so they cannot drift again.
* **`src/data/routing.json`:** every task route pointed at `minimax-coding-plan`
  while naming a `mimo-v2.6-*` model of the Xiaomi provider. The models now
  belong to the provider they are routed through.
* **`src/data/providers.json`:** `moonshotai` was missing from the catalog even
  though `opencode.json` uses it; it was added together with a `token_plans`
  section for the prepaid providers.
* **CI deduplication:** `lint.yml` no longer repeats the ShellCheck job that
  `shellcheck.yml` already covers over all 294 tracked shell files; `docs.yml`
  builds the site once and hands the artifact to the publish job; the Trivy
  installation moved into the reusable action `.github/actions/install-trivy`
  with the version in one `env:` variable.
* **`tests/benchmark/benchmark_modules.sh`** measured 55 modules that were
  deleted in 2026-10-26, so it reported a successful run without measuring
  anything. It now benchmarks the 22 modules that exist, fails when a listed
  module cannot be sourced, and uses the library mode so that sourcing a module
  never touches the host. The measured load time is 124 ms instead of 100 s.
* **CI hardening:** every workflow now declares `concurrency` and every job a
  `timeout-minutes`; `shellcheck.yml` no longer filters on `**.sh` (it is the
  only job that checks all shell files) and walks `git ls-files` instead of
  `find`, so an untracked tree cannot fail a local run; the Python job installs
  into a virtualenv (the runner image ships an externally managed Python, PEP
  668) and installs `postgresql-client` and `redis-tools`, which the
  integration test shells out to; the benchmark job no longer swallows a
  failure with `|| echo WARN`.
* **`scripts/credential-check.sh` / `dev credentials`:** compares every credential store (OpenCode v2 `opencode.db` `credential` table, the legacy `auth.json`, and the DSH `~/.dsh/.credentials.yaml`), prints only a SHA-256 fingerprint plus the length of each key, and sends one real request per provider endpoint. It catches the failure mode where OpenCode v2 and DSH hold different MiniMax keys: the token-plan key (`sk-cp-…`) works while the pay-as-you-go key (`sk-api-…`) in the stale `auth.json` returns `402 insufficient balance`. Unit test `tests/unit/test_credential_check.sh` (22 assertions). Runbook section "Provider keys live in two places (OpenCode v2)".
* **Fixed the GitVerse `security.yml` failure.** The upstream `aquasecurity/trivy-action` clones `aquasecurity/trivy` from github.com during its install step; the GitVerse runner injects its token into that clone, github.com answers 401 and git dies with `could not read Username ... exit code 128`. The workflow now downloads the pinned Trivy release asset itself, verifies it against the published `checksums.txt` and runs `trivy fs` directly. The blocking gate (`CRITICAL,HIGH`, `--ignore-unfixed`, exit 1) is unchanged; `--skip-dirs upstream` keeps the submodules out of scope because CI does not check them out.
* **Machine-stability diagnosis (`scripts/machine-stability.sh`, `dev stability`):** finds and repairs the three causes of the observed freezes — the amdgpu PSR/DMCUB display stall (`dcdebugmask=0x12` via a modprobe file, ufw accept rules for the docker bridges plus `ufw default allow routed`, a higher-priority `ip rule … lookup main` so the VPN does not swallow the docker subnets, and a 500 MB journal cap). Read-only `--check` by default, `--apply` for the no-root Docker prune, `--apply-root` for the system changes. Unit test `tests/unit/test_machine_stability.sh` (27 assertions).
* **Repo sync (2026-12-07):** fast-forwarded onto the two parallel PRs merged upstream (#4 portfolio inventory, #5 cross-spawn 7.1.1); both remote feature branches were already contained in `main`.
* **DSH profile sync (2026-12-04):** the live profile now runs `deepseek-official/deepseek-flash` (reasoning `max`) as the selected default and no longer lists `opencode-go`; the template matches the live patch, test assertions follow. Note this route is metered — switch the selector to `minimax/MiniMax-M3.1-Flash` for prepaid work.
* **2026-12-04 toolchain refresh:** OpenCode **2.4.4**, Node **24.23.0** (user-space `~/.local/node24`), uv **0.13.12**, gopls re-installed with Go 1.27 toolchain; Bun already latest (1.4.5) and Bun globals updated (codegraph 1.6.7, MCP filesystem 2.4.1/memory 2.2.2/sequential-thinking 2.2.0, context7-mcp 4.9.3, chrome-devtools-mcp 1.15.0, TypeScript LS 6.1.0, Playwright MCP 0.0.86). DSH stays on 0.2.2-rc.5 (latest) with 11 plugins (dshmarket 1.86.0, cost-meter 1.9.103, context 0.90.1, lsp-actions 0.5.24, diff-approval 0.37.6, project-memory 0.7.3; free-search kept at 0.9.92 because 0.9.96 is deprecated upstream; added Claude Code subagent bridge).
* **Docker stack patched in place:** postgres 17.11→17.12, redis 7.4.11→7.4.12, qdrant 1.20.0→1.20.3, grafana 13.2.4→13.3.2 (volumes preserved, containers re-created 1:1 with rollback); memorylayer already latest. Grafana runs with `GF_INSTALL_PLUGINS=`/`GF_PLUGINS_PREINSTALL_DISABLED=true` because grafana.com is unreachable.
* **Dependabot:** the 11 open alerts were npm-bundled dev-only advisories (tar/glob/minimatch) with no patched npm release; dismissed as tolerable risk with an explanatory comment.
* **Provider failover (2026-11-21):** the Xiaomi MiMo API key is rejected upstream (`401 invalid_key`), so OpenCode defaults and per-agent routes now use `minimax-coding-plan` (`MiniMax-M3.1-Flash` for build/fast/compaction, `MiniMax-M3` for plan/review) and `routing.json` follows; DeepSeek Flash remains the metered fallback. The Xiaomi provider stays enabled for when the key is renewed.
* **Full toolchain refresh (2026-11-21):** DSH **0.2.2-rc.5** (profile plugins updated: context 0.82.2, cost-meter 1.9.77, diff-approval 0.37.5, free-search 0.9.70, lsp-actions 0.5.22; subagent-codex aligned to rc.5), OpenCode **2.3.2**, Bun **1.4.5**, Bun-global tools refreshed (codegraph 1.6.4, MCP filesystem 2.4.0, memory 2.2.1), pnpm 12.21.0 (already latest).
* **DSH profile synced from the live UI state:** template now carries the user's model default (`minimax/MiniMax-M3.1-Flash`, effort `max`), permission preset `danger-full-access`, DDG search, `cordis` agent preset and all UI rows; `dsh-setup --check` is 9/9 and the test asserts the new defaults (39 assertions).
* **Boot resilience:** new `opencode-serve.service` user unit (enabled) starts the OpenCode v2 server through `opencode service start`; DSH unit and Node 24 drop-in were already enabled, and all adopted Docker containers use `restart: unless-stopped`.
* **DSH 0.2.2-rc.1 + Node 24 (2026-11-17):** DSH upgraded from 0.2.1-rc.5; the 0.2.2 line requires Node >= 24.9, so Node 24.22.3 is installed user-space in `~/.local/node24` with a systemd drop-in `PATH` for `deepseek-harness.service` (Ubuntu's apt Node stays 22). Profile composition validated with the new binary.
* **LSP in DSH:** `dsh-lsp-actions` with 10 servers (TypeScript, Pyright, gopls, bash, YAML, JSON, CSS, HTML, Dockerfile, Markdown), sharing the exact binaries OpenCode uses; diagnostics/format/rename/code-actions/symbols/completion/hover, writes behind the fs/sandbox policy.
* **Code intelligence:** `dsh-plugin-codegraph` (tree-sitter WASM, no native build) exposes `codegraph`/`codegraph_index` for declarations, callers and impact; `dsh-mcp-context7` replaces the hand-written Context7 MCP row (HTTP transport, optional key, no duplicate server names).
* **Dependency fix:** `effect` pinned to `4.0.0-beta.103` via an override (Dependabot medium); the lockfile keeps `registry.npmjs.org` URLs.
* Plugin manifest now has 9 entries; `dsh-setup` check/apply and its 38 hermetic assertions cover LSP config and plugin installation.
* **DSH community plugins (2026-11-06):** curated six open-source plugins, verified against DSH 0.2.1-rc.5 (engines/peer ranges, no install scripts) and installed into the web profile: `dshmarket` (marketplace), `dsh-cost-meter` (cost/plan quotas), `dsh-context` (context insight), `dsh-diff-approval` (diff review), `dsh-free-search` (keyless multi-engine search), `@yolk_vat-y/dsh-project-memory` (persistent project memory). They hot-loaded through HMR without a restart; new tools and skills appeared in the running session.
* `src/data/dsh/plugins.txt` + `scripts/dsh-setup.sh --plugins`: the plugin set is now reproducible (`--check` verifies presence, `--apply --plugins` installs missing ones via `dsh plugin add`); 34 hermetic assertions cover the flow.
* **Cost-first model routing for OpenCode and DSH (2026-11-01):** prepaid Xiaomi MiMo and MiniMax token plans are now the default routes (MiMo Pro for coding/agentic, MiMo Flash for fast/compaction/testing, MiniMax-M3 for reasoning/review), while DeepSeek stays a pay-as-you-go fallback under a **$10/month** budget. `enabled_providers` is trimmed to the two plans plus DeepSeek, and `policies` deny the expired `opencode-go` key and the metered `opencode`/`minimax` routes. Per-agent models are pinned in the OpenCode config; `src/data/routing.json` carries the same matrix (defaults, task profiles, task routing, complexity rules, prepaid cost-table entries, `monthly_budgets`).
* `scripts/ai-usage.py` — token/spend report over the token-tracker JSONL: billable vs prepaid value, DeepSeek budget gauge, `--json`, `--days`, `--budget`; exits `1` at/over budget. Covered by `tests/unit/test_ai_usage.sh` (11 hermetic assertions).
* DSH now defaults to `xiaomi-token-plan-sgp/mimo-v2.6-pro` (prepaid); DeepSeek remains selectable but is not the default.
* **DeepSeek Harness provisioning:** `scripts/dsh-setup.sh` (check/apply/dry-run) renders `src/data/dsh/cordis.patch.web.yml` and `src/data/dsh/AGENTS.md` into `$DSH_HOME`, links the shared skill library, and validates the composed profile with `dsh --dump-config`. The profile sets `deepseek-official/deepseek-v4-pro` (reasoning `max`) as the default route, keeps the Xiaomi/MiniMax token-plan alternatives, and mounts three MCP servers (`context7`, `sequential_thinking`, `memory`). Verified live: all three servers connected, 49 skills visible, knowledge graph persisted to `~/.dsh/mcp/memory.json`, no restart needed.
* `tests/unit/test_dsh_setup.sh` — 22 hermetic assertions (temp HOME, stubbed `dsh`), covering apply/check/dry-run, placeholder rendering, drift backups and missing-profile failure.

### Bug Fixes
* **setup.sh (containers):** the root guard now honours `OPENCODE_ALLOW_ROOT=1` (or `true`), so the dry-run/plan tests can run inside act-based CI containers while a human still gets `Do not run as root.` unless they opt in.
* **tests (act parity, final):** the last GitVerse-only failure (`test_software_factory_wiring`) was the root guard aborting `setup.sh --dry-run` before any step was planned; the test now sets `OPENCODE_ALLOW_ROOT=1`, captures each plan to a file, and prints the captured tail when a scheduled step is missing. The whole unit suite (112/112) now passes inside `gitverse/runner-image:ubuntu-latest`, not just on GitHub.
* **tests (GitVerse/act parity):** five unit tests assumed a GitHub runner and failed on the act-based GitVerse image while passing on GitHub: `test_chaos` relied on `chmod 000` denying root (now skipped when `id -u` is 0), `test_lynis` sourced the module with its main body enabled (now `DRY_RUN=true`, so every function is defined), `test_provider_discovery` grepped substrings out of `routing.json` (now structural `jq -e` checks on `.task_profiles`/`.cost_table`), `test_state_detection` expected `BOUND`/docker lines and a strict-verdict exit code on a host without Docker (now environment-aware, and `dev state` itself no longer aborts under `set -e` when a probe binary is missing), and `test_software_factory_wiring` exceeded the 120 s per-test cap on the slower runner (CI timeout raised to 300 s, internal dry-run timeouts to 600 s).
* **docs:** `docs/runbook/operations-runbook.md` gained a CI section (workflow matrix, pre-push checklist, GitVerse-specific portability notes and the verified Public API endpoints), and `AGENTS.md` now describes what the workflows actually run.
* **tests:** 34 assertions across 21 test files piped a captured variable into `grep -q`; under `set -o pipefail` the early-exiting consumer makes the producer die of SIGPIPE (or report a broken pipe), so the assertion failed even when the match was present — this is what made `test_modes.sh` flap (36/37 instead of 37/37). All captures now use here-strings (`grep -q ... <<< "$capture"`), and `test_pipefail_sigpipe.sh` gained a ratchet that fails the suite if the hazardous form comes back.
* **wal:** `_wal_agent_log` computed the hash chain from `tail -1` outside the lock, so concurrent writers chained to the same `prev_hash` and the unlocked fallback occasionally duplicated a line. Read + hash + append now happen inside one `flock` (mkdir-spinlock fallback for macOS), and the 10-writer × 10-entry race test passes consistently (previously it was documented as "fails intermittently").
* **docs:** `check-docs-parity.sh` allowlist now matches the real tree (`adr/`, `modules/`, `architecture/`, `audit/`, `api/`, `container/`, `runbook/`, `waves/` plus the single-locale root working documents). Gate went from 52 gaps to `OK (32 locale pairs)`; it was never wired into CI, so the drift had been invisible.
* **docs:** README/README.ru hero line corrected to the real numbers (1296-line orchestrator, 161 modules) — `check-setup-lines.sh` passes again.
* **tests:** `test_opencode_json_diff.sh` no longer fails on machines without `shellcheck`; it skips with an explicit message (CI still installs it).
* **repo hygiene:** removed 115 GB `_trash/`, `.legacy-backup/` (secrets/auth copied to `~/.cache/opencode-recovery/` first), 15 repo `*.bak`/`.tmp_*` artifacts, 130 `opencode.json.bak-*` files across `~/Projects`, and a stray agent workspace under `docs/`.

### Breaking Changes

* **version:** canonical version bumped to **16.1.0** across `package.json`, `.version`, `SCRIPT_VERSION`, `pyproject.toml`, `apm.yml`, `CLI_VERSION`, `setup.sh`, README and docs index (they previously disagreed: 15.0.0, v2.1.0, 2.0.0, 12.0.0, 8.0.0, 15.1.0).
* **config:** every project under `~/Projects` now has a minimal `opencode.json` (`$schema` + `instructions: ["AGENTS.md"]`) and inherits the global v2 stack instead of carrying a frozen V1 copy with 20 providers and 21 MCP servers.


### Security

* **deps:** closed all 10 Dependabot alerts (2 critical, 1 high, 6 moderate, 1 low) — all vulnerable packages are transitive dev-time dependencies in `package-lock.json`: `handlebars` 4.7.9→4.7.10 (critical, via `conventional-changelog-writer` reached from `@semantic-release/commit-analyzer` / `release-notes-generator`), and the five packages bundled inside `npm` itself (`brace-expansion` 5.0.9→5.0.12, `http-cache-semantics` 4.2.0→4.3.0, `ip-address` 10.5.0→10.7.2, `postcss-selector-parser` 7.1.4→7.1.6, `undici` 6.28.0→6.29.0). The bundled tree is fixed by the `npm` release itself, so it was moved via a package-wide `overrides.npm=11.21.1` pin (in-range for `@semantic-release/npm`'s `^11.6.2`); `npm audit fix --package-lock-only` alone could only bump `handlebars`. Runtime audit is now `found 0 vulnerabilities`; the remaining 10 `npm audit` HIGHs live exclusively in the `semantic-release` release toolchain (executed only by maintainers locally — no CI job invokes semantic-release — and not shipped) and are accepted without forcing a major downgrade.

* **deps:** pinned the two remaining vulnerable transitive dependencies via the root `overrides` field — `toml` 4.3.0→5.0.1 (CVE-2026-114141, CVE-2026-114143, CVE-2026-114144; reached through `effect@4.0.0-beta.83`) and `zod` 4.1.8→4.6.6 (CVE-2023-54404; pinned exactly by `@opencode-ai/plugin@1.19.0`) — alongside the existing `overrides.npm=11.21.1` pin. The `trivy` CRITICAL/HIGH gate on `package-lock.json` is clean again against a current advisory DB.

### Bug Fixes

* **Hermetic module sourcing:** `55-context-bundle.sh` and `57-context-guard.sh` ran their install mains whenever sourced (unit tests triggered global `npm install` and timed out on slow networks). Both now gate on `MODE=full|reinit|update|ci`, matching the orchestrator contract.
* **Offline-friendly CI mode:** `setup.sh --ci` skips MCP packages already present in Bun's global store instead of re-resolving them over the network.
* **tests:** `test_software_factory_wiring.sh` dry-run capture asserts no longer use early-exit `grep -q` (every pipeline-condition now consumes the capture to EOF via `grep '...' >/dev/null`). The CI `Tests` failure kept rotating tier names (`Spec Registry`/`Token Cache`/`Model Policy`) across runs although the debug dump proved the captured variable always contained each line; the root cause is now confirmed: under `set -o pipefail` an early-exit `printf '%s' "$CAPTURE" | grep -q 'X'` makes `grep -q` exit on the first match, the still-writing `printf` producer hits a closed pipe — it is either killed by SIGPIPE (status 141 = 128 + SIGPIPE) or its builtin reports `write error: Broken pipe` and returns non-zero — and pipefail promotes that producer status to the whole pipeline, so the assert failed even though the match WAS present — and which tier failed depended on where the match sat in the capture, which is exactly what rotated the failing tier names across runs. The temporary `DRY_DEBUG_*` fingerprint (capture length + sha256, per-tier raw match counts, bash/grep versions, pipefail state) is therefore removed now that the cause is confirmed, and the new executable regression guard `tests/unit/test_pipefail_sigpipe.sh` proves the mechanism (early-exit form cuts the producer off although the match is present; full-read form completes cleanly with rc=0 on a capture larger than the 64 KiB pipe buffer) and asserts that the wiring test keeps only full-read captures.
* **setup:** `setup.sh --dry-run` now prints the FULL scheduled plan: the DRY_RUN early-return in `_run_step()` is checked before `_step_skip`, so skip state left in `~/.cache/opencode-setup/progress` by previous real runs no longer hides steps from the preview (this was the root cause of the CI `Tests` failure on `834c400c`: `test_software_factory_wiring.sh` 104 passed / 2 failed — the dry-run missed the Token Cache and Model Policy lines). The dry-run invocations in the wiring test now use a temporary `$HOME` (all runtime state paths are `$HOME`-derived: `helpers.sh` `DL_CACHE`, `00-core.sh` `PROGRESS="$DL_CACHE/progress"`), making the dry-run asserts hermetic, and the two `trap ... EXIT` lines are merged into one.
* **lib:** repaired shellcheck warnings that fail the CI `Lint` workflow: quote-confused chunk-marker `echo` (SC2027) and `rm -rf "${TOKEN_CACHE_DIR}"/*`, which could expand to `/*` when the variable is unset (SC2115), in `src/lib/34-token-cache.sh`; replaced `ls | xargs` with `find -print0 | xargs -0` (SC2011) in `src/lib/53-vertical-slices.sh`.
* **tests:** unit tests no longer execute privileged commands. `tests/unit/test_lynis.sh` sourced `src/lib/47-lynis.sh`, whose module body runs at source time, and its stub set lacked `sudo`/`apt-get`/`gpg` — so the suite really ran `sudo gpg --dearmor -o /usr/share/keyrings/cisofy-archive-keyring.gpg` and `sudo apt-get install -y lynis`. This hung the local run on an interactive `Overwrite? (y/N)` prompt (Ctrl-C cannot kill it — the child sudo owns the TTY) and silently installed lynis on passwordless-sudo CI. The test now mocks `sudo`, `doas`, `apt`, `apt-get`, `apt-key`, `add-apt-repository`, `dpkg`, `gpg` and exports an isolated `HOME`.

### Features

* **tests:** privilege sandbox (`tests/test_sandbox.sh`), sourced by the runner. PATH shims for `sudo`, `doas`, `apt`, `apt-get`, `apt-key`, `add-apt-repository`, `dpkg`, `dpkg-reconfigure`, `gpg` — created only for names present on the host — log every call and exit without side effects. Every intercepted call is reported per test and summarised at the end of the run, turning the log into a leak detector. `tee`, `systemctl`, `curl`, `git`, `brew` and `snap` are deliberately not shimmed.
* **tests:** `tests/run_tests.sh` gains `--e2e`, `--privileged`, `--timeout N`, `--section NAME` and `-h|--help`, with env defaults `RUN_E2E=0`, `RUN_PRIVILEGED=0`, `TEST_TIMEOUT=300`. Each test now runs under a timeout (rc 124/137 fails loudly instead of hanging forever), the e2e section is skipped by default and counted separately, and `RUN_PRIVILEGED=1` disables the sandbox with a warning.
* **tests:** `tests/unit/test_sandbox.sh` — 59 assertions covering the sandbox, the runner gates, shim interception behaviour and the lynis stubs.

### Documentation

* Documented the sandbox and the new runner flags in `AGENTS.md`, `docs/contributing/index.en.md`, `docs/contributing/index.ru.md` and `docs/adr/adr-009-test-strategy.md`, including the reminder that adding a unit test requires updating the doc counts gated by `scripts/check-doc-counts.sh` in the same commit.

# [15.0.0](https://github.com/AlexanderNarbaev/opencode_initializer/compare/v14.0.0...v15.0.0) (2026-09-16)

### Features

* **Phase 0:** Skill Management System (modules 62-65)
  - 62-skill-registry.sh: Skill discovery, install, publish
  - 63-skill-manager.sh: Version management, rollback, updates
  - 64-skill-security.sh: Security scanning (6 checks, scoring)
  - 65-skill-eval.sh: Evaluation framework (5 metrics)

* **Phase 0:** Agent Orchestration (modules 66-71)
  - 66-agent-orchestrator.sh: Workflow execution engine
  - 67-agent-pipeline.sh: Pipeline management
  - 68-agent-mesh.sh: Agent networking & service discovery
  - 69-agent-protocol.sh: Communication protocol
  - 70-context-engine.sh: Context management & optimization
  - 71-memory-layer.sh: Memory persistence (WAL, long-term, short-term)

* **Phase 1:** Enterprise Features (modules 72-77)
  - 72-rbac.sh: Role-based access control (5 default roles)
  - 73-governance.sh: Policy enforcement & audit logging
  - 74-compliance.sh: SOC2/ISO27001/GDPR compliance reporting
  - 75-security-posture.sh: Security assessment & vulnerability scan
  - 76-analytics.sh: Event tracking & analytics dashboard
  - 77-observability.sh: Metrics, alerts, health checks

* **Phase 2:** Ecosystem Expansion (modules 78-82)
  - 78-marketplace.sh: Marketplace client (search, install, list)
  - 79-plugin-manager.sh: Plugin lifecycle (enable/disable, config)
  - 80-templates.sh: Agent template management
  - 81-integrations.sh: Integration framework (GitHub, GitLab, Slack)
  - 82-connectors.sh: Service connectors (HTTP, Postgres, Redis)

* **Phase 3:** Agent Harness Advanced (modules 83-90)
  - 83-context-engineering.sh: Context optimization, SCEI pattern
  - 84-learning.sh: Continuous learning from feedback
  - 85-automation.sh: Task automation engine
  - 86-sandbox.sh: Agent isolation (Docker, MicroVM)
  - 87-cicd-integration.sh: CI/CD pipeline integration
  - 88-workflow-engine.sh: Workflow orchestration
  - 89-security-policies.sh: OPA/Rego policy enforcement
  - 90-secrets-manager.sh: Vault/secrets integration

* **Phase 4:** Agent Harness Core (modules 91-100)
  - 91-harness-core.sh: TAO/ReAct orchestration loop
  - 92-harness-tools.sh: Tool registration & execution
  - 93-harness-memory.sh: Memory hierarchy (WAL, files, vectors)
  - 94-harness-context.sh: Context management & compaction
  - 95-harness-prompt.sh: Prompt construction (SCEI pattern)
  - 96-harness-state.sh: State management & checkpoints
  - 97-harness-errors.sh: Error handling (4 types)
  - 98-harness-guardrails.sh: Input/output/tool guardrails
  - 99-harness-verify.sh: Verification loops (tests, lint, types)
  - 100-harness-subagents.sh: Subagent orchestration

* **Phase 5:** PLA & RAG (modules 101-110)
  - 101-pla-orchestrator.sh: Pipeline micro-prompts orchestration
  - 102-pla-extract.sh: Extraction layer
  - 103-pla-analyze.sh: Analysis layer
  - 104-pla-verify.sh: Verification layer
  - 105-pla-synthesize.sh: Synthesis layer
  - 106-pla-coordinate.sh: Coordination layer
  - 107-rag-hybrid.sh: Hybrid search (BM25 + Vector)
  - 108-rag-bm25.sh: BM25 search
  - 109-rag-vector.sh: Vector search
  - 110-rag-fusion.sh: RRF fusion

* **Phase 6:** Production Hardening (modules 111-116)
  - 111-perf-optimizer.sh: Performance benchmarking & optimization
  - 112-cache-manager.sh: Cache management
  - 113-security-hardening.sh: Security hardening checks
  - 114-vulnerability-scan.sh: Vulnerability scanning
  - 115-scalability.sh: Scalability checks & recommendations
  - 116-load-balancer.sh: Load balancer status

### Documentation

* **docs:** Strategic Development Plan 2027
* **docs:** AIPDLC Integration Plan
* **docs:** Deep Integration Plan (50+ sources)
* **docs:** Master Implementation Plan

### Tests

* **tests:** 129 new test assertions (was 337, now 444)
* **tests:** 10 new test files
* **tests:** All tests passing

### Metrics

* **Modules:** 141 (was 86, +55)
* **Tests:** 444 assertions (was 337, +107)
* **Features:** 102 (was 47, +55)

---

# [2.1.0](https://github.com/AlexanderNarbaev/opencode_initializer/compare/v2.0.0...v2.1.0) (2026-09-12)


### Bug Fixes

* **15-security:** restore Trivy timer guard lost during landstrip insert ([e3c2ee9](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e3c2ee9e3fe0c711cf835875d3c02d147a13e6e5))
* 17-project.sh syntax + remove stale audit test ([9ff482c](https://github.com/AlexanderNarbaev/opencode_initializer/commit/9ff482c26c352b8234ecfc5a77a926b470585ee0))
* **18-opencode-json:** register opencode-context + opencode-router in default plugin tier ([fe04857](https://github.com/AlexanderNarbaev/opencode_initializer/commit/fe048571ea7ec8d45cadb4695eb8d4a5d3a4ce4a))
* **51-opencode-desktop:** no-sudo user-space .deb extraction fallback ([42c43e6](https://github.com/AlexanderNarbaev/opencode_initializer/commit/42c43e6471683fea516dc9554463fbebd478faa7))
* **55-context-bundle:** wire module into setup.sh orchestrator ([8eba897](https://github.com/AlexanderNarbaev/opencode_initializer/commit/8eba8975fbe44f831d670f43f210c3d2e35dac54))
* add DRY_RUN guard to 19-finalize.sh (v3.0 hardening) ([6574a4c](https://github.com/AlexanderNarbaev/opencode_initializer/commit/6574a4c5d372ce593f68a631ac27220800478a1b))
* add Node Exporter to docs/index.ru.md (6→7 services, parity with EN) ([0bfcb22](https://github.com/AlexanderNarbaev/opencode_initializer/commit/0bfcb2250633c5f672fc74d3eeb0f033b279a340))
* **ci.sh:** export INTERACTIVE_DO_* variables for sourced modules + simplify context.md ([c808d79](https://github.com/AlexanderNarbaev/opencode_initializer/commit/c808d79df1bf37ea413af8ba15727fb095f71d3f))
* correct hardcoded test paths for CI portability ([321525a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/321525a562efe3bfd67b2b0ff5982b9b45ab65de))
* direct API kimi.sh workaround + clean moonshotai config ([e2cbf35](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e2cbf35b6bc8fde54c7e92b4cf836a6ce6af80f3))
* **docs:** all 14 mkdocs link warnings resolved ([2c9b45d](https://github.com/AlexanderNarbaev/opencode_initializer/commit/2c9b45d4d21356e9113cee4e39ad2f9440fa66a9))
* **gates:** assert providers/lsp claims in doc-counts gate ([e684622](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e684622d77b24dd0bab3d48e176f97492fc6d4d5))
* GUI version bump v3.2.0 + docs reference sync ([49ef8b7](https://github.com/AlexanderNarbaev/opencode_initializer/commit/49ef8b7f7462094b698d4088b9d2c5e63a559bc7))
* **install:** heal post-install health failures exposed by full run ([d8cbdef](https://github.com/AlexanderNarbaev/opencode_initializer/commit/d8cbdef4c70ef115a398c3332db9c88a50c28e26))
* integration tests — short flags patterns match setup.sh format ([253bcf4](https://github.com/AlexanderNarbaev/opencode_initializer/commit/253bcf4b29695d7a1f03357ba6d4d4993f4aec48))
* **kimi-proxy:** proper HTTP/1.1 chunked transfer encoding for AI SDK ([f34b572](https://github.com/AlexanderNarbaev/opencode_initializer/commit/f34b5724de666df084606692b65ced3bb5d1b1ed))
* **kimi-proxy:** remove Transfer-Encoding: chunked on streaming responses ([7684c48](https://github.com/AlexanderNarbaev/opencode_initializer/commit/7684c4833cbd4546eed8547f96a9c32ca0de2753))
* **kimi-proxy:** streaming now works (was missing stream:true in Anthropic body) ([7ac38e4](https://github.com/AlexanderNarbaev/opencode_initializer/commit/7ac38e470036659412c57b41a54b721dc4e1b02e))
* LOG_FILE→SETUP_LOG unbound var + dryrun_dns dynamic line detection + pii_guard test ([de51d68](https://github.com/AlexanderNarbaev/opencode_initializer/commit/de51d68d70a5958a16ff932e331db1a357dd67a8))
* make opencode_desktop test more robust for CI ([60afc11](https://github.com/AlexanderNarbaev/opencode_initializer/commit/60afc11fc57a7eefb9d6efb97b70cf923ed6e6a0))
* metrics exporter always-on, dev.sh fallback paths, %h in systemd, +x restore ([4c0db47](https://github.com/AlexanderNarbaev/opencode_initializer/commit/4c0db479c0702ba952a6a667d92e9e10d9542e44))
* MiniMax base_url api.minimax.chat -> api.minimax.io (verified working) ([55836e4](https://github.com/AlexanderNarbaev/opencode_initializer/commit/55836e4319ef2f75ab1e51d2a76f0468c53c1d54))
* Moonshot base_url api.moonshot.cn -> api.moonshot.ai (platform.kimi.ai) ([ba53f8c](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ba53f8cb2580240827e3f237b938932444242dd6))
* **orchestrator:** wire 60-caching and grace-semantics, fix step accounting ([ce2f8bb](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ce2f8bbc863f11541ec6558095b0124311a809f7))
* **P0:** sudo hang fix + docs sync + 47-lynis + 48-auditd + comparison.md ([44ad1e2](https://github.com/AlexanderNarbaev/opencode_initializer/commit/44ad1e26f7f721dfeb798dbc18584db2b84e9dab))
* provider-check — HTTP status-based verification, 402=PAYMENT REQUIRED ([91cf5d7](https://github.com/AlexanderNarbaev/opencode_initializer/commit/91cf5d77fe069013b05d752cfd3fed17613b6ec6))
* provider-check — shorter timeouts, no hang on dead servers ([839e917](https://github.com/AlexanderNarbaev/opencode_initializer/commit/839e917f91722a06d31363d951357e83277877b7))
* remaining CI test failures (cockpit build + XDG config path) ([e6dc478](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e6dc4780342bd1d1c2631145c70765ecdc57e7dc))
* remove invalid opencode.json keys, fix WAL resume, add Grafana provisioning, fix Cockpit WAL path, fix SPA isolated toggle ([50985a9](https://github.com/AlexanderNarbaev/opencode_initializer/commit/50985a9a5f14b0a9cb109a66e8264485c378743a))
* remove spurious fi in 17-project.sh:769 ([353e0ae](https://github.com/AlexanderNarbaev/opencode_initializer/commit/353e0aeb74d5f784b5e7d40d5d2fd0434e19e988))
* restore README.md + add framework reference (was corrupted by sed) ([44ea59f](https://github.com/AlexanderNarbaev/opencode_initializer/commit/44ea59f8f5f9523bc8ec1ea0060cf20cb363feb9))
* **security:** bump golang.org/x/text v0.3.8->v0.39.0 (CVE-2026-56852) ([cc5c7f6](https://github.com/AlexanderNarbaev/opencode_initializer/commit/cc5c7f60de3cc8884114a1c9431d1a15402ca9f3))
* test_download_verify.sh — robust wc -l fallback and arithmetic ([c3a83f3](https://github.com/AlexanderNarbaev/opencode_initializer/commit/c3a83f38558a3fe3732a66b731dbc951f196ac91))
* **test:** critical_path accepts >=5 mode scripts (v3.1.1 new.sh) ([c708c7a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/c708c7a6b81d446fac711cef8c81951945b2d85f))
* **tests:** hermetic context-bundle assertions — no machine-state deps ([8c6ff95](https://github.com/AlexanderNarbaev/opencode_initializer/commit/8c6ff952259b4dd20ff50c090c1c55fe8d23d524))
* update E2E test assertions — version pattern, line count 500+, module ref count ([f8b77d6](https://github.com/AlexanderNarbaev/opencode_initializer/commit/f8b77d689649f7a0ecd1b1920432ca036a4c20e8))
* update setup.sh line count assertion (615→651, v3.0.0 growth) ([54d3f87](https://github.com/AlexanderNarbaev/opencode_initializer/commit/54d3f877e7baedce4ffe2e48ba887ed1b86f0c37))
* **v2.0.3:** add shellcheck SC1090 disables for sourced config files in dev.sh ([708703a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/708703ab93a3e7f9ea754aebfa02d5f3271bb63e))
* **v2.0.3:** export all provider API keys from setup.sh args ([379af07](https://github.com/AlexanderNarbaev/opencode_initializer/commit/379af075d11a059e7ef54247eee5c4af95bb1c77))
* **v2.0.3:** export interactive mode gates for sourced modules ([ff47cc5](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ff47cc5f4fca2830aaa011009bf2924412cb199d))
* **v2.0.3:** export IS_WSL in chrome module, remove SC2034 suppress ([4515385](https://github.com/AlexanderNarbaev/opencode_initializer/commit/4515385250e5cd7d540bd61aa4cd1b06cf806601))
* **v2.0.3:** update setup.sh line count test 589→615 ([db476e6](https://github.com/AlexanderNarbaev/opencode_initializer/commit/db476e693aad9f34ce7f1fceff871e9076918caf))
* **v3.1.0:** restore .opencode/skills + architecture.md deleted by rogue background agents ([ee2ab96](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ee2ab96332dce72e6f8f8d58ee6c5185594adf65))
* **v3.1.1:** add --new mode handler + non-interactive DNS guards ([c5d5709](https://github.com/AlexanderNarbaev/opencode_initializer/commit/c5d5709258356aaba47df2f4ba6434078ffb2c70))


### Features

* 38-ide-plugins.sh — Veai, GigaIDE, CPU-only models, air-gapped notes ([2077b06](https://github.com/AlexanderNarbaev/opencode_initializer/commit/2077b06c77e4871ca920dea4e9ecc42f9eaae2a2))
* 55-context-bundle — opencode-context + opencode-router integration ([ba3a7c2](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ba3a7c2f5cc240ef2c458b7b8a5ce936a1d816eb))
* 8 new unit tests + test coverage & docs audit ([9898708](https://github.com/AlexanderNarbaev/opencode_initializer/commit/989870805099c337154307433a9e5a9d51c6e96a))
* add 4 unit tests (pre-session-check, webui-service, shokunin, devbox) + coverage/docs audits ([1a726c8](https://github.com/AlexanderNarbaev/opencode_initializer/commit/1a726c81f3fd2b9b242c27f53a23932ede1201b1))
* add Kimi/K3 Anthropic-compatible proxy + best-practices skills ([b7e016b](https://github.com/AlexanderNarbaev/opencode_initializer/commit/b7e016b56c694357a94f82e6c24ce4ae2821714a))
* add Moonshot kimi-k2.7-code-highspeed variant, verified against official API docs ([7950ebd](https://github.com/AlexanderNarbaev/opencode_initializer/commit/7950ebd94b3c4f76748eb43b0c0a898eb92b5953))
* add upstream tracking (.gitmodules + docs/VERSIONS.md + sync module) ([e29cf1d](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e29cf1dd6cea109d974f4a074533c9b4dc37b580))
* adopt Multi-Agent Continuous Development Framework v3.0 ([2f92b91](https://github.com/AlexanderNarbaev/opencode_initializer/commit/2f92b9157fdf0f9fa997b368cb911f6d90112ef8))
* agent-system.md + system prompts for all 15 agents + deep research report ([fa16e6d](https://github.com/AlexanderNarbaev/opencode_initializer/commit/fa16e6dbc42e4c15682610de8dc4fc1483ce864e))
* auto-start kimi-proxy on boot (systemd + zshrc fallback) ([2422857](https://github.com/AlexanderNarbaev/opencode_initializer/commit/2422857167a75ecb3085db2ea2420c4d7554baae))
* CI add go vet/test + pytest, dynamic MCP verification, fix dead code ([2c8916d](https://github.com/AlexanderNarbaev/opencode_initializer/commit/2c8916da71e1584b13ed5e574c5f69c201864bf7))
* Complete development plan — ADR docs, runbook, integration tests ([7376027](https://github.com/AlexanderNarbaev/opencode_initializer/commit/7376027fd55c98cdd5ffe2509ee86817f831b999))
* context-aware MCP selector, auto-skills, task distributor ([e9ca7d9](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e9ca7d9cc32fec26b8f362a111750320c7a998ba))
* **context:** model-aware context-budget monitoring (dev context) ([1b54bcf](https://github.com/AlexanderNarbaev/opencode_initializer/commit/1b54bcfbaa3b6ae57a4e07730776a9aeb61b09a2))
* cross-project sync utility (scripts/sync-projects.sh) ([0474ca2](https://github.com/AlexanderNarbaev/opencode_initializer/commit/0474ca2c173b4276ec6b8cc08ea3617f96f3eda0))
* **daytona:** module 61 — Daytona environment practice (CLI + declarative config) ([504449b](https://github.com/AlexanderNarbaev/opencode_initializer/commit/504449b58b28165c56b3e97ebd3ad77890aa6728))
* deep system audit - context selector, auto-skills, task distributor ([adb2ddd](https://github.com/AlexanderNarbaev/opencode_initializer/commit/adb2ddd6dda9b760278ff4f3fee073a9b399ff57))
* deepen websearch/model_router tests + translate compliance docs ([ac2d083](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ac2d0839179a30f6eeb8aa91fc281d9f37acf78f))
* DeepSeek Harness + Sandcastle + Matt Pocock skills ([352882a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/352882a2a99cdf9c59e3ab1ddb92cf56b1964696))
* **gates:** self-sync doc-counts + CI portability guards ([1f0717c](https://github.com/AlexanderNarbaev/opencode_initializer/commit/1f0717cdd0a2a1390f887d0fc970f2f50fe6b1df))
* GRACE semantics + har grace subcommand + Polomodov/turboplanner research ([73b9321](https://github.com/AlexanderNarbaev/opencode_initializer/commit/73b9321535ca789d020e67adfea275a9abd6eda4))
* **har:** meta-harness CLI v1.0.1 unifying opencode + dsh + sandcastle ([d65880a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/d65880a560b124f2b28f5d8d2c4d29b55454f793))
* **har:** ralph subcommand v1.1.0 — bounded health-convergence loop ([947985b](https://github.com/AlexanderNarbaev/opencode_initializer/commit/947985babe7e0d9d80542084436eab6a743699e8))
* Hybrid AI Architecture ADR + IDE plugins unit test ([10781ea](https://github.com/AlexanderNarbaev/opencode_initializer/commit/10781eae491c8f488c8c37f773a153de1f12c82f))
* IDE AI plugin auto-install module (38-ide-plugins.sh) ([b7b8874](https://github.com/AlexanderNarbaev/opencode_initializer/commit/b7b8874155082df6e1fde086fc1115d3e1f0bbee))
* kimi-proxy v9 (non-stream upstream, SSE wrap) + clean state ([ba7078a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ba7078a5ae378a57480e43b24f22fe1bbd237804))
* **kimi-proxy:** v14.2 dynamic payload compression for Moonshot 20KB limit ([ac84ff0](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ac84ff03d9f504464bca90e8d2d3bd360387f1b5))
* link upstream projects via git submodules ([2adc529](https://github.com/AlexanderNarbaev/opencode_initializer/commit/2adc529e7410abbfa8b63d3ea62c09fb834b2dce))
* **linux-platform:** v3.1.1 — Linux platform optimizations from DeepSeek chat history patterns ([5d543d0](https://github.com/AlexanderNarbaev/opencode_initializer/commit/5d543d0f8d617e21409e934945f91f2d2ff92765))
* M7 context/token/cost management stack ([5a31c91](https://github.com/AlexanderNarbaev/opencode_initializer/commit/5a31c918125a14824803d7153778635c33c854c8))
* **macos:** first-class macOS support — launchd services, brew branches, portable coreutils ([1d9fd67](https://github.com/AlexanderNarbaev/opencode_initializer/commit/1d9fd67805c62dd7fd219f3e6c4b013998d6cd9f))
* MCP/LSP profiles + pre-session automation + dev docs generator ([6657316](https://github.com/AlexanderNarbaev/opencode_initializer/commit/665731673f0afe35e16ea9359e6febb948737e35))
* MCP/LSP profiles manifest + M5 automation (pre-session hook, dev docs) ([ab78f40](https://github.com/AlexanderNarbaev/opencode_initializer/commit/ab78f40a0a76290905017a8c686ab8ca7ec6d376))
* Moonshot maximum config — highspeed in coding fallback, endpoint docs ([0b9993d](https://github.com/AlexanderNarbaev/opencode_initializer/commit/0b9993dc92299b9a2fb4185d825fcfb286a202c2))
* observability stack, port management, unified service layer ([1aaac59](https://github.com/AlexanderNarbaev/opencode_initializer/commit/1aaac5911fe1f010424d98f832de435c8a194e47))
* OpenCode Desktop module + tests for DeepSeek Harness & Sandcastle ([c7c8c37](https://github.com/AlexanderNarbaev/opencode_initializer/commit/c7c8c37eba7cfce1665d35b75c2d3d02a5966fe9))
* provider health-check script + .env.example template ([a8b4e7c](https://github.com/AlexanderNarbaev/opencode_initializer/commit/a8b4e7c75a206d19a07c772476511ef623195030))
* **S3:** upstream OpenCode sync — 5→23 providers ([e1403e2](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e1403e209ba17440ff627548fe3b13d9c045361e))
* **skills:** skill-audit tool — actualize skills against real usage ([8c6acab](https://github.com/AlexanderNarbaev/opencode_initializer/commit/8c6acab0c8596a587ad315650daa3f3c8cb919a1))
* test_project.sh (100 assertions) + README.ru.md translation ([31e07e3](https://github.com/AlexanderNarbaev/opencode_initializer/commit/31e07e3ac202000d8a201d80d2134f0eb7b32b5b))
* use opencode-go/kimi-k3 (works) + direct Moonshot API via env ([da3afb7](https://github.com/AlexanderNarbaev/opencode_initializer/commit/da3afb70a45963b588e5150044732875e2754288))
* **v2.0.2:** remove Moonshot/LiteLLM, restore test gates, wire dead modules ([0eff737](https://github.com/AlexanderNarbaev/opencode_initializer/commit/0eff737395ce7e8b39b7f706cb46b8b33847fe36))
* **v3.2:** docs sync + AI Gateway proxy + GUI upgrade + research ([c22dd40](https://github.com/AlexanderNarbaev/opencode_initializer/commit/c22dd409b73a1957701b0a4a861e5d1234fe091d))
* v4.0.0 — APM Integration + Multi-Agent Targets + Parallel Install ([317b16a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/317b16aae7535c5436793127492e6852f2ed7bdd))
* v4.1.0 — GitVerse Mirrors + Auto-Sync + Continuous Updates ([2320c6a](https://github.com/AlexanderNarbaev/opencode_initializer/commit/2320c6afd6adaca02ea70823d981308bbb4c7d70))
* v4.3.0 — Security Scanner + Performance Benchmark + Auto-Sync ([1601d09](https://github.com/AlexanderNarbaev/opencode_initializer/commit/1601d0919372e6111fe706587cb698dd51593f13))
* v4.4.0 — Plugin Discovery + Context Manager + Workflow Automation ([1a0720d](https://github.com/AlexanderNarbaev/opencode_initializer/commit/1a0720dc0433a8b4b9ff83b2a4d3a5ea6552fea2))
* v4.5.0 — Environment Manager + Template Engine ([15295f8](https://github.com/AlexanderNarbaev/opencode_initializer/commit/15295f800a6c59e4ad55a1c74175e4759911ac20))
* v7.0.0 — Full APM + Cloud Sync + GUI Dashboard ([178442b](https://github.com/AlexanderNarbaev/opencode_initializer/commit/178442be3e70aa86c2ac4651b3e76555d3efe5d6))
* v8.0.0 — APM manifest, mise, shell completions, SBOM, cosign ([0a2dfdb](https://github.com/AlexanderNarbaev/opencode_initializer/commit/0a2dfdbe1f88fbd8e0b779d52248ab488f1e1792))
* WAL system + Open-Orchestra + Cockpit actions + Coprocessor skill ([b25d665](https://github.com/AlexanderNarbaev/opencode_initializer/commit/b25d66564b411af14b1a486d08ce05fb7291611e))
* автостарт Grafana/Prometheus, GUI Metrics tab, Cockpit Grafana drill-down, внешняя observability ([5954385](https://github.com/AlexanderNarbaev/opencode_initializer/commit/59543851fb8108565b385845b74c1c2d9521a30e))

# Changelog

## [3.3.0] — 2026-08-24

### Added
- **Daytona environment practice** — `61-daytona.sh`: current Daytona platform CLI (legacy workspace-manager archived June 2026 is never used), declarative environments registry `~/.config/opencode/daytona/environments.json` (managed_by), `daytona-env` wrapper (list/create/status/delete/prune translating registry entries into CLI flags), `dev daytona`, health check, SKIP_DAYTONA opt-out; guides EN+RU
- **Skills audit** — `scripts/skill-audit.sh` + `dev skills`: installed-vs-registered drift (broken/unregistered/stale-config), oversize SKILL.md >400L hints, duplicate detection, optional usage evidence from recent opencode logs (`--since N`), `--json/--strict`; guide EN+RU
- **Context budget** — `scripts/context-budget.py` + `dev context`: per-model context limits consumed from routing.json cost_table SSOT; status/check/models subcommands report session usage vs the session model's maximum with WARN 77% / ACT 90% thresholds; 57-context-guard.json enriched with budget block; guide EN+RU
- **Docs IA gate** — `scripts/check-docs-parity.sh` wired into docs CI: locale-pair completeness, fatal bare-vs-suffixed conflicts; mkdocs nav Operations + Working Documents sections with generated plans/research/superpowers indexes (EN+RU); zero nav orphans

### Changed
- Version canonicalized to 3.3.0 (package.json, SCRIPT_VERSION, README×2, docs/index×2)

## Unreleased

### Added
- `har ralph` — bounded health-convergence loop (initializer/coding-agent pattern, Anthropic-style); unit test

### Changed
- Harness-engineering doctrine added to coprocessor skill; error-handling & token-efficiency conventions in CONTRIBUTING; research synthesis docs/research/2026-08-23-harness-patterns.md — adopted from industry harness literature (Habr / STRATUM / Meta-Harness / Hashimoto)

## [3.2.0] — 2026-08-22

### Context, Token & Cost Management (M7)
- 55-context-bundle.sh: context/token/cost bundle — opencode-context + opencode-router integration (installed via npm, loaded on explicit invocation)
- 56-grace-semantics.sh: GRACE semantic contracts, wired into the orchestrator as `step_grace_semantics`
- 57-context-guard.sh: context guard (compression)
- 58-provider-discovery.sh: provider auto-discovery
- 59-local-memory.sh: local memory layer
- 60-caching.sh: prompt caching stack (renumbered from 56-caching.sh to resolve the duplicate module number)

### Added
- scripts/har: meta-harness CLI v1.0.1 unifying opencode + dsh (DeepSeek Harness) + sandcastle + opencode-* plugins, incl. `har grace` subcommand
- `setup.sh --skip-caching` flag (SKIP_CACHING)
- Full macOS support: `_service_install/_service_start/_service_stop/_service_status` dispatch (systemd user units on Linux, LaunchAgents on macOS) across GUI, metrics, ChromaDB, WebUI, Ollama and DeepSeek Harness modules; `dev gui`/`dev metrics`/`dev isolated status` work on macOS; brew branches for previously apt-only fallbacks (Docker, Chrome, ZSH, Java, Node, Go, .NET, Trivy, Ollama, ...)

### Fixed
- Orchestrator: `step_caching` pointed to removed `56-caching.sh` (failed on every run); `56-grace-semantics.sh` was never sourced or step-executed; `TOTAL_STEPS` corrected 41 → 48
- Idempotency: `_step_done` added to 55-context-bundle, 58-provider-discovery, 60-caching; `_run_step` key unified with `38-ide-plugins.sh` (`step_ide_plugins`)
- opencode.json: stray `opencode-go` key removed — 22 providers, aligned with the `src/data/providers.json` SSOT
- macOS blockers eliminated: portable `_md5`/`_sha256`/`_timeout`/`_sed_i`/`_file_mtime`/`_file_size`/`_readlink_f` wrappers in helpers.sh; GNU-only sed expressions rewritten (00-core, 24-websearch, 34-observability); `${var,,}` replaced (dev.sh, oc-rpc.sh); `grep -oP` removed; OS guards in 47-lynis/48-auditd
- Canonical version aligned: README, CHANGELOG, package.json and `SCRIPT_VERSION` now all read 3.2.0 (git ground truth: latest tag was v2.0.0, 3.x line untagged)

### Docs
- All module/provider/MCP/plugin/LSP/test counts synchronized across README (EN/RU), docs site (EN/RU) and mkdocs.yml (64 modules, 726-line orchestrator, 22 providers, 24 MCPs, 21 plugins, 12 LSPs, 91 test files / 257 checks)
- Legacy `docs/ru/` pages (contradicting numbers, broken links) removed; stale `docs/comparison.md` duplicate removed; `mcpServers` → `mcp` in reference docs

## [3.1.0] — 2026-08-08

### Core Hardening (Wave A)
- WAL race protection: `_wal_locked_append()` — flock-based atomic append in helpers.sh, applied to 37-wal.sh and 44-audit.sh
- Safe-rm guard: `_safe_rm()` — blocks rm -rf on ~/.cache/opencode, HOME, /; logs blocked attempts to WAL
- Unified error strategy: `_trap_cleanup()` — canonical ERR-trap with _CLEANUP_FILES[] support, configurable via _SETUP_ERROR_STRICT
- trap ERR applied to 5 download-heavy modules (05-java, 08-go, 09-rust, 10-dotnet, 16-llm)
- DNS DRY_RUN guard in setup.sh — skips sudo tee in drun-run mode

### macOS bash 3.2 Compatibility (Wave C)
- Eliminated ALL `declare -A` from codebase: MCP_PACKAGES → parallel indexed arrays + `_mcp_lookup()`, SERVICE_PORTS → `_get_service_port()` case-dispatch, PROVIDER_REGISTRY → `_provider_reg_get()`
- Bash version detection: `_check_bash_version()` warns for bash < 4 and suggests brew install
- All 46+ modules pass `bash -n` cleanly

### Tests
- New: test_wal_race.sh (5 assertions), test_safe_rm.sh (8), test_error_strategy.sh (6), test_bash32_compat.sh (55)
- Extended: test_dryrun_dns.sh (+4 tests), test_core.sh (MCP registry migrated)

## [3.0.0] — 2026-08-08

### Breaking Changes
- Air-gap completeness: ISOLATED_CIRCUIT now gates version-check, topgrade, unattended-upgrades
- Model governance: new model-policy.json with allowlist/blocklist per deployment profile
- Audit trail: 7 WAL event types (model_call, tool_call, provider_switch, pii_redacted, ...)

### Added
- 41-constitution.sh: Constitution + spec format generator — `memory/constitution.md` at project init
- 42-hooks.sh: Lifecycle hooks framework — pre-request, post-response, pre-commit, on-error
- 43-governance.sh: Model Governance — `model-policy.json` allowlist/blocklist per deployment profile
- 44-audit.sh: Audit trail — 7 WAL event types, SHA-256 hash-chain, rotation >10MB → gzip+Qdrant
- 45-pii-guard.sh: PII Sanitizer — 9 detectors (email, phone, INN, SNILS, passport, credit card, IP, API key)
- 46-offline-bundle.sh: Air-gap offline bootstrap — `dev bundle create|list|verify`, `setup.sh --airgap`
- scripts/pii-guard.py: PII scan CLI — standalone Python script for file scanning and redaction
- Scheduled Trivy/Qodana security scanning
- 4 deployment profiles (personal/corporate/airgapped/hybrid) with enforced rules
- SBOM generation (CycloneDX)

### Fixed
- Supply-chain: 6 curl|bash → download+verify SHA256
- Dry-run: _set_dns() now respects DRY_RUN flag
- Idempotency: rm -rf ~/.cache/opencode removed from bootstrap
- WAL race condition in parallel module execution
- TOTAL_STEPS unified to 39

### Security
- SOC2 CC5.2/CC7.2/CC8.2 compliance mapping
- ISO27001 A.9.2.1/A.12.4.1/A.14.2.5 compliance mapping
- GDPR Art.32/Art.35 readiness



All notable changes to opencode_initializer will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.0.3] — 2026-08-08

### Fixed
- **Plugins regression on clean install** — 17-project.sh now writes default `~/.config/opencode/plugins.json` with 25 plugins in tiers (5 always / 9 conditional / 11 on-demand) when registry is absent
- **Missing v2.0.2 migration** — new `migrations/20260808-v2.0.2-remove-moonshot.sh`: stops kimi-proxy/litellm systemd services, pipx uninstall, config cleanup, opencode.json regeneration
- **Sudo password CLI flag deprecated** — `-s`/`--sudo-pass` marked deprecated; `SUDO_PASS` env var as preferred path; docs updated (ru+en)
- **macOS grep -P + bash4 support** — all `grep -oP` (PCRE) patterns migrated to `grep -oE` (ERE) with `sed`/`awk` fallbacks across 8 files; macOS requirements documented in README + AGENTS.md
- **Trivy CI exit-code** — `.github/workflows/security.yml`: blocking job with `exit-code: '1'` + non-blocking advisory job with `continue-on-error: true`
- **OPencode_* env naming unified** — canonical `OPENCODE_*` prefix with `OPencode_*` as deprecated backward-compat fallback across 5 modules
- **Uncovered module tests** — 9 new test files: java, chromadb, rag, dotfiles, mise, best-practices, upstream-sync, sync-providers (Python), sync-agents (Python)
- **Health mode coverage** — +2 new checks: model router, embed proxy; total 128+ checks in 12 sections
- **dev doctor** — `cmd_doctor()` wired for pre-session provider & model validation
- **ShellCheck sweep** — 24 SC2034 (unused variables) eliminated; 4 SC1090 (non-constant source) suppressed; `shellcheck -S warning` = 0 across all modules

### Added
- `dev doctor` CLI command for pre-session checks
- macOS documentation: bash>=4 + GNU grep requirements, `declare -A` known limitation


### Security
- Sudo password no longer accepted via CLI flag (prevents `ps`/history leakage)

## [2.0.2] — 2026-08-03

### Removed
- **Moonshot/Kimi provider and kimi-proxy** — dropped along with the LiteLLM local gateway (wave v2.0.2)
  - Deleted modules `25-litellm.sh`, `39-kimi-proxy.sh` and scripts `kimi-anthropic-proxy.py`, `litellm-force-temp.py`, `kimi.sh`
  - Removed Moonshot/LiteLLM from provider registry, opencode.json configs, health checks, and docs
  - Local isolated-circuit backends are now: Ollama (:11434), vLLM (:8000), SGLang (:30000)

### Fixed
- **Test harness gate** — 23 test files defined their own `assert()` and never exited non-zero, so `run_tests.sh` and CI reported PASS despite real failures; all test files now exit non-zero on failure
- 7 previously silent test failures: stale kimi assertions in `test_model_router.sh`, dangling `zai` fallback refs in root `opencode.json` (caught by `test_providers.sh`), stale `/v1/models` literal in `test_isolated.sh`
- Dead modules wired into the orchestrator: `31-cockpit.sh` (Cockpit TUI), `32-isolated.sh` (Isolated Circuit), `33-services.sh` (Service Configuration Layer) were never sourced by `setup.sh`
- Documentation drift: module/provider/test counts in AGENTS.md and README, `docs/VERSIONS.md` endpoints, LiteLLM references across docs (en+ru)

### Changed
- Provider registry: 22 providers (19 cloud + 3 local: Ollama, vLLM, SGLang)
- `dist/` build artifacts now git-ignored

## [2.0.1] — 2026-07-27

### Added
- **kimi-proxy v14.2**: dynamic payload compression for Moonshot API's undocumented ~20KB request body limit
  - Sticky tools (bash/read/write/edit/grep/glob) always included first
  - Progressive trimming: max 10 tools, 15 messages, truncated descriptions
  - IPv4-only upstream workaround, SSE streaming, `reasoning_content` stripping
  - Tunable via `KIMI_PROXY_*` environment variables
  - VPN requirement documented for RU networks

> **Note:** Moonshot/Kimi support (including kimi-proxy) was subsequently removed in v2.0.2.

## [2.0.0] — 2026-07-03

### Added
- `30-infra.sh`: Infrastructure provisioning — PostgreSQL + Qdrant + Redis + Prometheus + Grafana + MemoryLayer via Docker Compose
- `31-cockpit.sh`: Cockpit TUI server management daemon (7-tab TUI + web GUI)
- `32-isolated.sh`: **Isolated Circuit Mode** — air-gapped / offline-first LLM operation
  - Flag: `--isolated` / `--no-isolated` CLI, `ISOLATED_CIRCUIT=true` config, env var
  - Local OpenAI-compatible backends: Ollama (:11434), LiteLLM (:4000), vLLM (:8000), SGLang (:30000)
  - Auto-detection of running backends at `/v1/models`
  - Config persist: `~/.config/opencode-setup/setup.conf`
  - `dev isolated on|off|status` CLI command
  - Cockpit TUI: `[ISOLATED]` indicator in header
- **z.ai (GLM-5.2)** provider — critical for RU/CN markets, OpenAI-compatible API
- **OpenRouter** provider — aggregator access to 100+ models via single API key
- **Alibaba Qwen3.7** provider — native SDK in opencode
- **DeepInfra** provider — fast inference, competitive pricing
- **Model Routing Intelligence** (`36-model-router.sh`) — task-based model selection
  - 8 task profiles: coding, reasoning, fast, agentic, budget, vision, isolated, ru_cn
  - Cost table with per-1M-token prices from models.dev
  - `dev models <task>` CLI command for recommendations
  - `dev models install <model>` for local model download via Ollama
  - `dev models list-local` for installed local models
- **Web GUI** — full management interface (port 4200)
  - 9 sections: Overview, Providers, Model Router, MCP, LSP, Infrastructure, Isolated Circuit, Backup, Logs
  - Real-time status of all providers, MCP/LSP servers, infrastructure services
  - Toggle Isolated Circuit, create backups from browser
- MemoryLayer AI memory: Docker backend + Ollama embed proxy (mxbai-embed-large, 1024-dim) + systemd auto-start
- Embed proxy: `scripts/embed-proxy.py` — bridges Ollama embeddings to MemoryLayer API format
- `opencode-embed-proxy.service`: systemd user service for Ollama embedding proxy
- Observability stack: Prometheus (:9090) + Grafana (:3001) with auto-provisioning
  - Infrastructure overview dashboard (container status, PostgreSQL, Redis, Qdrant, uptime)
  - Agent performance dashboard (token usage, cost by provider, model success rate)
- **Corporate proxy support** — HTTP_PROXY, HTTPS_PROXY, CURL_CA_BUNDLE in _curl()
- **Config backup/restore** — `dev backup create|list|restore`
- **Pre-session check** — all 24 providers, local backends, model recommendations, infra status
- **MCP/LSP post-install verification** — reports installed vs missing counts
- Go apt fallback in `08-go.sh`: if direct download fails, use ppa:longsleep/golang-backports
- Unit tests: `test_infra.sh`, `test_cockpit.sh`, `test_isolated.sh`, `test_providers.sh`, `test_observability.sh`, `test_embed_proxy.sh` (105+ new assertions)
- CI: Python syntax check, Go format check, opencode.json validity check, cross-distro matrix (Fedora, Debian, Ubuntu)
- Critical audit + provider/LLM ecosystem analysis + requirements specification (`docs/research/`)

### Changed
- Module count: 29 → 39
- Module numbering fixed: 22-mise→29-mise, 32-observability→34-observability, 33-gui→35-gui
- `26-providers.sh`: 15→20 cloud + 4 local OpenAI-compatible providers (24 total)
- `18-opencode-json.sh`: `_build_providers()` supports ISOLATED_CIRCUIT mode + z.ai/OpenRouter/Alibaba/DeepInfra
- `00-core.sh`: ISOLATED_CIRCUIT auto-load from config, version v2.0.0
- `setup.sh`: version v2.0.0, 561 lines
- opencode.json: z.ai provider added with fallback chain
- Model IDs verified against models.dev: Grok 4→4.3, Kimi K2→K2.7 Code, Claude→Opus 4.8, GPT-5→5.5, Gemini→3.5 Flash, Qwen3→3.7 Plus
- `pre-session-check.sh`: expanded from 5 to 24 providers + local backends + model recommendations
- `helpers.sh`: corporate proxy support (HTTP_PROXY, HTTPS_PROXY, CURL_CA_BUNDLE)
- `12-mcp-lsp.sh`: post-install MCP/LSP verification
- `34-observability.sh`: Grafana provisioning volumes mounted
- AGENTS.md: full rewrite with all 39 modules, 24 providers, model routing, v2.0.0
- Cockpit: 7-tab TUI (F1 System, F2 Plugins, F3 GPU/Models, F4 Sessions, F5 Tasks, F6 Logs, F7 Infra) + `[ISOLATED]` indicator
- Cockpit: Web GUI with 9 management sections
- GUI: rewritten from stub to full management interface (server.js + index.html)

### Fixed
- MemoryLayer: backend not running — deployed Docker container + Ollama embed proxy pipeline
- `test_infra.sh`: isolated from real config (uses temp dir), +4 new assertions
- `test_core.sh`: version assertion updated for v2.0.0
- `test_helpers.sh`: version assertion updated for v2.0.0
- `test_modules.sh`: line count bounds adjusted for 561-line orchestrator
- Duplicate module numbers resolved (22 and 32)

## [Unreleased]

### Added
- GPU workload benchmarks for backend selection tuning
- Cross-platform CI matrix expansion (macOS, ARM)

## [1.1.0] — 2026-06-26

### Added
- **Hardware auto-detection**: multi-vendor GPU (NVIDIA, AMD ROCm, Intel Arc) + NPU (Ryzen AI, Meteor Lake) + Apple Silicon detection
- **LiteLLM API Gateway**: OpenAI-compatible `/v1` endpoint unifying Ollama, vLLM, SGLang backends with auto-routing and fallback chains
- **SearXNG Web Search**: self-hosted private search engine + sanitizer proxy (strips internal hosts/IP/PII)
- **CI/CD Headless Mode**: `--ci` flag for lightweight OpenCode CLI + essential MCPs (5 steps, no GUI, no Docker, no ZSH)
- `22-webui-service.sh`: Open WebUI systemd user service for auto-start on login
- `23-just.sh`: just task runner with default justfile
- `24-websearch.sh`: SearXNG + sanitizer proxy
- `25-litellm.sh`: LiteLLM OpenAI-compatible local API gateway
- `26-providers.sh`: 15+ LLM provider registry (OpenAI, Anthropic, Google, Mistral, Groq, Together, Cohere, Fireworks, Cerebras, Perplexity) with session switching
- `27-dotfiles.sh`: chezmoi dotfiles manager for team config sharing
- `28-devbox.sh`: Devbox Nix-based isolated dev environments
- `22-mise.sh`: mise-en-place universal tool version manager
- WebUI auto-install via `uv tool install open-webui` (Docker-less alternative)
- Multimodal support: whisper.cpp (speech-to-text), stable-diffusion.cpp (image generation), llava (vision)
- Multiple interaction modes: TUI (terminal UI), JSON output, RPC server, Python SDK
- ONNX Runtime cross-platform model portability
- Env-var substitution for token/credential propagation
- `--mimo-key`, `--moonshot-key`, `--minimax-key` CLI flags
- `--gitlab-token`, `--gitverse-token`, `--google-maps-key` CLI flags
- RAG System module (`21-rag.sh`) as optional component
- Architecture-aware LSP downloads (arm64 + amd64)

### Changed
- Module count: 24 → 33 (21-rag, 22-mise, 22-webui-service, 23-just, 24-websearch, 25-litellm, 26-providers, 27-dotfiles, 28-devbox)
- Step count: 23 → 29 in orchestrator
- `16-llm.sh`: rewritten with multi-vendor GPU/NPU detection and optimal backend selection
- Health checks: 60+ → 65+

### Fixed
- ChromaDB systemd service: proper working directory and restart policy
- Ollama systemd service: WantedBy=default.target for auto-start
- Open WebUI: runs as systemd user service, survives reboots
- Version consistency: all files now v1.1.0
- CI test.yml: fixed paths `lib/` → `src/lib/`, `modes/` → `src/modes/`
- Removed dangling `WALEOF` word in 17-project.sh
- `sudo apt-get` → `_sudo` in 05-java.sh
- `cmd.exe` proxy detection guarded behind WSL check
- `return 1` crash in 15-security.sh replaced with safe `return 0`
- All curl calls: added `--retry 3 --retry-delay 2`
- Secrets: added GITLAB_TOKEN, GITVERSE_TOKEN, GOOGLE_MAPS_KEY
- topgrade systemd service: flexible path detection
- 17-project.sh backup dir `~/agi` → `~/projects`

## [1.0.0] — 2026-06-22

### Added
- Initial public release of OpenCode Initializer
- 8 programming languages (Java 25, Node.js 24, Python 3.14, Go 1.26, Rust 1.96, .NET 10, Kotlin, Zig)
- 21 MCP servers for AI-assisted development
- 15+ OpenCode plugins (token-tracker, dcp, swarm, goal-mode, vibeguard, orchestrator, notify, pty, snip, snippets, envsitter-guard, command-inject, ignore, auto-fallback)
- 13 LSP servers (gopls, rust-analyzer, tsserver, pyright, omnisharp, yaml, marksman, taplo, lua, zls, bash, dockerfile, css/html/json)
- Infrastructure: Docker, ChromaDB + Muninn, GPU/LLM runtimes (Ollama, vLLM, SGLang, Open WebUI)
- ZSH + Oh My Zsh + Powerlevel10k with 18 plugins
- Google Chrome + ChromeDriver (WSL2-aware)
- CLI `dev` tool for post-install management
- Auto-update via systemd weekly timer + topgrade
- Cross-distro support (apt/dnf/pacman/apk/zypper/brew)
- Russian mirrors for network-constrained environments
- Progress tracking with retry logic and exponential backoff
- WSL2 optimization (DNS fix, memory limits, mirrored networking)
- Comprehensive test suite (unit, integration, E2E)
- ShellCheck CI on every push/PR
- Full open source documentation (README, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, CHANGELOG)
- GitVerse mirror

[Unreleased]: https://github.com/AlexanderNarbaev/opencode_initializer/compare/v2.0.0...main
[2.0.0]: https://github.com/AlexanderNarbaev/opencode_initializer/compare/v1.1.0...v2.0.0
[1.1.0]: https://github.com/AlexanderNarbaev/opencode_initializer/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/AlexanderNarbaev/opencode_initializer/releases/tag/v1.0.0
