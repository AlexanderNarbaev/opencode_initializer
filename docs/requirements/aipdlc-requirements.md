# Specification: the system of software development (AIPDLC)

> **Date:** 2026-12-25
> **Status:** the requirements of the system; the waves of
> [the plan](../plans/aipdlc-vision-2027.md) are the work that closes them
> **Replaces:** `docs/research/requirements-specification.md` (2026-07) — that
> one described the requirements of an *installer* of machines

## Why this specification exists

The specification of 2026-07 answered "what does an installed machine
have". This one answers "what does a system of software development do".

The difference matters because the questions are different. An installer is
finished when the machine is set up, and its requirements are about
components: servers, providers, languages, plugins. A system of software
development is finished when **the software it writes lives** — and its
requirements are about behaviour: what the system does with the work it is
given, what it does when the software it wrote degrades, and how it knows
that it is getting better.

Three things follow from that, and they are the reason this document is
written as requirements and not as a list of features.

1. **Every requirement is checkable by a machine.** A requirement that only
   a person can judge is a wish. Every FR below names the check that
   proves it, and the wave that carries it.

2. **The requirements are the plan.** The plan says which requirement is
   closed and which is not; the requirement says what closing it means. The
   two cannot disagree, because both are read from the same registry.

3. **The system must know how it is doing.** A system that writes software
   and cannot say what it spent, what it read, or whether the result got
   better, cannot improve and cannot be trusted. Measurement is therefore
   not a feature of the system: it is a requirement of it.

---

## Part 1 — The requirements

### FR-001 — The system develops software that lives

**The system MUST take a task from any source and carry it to a release:
the work is planned, an agent does it, the checks of the project decide
whether it succeeded, and the result is placed somewhere that runs, and the
system names that placement.**

- The release MUST be named by what it is: the artifact, its version, its
  digest, the task that produced it, the target, the time.
- The system MUST be able to say what is running now, and which task made
  it.
- Checks: `aipdlc release list` names the release and its task; the record
  of the release is in the registry and fits the contract; the panel shows
  the card of the releases.
- Wave: **W1**. Criterion: **C5**.

### FR-002 — The system watches what it released, and the watch opens the incident

**The system MUST be able to watch a release, and a degradation of it MUST
become an incident of the machine that names the release it came from.**

- The watch MUST state what is watched, how it is watched, and the
  condition that says it is well.
- The first watch MUST be the check of the project, run against the
  **running** artifact and not against the tree: a check that runs against
  the tree says nothing about what the user gets.
- A failed watch MUST become an incident proposed by the machine and
  confirmed by a person — the same way every other lesson is.
- The incident MUST carry the release in its references.
- Checks: a degraded release opens an incident that names the release; the
  incident is proposed before it is confirmed.
- Wave: **W2**. Criteria: **C6, C7**.

### FR-003 — The system learns from what happened, and only from what a person confirmed

**A candidate lesson MUST stay a guess until a person confirms it. A
confirmed lesson MUST become something the system does differently: a new
item of the checklist, a new rule, a new check that runs.**

- The cycle MUST be the same on the machine of the person and in the
  cluster: incident → candidate lesson → confirmation → checklist and
  rules grow → the rule runs as a check of the verdict.
- A confirmed lesson MUST be applicable in both places: the same lesson,
  the same check, the same verdict.
- Checks: the cycle of the lesson ends with a check that runs; the
  parity of the two places holds for the cycle.
- Wave: **closed** — proven live in a cluster.
- Criterion: **C4**.

### FR-004 — The person controls the work at any moment

**A change of the priority MUST change the order of the plan at once, in
every place, and the plan MUST show the state, the owner, the checks and
the forecast of every task.**

- The order MUST be read from the tasks, not kept: a change of the
  priority is a change of the order without a step in between.
- The forecast MUST come from the history of the work of both places, and
  a task with no history MUST say that it has none — a forecast that is
  made up is worse than no forecast.
- The walls of a task MUST be the tasks that have to be done before it,
  and a wall that does not exist MUST NOT be a wall.
- Checks: the test of the planner; the plan of the machine and the plan of
  the panel are the same plan.
- Wave: **closed**.
- Criteria: **C2, C3**.

### FR-005 — One product, two executors

**The protocol of the work MUST be the same wherever the work is done. The
machine of the person and the cluster MUST be two executors of one system,
not two systems.**

- The task, its acceptance, its checks, its verdict and its history MUST
  be the same in both places.
- The registry of the knowledge MUST be shared: a lesson confirmed in one
  place MUST be applicable in the other.
- The parity MUST be checked by a machine, on every push.
- Checks: the scenario of the parity runs in both places; a push that
  breaks the parity does not go green.
- Wave: **W4**. Criterion: **C9**.

### FR-006 — The system develops itself

**The development of this system MUST be work of this system. Its tasks
MUST live in its registry, its incidents MUST be its incidents, its
lessons MUST be its lessons, and its checks MUST be its verdict.**

- The plan of the project MUST be the plan of the system, and it MUST be
  readable by the person of the machine at any moment.
- A lesson learned while building the system MUST become a check that runs
  on the tasks of the system afterwards.
- The wave of the project MUST be read from the registry, not from a file
  that nobody reads.
- Checks: the gate of the registry proves that the work of the repository
  was planned and verified by the system; `aipdlc plan` prints the plan of
  the waves.
- Wave: **W3**. Criterion: **C8**.

### FR-007 — The system reads only what is relevant, and the context stays clean

**The system MUST pass to the agent, on every step, only the part of the
context that is relevant to that step. The context MUST stay within its
budget by compaction that is faithful, and the rules of the machine MUST
survive the compaction exactly.**

This requirement is the reason the system exists as an agent system and
not as a script runner. Three facts from the research of the field shape
it:

- **Context rot comes before the limit.** Performance degrades long before
  the context window is full; the wall that matters is soft, and a system
  that waits for the hard wall pays for it in quality.
- **Compaction is lossy by design, and can cost up to 20 points of
  quality** when it discards more than it should.
- **Rules are what gets lost.** In measured production configurations, a
  compaction dropped the constraints and the preferences of the task in
  80% of cases. For this system the rule of a confirmed lesson is exactly
  such a constraint, and a rule that is dropped is a lesson that is
  forgotten.

Therefore:

- The system MUST measure the context of every step: how many tokens were
  sent, what part of it was relevant, and what the budget was.
- The system MUST NOT let the rules of the machine — the checklist, the
  confirmed lessons, the checks of the task — be summarised away: they
  MUST be re-injected verbatim at every step.
- Compaction MUST be faithful: it MUST drop or truncate, and MUST NOT
  rewrite in its own words. A rewritten summary may say something the
  original never said.
- Every removal MUST be recoverable from the history of the run: a wrong
  removal costs a restore, not a loss.
- The economy of the context MUST be measured against a baseline, and the
  quality MUST be measured too — a saving that costs quality is not a
  saving.
- Checks: the run of a long task reports the tokens of every step; the
  rules of the machine are present in every step of the context; a
  compaction of a run is restored without a loss; the quality of the
  result with compaction is not worse than without it by a bound that is
  written down.
- Wave: **W7** (new — see below).

### FR-008 — The system knows what it costs, and it knows whether it got better

**The system MUST measure the run: the time, the tokens, the money, and
the quality of the result. A change of the system MUST be judged by those
numbers and not by the feeling of the person.**

- Every run MUST carry its measurement: the duration, the tokens of every
  step, the cost, and the verdict.
- The history of the forecast MUST be the history of the real runs, and
  nothing else: a history that carries the runs of a test is a forecast
  that lies about every task.
- The system MUST be able to compare two ways of doing the same work — a
  change of the prompt, a change of the model, a change of the context
  policy — and say which one was better, at what cost, and with what
  quality.
- The measurement MUST be comparable across the machine and the cluster.
- Checks: the run carries its measurement; the forecast comes from the
  history of the real runs; a comparison of two ways of doing a task is
  reproducible.
- Wave: **W7** (new).

### FR-009 — The system is ready for the models of tomorrow

**The system MUST NOT bake in the abilities of one model. The way it asks
a question, the way it reads an answer, and the way it judges the answer
MUST be replaceable, and the replacement MUST NOT require a rewrite of the
system.**

- The parts that talk to a model MUST be behind one boundary, and every
  other part of the system MUST work without knowing which model answers.
- A new model MUST be usable by the change of a configuration, and its
  abilities — a longer context, a tool call in a new shape, a cheaper
  price — MUST be usable without a change of the core.
- The checks of the project MUST decide the quality of the work, so that
  a better model is recognised by the result and not by the opinion of
  the person.
- Checks: the core of the system does not name a model; a task runs with
  two different models without a change of the code of the system; the
  verdict of the two is comparable.
- Wave: **W6** (with the peers).

### FR-010 — The system is observed, and the observation is a work item

**Every part of the system that runs MUST be observable, and a failure
that lasts longer than its bound MUST become a task of the system that the
person sees in the plan.**

- The operator MUST expose the metrics of the work: how many runs, of
  which executor; how many tasks in each phase; how many verdicts of each
  kind.
- The rules of the alarms MUST be in the registry of the machine, and an
  alarm MUST be a task: it has an order, an owner and a wall.
- An alarm that nobody hears is not an alarm: the person MUST see the
  alarm in the plan of the system.
- Checks: a failure that lasts longer than the bound is a task in the
  plan; the rules of the alarms are in the registry.
- Wave: **W5**. Criterion: **C10**.

### FR-011 — The system works with the products around it

**The system MUST be able to take work from a tracker, to answer another
agent about its state, and to share its memory with the team.**

- The sources of the work MUST be pluggable, and a source that is on MUST
  be asked on every turn — a source that is not asked is invisible, and
  invisible is not the same as empty.
- The system MUST answer by MCP what it is doing, what it learned and what
  it plans, and the answer MUST be the answer of the core and not a second
  one.
- The registry of the knowledge MUST be shareable with the team.
- Checks: an agent of another system asks a question and gets the answer of
  the core; the source that is off is said in the lines of the pull.
- Wave: **W6**.

### FR-012 — The system serves one person first, and a team afterwards

**The system MUST work for one person on one machine with no server and
no cluster, and it MUST be able to grow into a system of a team with a
shared registry and a shared control plane — without the first mode
becoming a degraded version of the second.**

The decision of the person of the machine (2026-12-26): the audience is
both, and the first one to be finished completely is the individual
developer. The enterprise mode is not a condition of use.

- The local mode MUST NOT require a server, a database or a cluster: the
  person of the machine installs the machine and works.
- The team mode MUST NOT be a second product: the same core, the same
  contracts, the same registry — with the registry shared instead of
  local, and the executors distributed instead of local.
- The system MUST NOT bind the life cycle of the development to
  Kubernetes: the cluster is an executor and a placement, and a person
  without a cluster is not a person without the system.
- What the individual mode cannot do MUST be named and not hidden: the
  registry is local, the executors are local, and the history of the work
  belongs to the person.

**Checks:** the local mode runs with no server and no cluster; the same
task of the same contract runs in both modes; the mode is named by the
system, and the system does not pretend that the local mode is the team
mode.

- Wave: **W0** (the integrity of the system comes before the growth of
  it).
- Criteria: **C15, C16**.

### FR-013 — The state of the machine is durable, and it is not lost

**The state of the work MUST survive the end of the machine, and a
concurrent writer MUST NOT lose its update. The memory of the machine
MUST NOT be a file that two writers rewrite.**

- The operational state of the machine MUST be written in a way that a
  crash does not lose: a write that was half-done must not be read as
  the truth.
- A record that cannot be read MUST be said, and not skipped in silence:
  a memory that quietly lost a record shows an incomplete state as a
  complete one.
- The format of the exchange MUST remain: the memory of the machine is
  still exportable, still a bundle that can be carried, still a log
  that can be read — the machine reads it from a place that can be
  trusted, and writes the format of the exchange beside it.

**Checks:** the state of the machine survives the end of the process in
the middle of a write; two writers of the same registry do not lose an
update; a damaged record is said.

- Wave: **W0**.
- Criterion: **C17**.

### FR-014 — The acceptance of a task is checked by something that runs

**The acceptance of a task MUST be checked by a check that can be run and
that has an expected result. The presence of a file is NOT the proof of
the acceptance.**

The acceptance says what "done" means, and the meaning must be provable:
"the authorisation works when the token expires" cannot be proved by the
existence of the file `auth.go`.

- Every acceptance criterion MUST be bound to a check: a script, a
  test, a query, or an evaluation.
- The check MUST have an expected result, and the verdict MUST say which
  criterion the check proved.
- An acceptance criterion that has no check MUST NOT be met, and the
  verdict MUST say that it was not proved.
- The human wording of the criterion MAY stay in the language of the
  person: the description is for the person, and the proof is a thing of
  its own.

**Checks:** the verdict names the criterion that each check proved; an
acceptance criterion without a check is not met.

- Wave: **W0**.
- Criterion: **C18**.

### FR-015 — The system is one product in any environment

**The system MUST work the same on a machine of a person, in a cloud, in a
corporate network and in a cluster, with one core, one set of contracts and
one registry of knowledge.**

- The environment MUST be a property of the run, not of the program: the
  same task, the same protocol, a different executor.
- The contracts MUST be the same in every environment, and the gate of the
  contracts MUST check that the code and the contracts speak the same
  shapes.
- Checks: the parity of the two places; the gate of the contracts; the
  task of the machine and the task of the cluster are one task.
- Wave: **closed** in the hand; the machine check of it is **W4**.
- Criterion: **C1**.

---

## Part 2 — The scenarios of a user

Each scenario is a story of a person with an acceptance that a machine can
check. The waves are checked against them.

### S1 — The client asks for something new while the old thing runs

> A client wrote: "the report must show the week, not the day." The system
> turns the words into a task, plans it next to the work that is running,
> hands it to an agent, checks what came of it, releases it, and says
> which release it was and what it changed. The client sees the new thing
> running.

**Acceptance:** a task from a person or a client reaches a release, and the
system names that release and the task that produced it. *(FR-001)*

### S2 — The software degrades in production

> The report became ten times slower at 09:00. The watch says so. The
> system opens an incident, links it to the release that changed that path,
> proposes what the lesson of it is, and a person confirms or refuses the
> lesson.

**Acceptance:** a signal from outside the machine becomes an incident, and
the incident names the release it came from. *(FR-002, FR-003)*

### S3 — The lesson changes the machine itself

> The incident of the slow report was confirmed as a lesson. From that day
> the checklist of every task in that area carries the check that would
> have caught it, and the rule of it runs as a check of the verdict.

**Acceptance:** a confirmed lesson is a check that runs — in the machine and
in the cluster. *(FR-003)*

### S4 — The person changes the priority at any moment

> The boss says: "the migration is more important than the report." The
> system re-plans at once, and everybody sees the new order, the walls
> and the forecast.

**Acceptance:** the change of the priority changes the order in the plan of
every place at once, and the forecast says what the change costs. *(FR-004)*

### S5 — The system develops itself

> The project of the system is developed by the system: its tasks live in
> its registry, its incidents are its incidents, its lessons are its
> lessons, and its own checks are its verdict.

**Acceptance:** the work of this repository is planned and verified by the
system of this repository, and the gate of the registry can prove it.
*(FR-006)*

### S6 — Two places, one product

> The same task is done on the machine of the person and in the cluster,
> and the protocol, the acceptance, the checks and the verdict are the
> same. The cluster is a different executor, not a different system.

**Acceptance:** the parity test runs on every push and compares both
places. *(FR-005, FR-015)*

### S7 — The long task does not drown in its own context

> The task lasted two hours and read a hundred files. The agent kept
> working, the context stayed within its budget, the rules of the machine
> were in front of it at every step, and the result was as good as the
> result of the same task without the compaction.

**Acceptance:** the run reports the tokens of every step; the rules are in
every step; the quality with compaction is not worse than without it by a
bound that is written down; the tokens are fewer. *(FR-007, FR-008)*

### S8 — The system answers another agent

> An agent of another system asked: "what is the machine learning and what
> does it plan?" It got the answer of the core — the same answer the panel
> shows — and it left with the task it wanted.

**Acceptance:** the answer of the tool is the answer of the core. *(FR-011)*

---

## Part 3 — The criteria of readiness

| # | Criterion | Requirement | Check | State |
|---|---|---|---|---|
| C1 | One core, one set of contracts, one registry | FR-015 | parity, gate of the contracts | holds |
| C2 | The order, the walls and the forecast are visible | FR-004 | the plan, the card of the panel | holds |
| C3 | A change of the priority re-plans at once | FR-004 | the test of the planner | holds |
| C4 | An incident becomes a confirmed lesson, and the lesson becomes a check that runs | FR-003 | the test of the cycle | holds |
| C5 | The system releases what it built, and names the release | FR-001 | `aipdlc release list` | **open** |
| C6 | The system watches what it released, and opens an incident | FR-002 | the incident names the release | **open** |
| C7 | The incident names the release it came from | FR-002 | the references of the incident | **open** |
| C8 | The system develops itself | FR-006 | the gate of the registry | **open** — in progress |
| C9 | The parity runs on every push | FR-005 | the cluster in CI | **open** |
| C10 | Every part is observed, and an alarm is a task | FR-010 | the rules of the alarms | **open** |
| C11 | The context stays clean, the rules survive, the quality holds | FR-007 | the run of a long task | **open** |
| C12 | The system knows its cost and knows whether it got better | FR-008 | the comparison of two ways | **open** |
| C13 | The system is ready for the models of tomorrow | FR-009 | two models, one core | **open** |
| C14 | The system works with the products around it | FR-011 | the answer of the MCP | **open** |
| C15 | One person can use the system with no server and no cluster | FR-012 | the local mode runs alone | **open** |
| C16 | The team mode is the same product, not a second one | FR-012 | the same contract in both modes | **open** |
| C17 | The state of the machine survives a crash and a concurrent writer | FR-013 | the registry under a crash | **open** |
| C18 | Every acceptance criterion is bound to a check that runs | FR-014 | the verdict names the criterion | **open** |

Four are closed. Fourteen are open, and they are in eight waves.

---

## Part 4 — The waves

| Wave | Closes | What it is |
|---|---|---|
| **W1** — the release | C5 | the system puts what it built somewhere and names it |
| **W2** — the watch | C6, C7 | the system watches what it released and opens the incident |
| **W3** — the system develops itself | C8 | the project lives by the contracts of the system |
| **W4** — the parity on every push | C9 | kind in the pipeline; a broken parity does not go green |
| **W5** — the alarms | C10 | a failure that lasts is a task the person sees |
| **W6** — the peers and the models | C13, C14 | MCP to other agents, trackers, the boundary before the model |
| **W7** — the context and the measure | C11, C12 | the context stays clean, the rules survive, the cost and the quality are known |

The waves above are the whole of the waves: **W1 through W7**. A wave that
is not in this table is not a wave, and a requirement that names a wave
that is not in this table is a requirement that names nothing.

**W7 is new** and was written because of the requirement of the context.
The modules of the context (`52-context-selector`, `55-context-bundle`,
`57-context-guard`, `60-caching`) exist in the project and are reachable,
but **the core of the system does not use them**: the run of a task sends
the context of the harness as it is, measures nothing, and the verdict
knows nothing about the tokens or the quality. The measuring exists
(`scripts/eval-runner.sh`) but is called only from tests.

The order of the waves is the order of what they make possible: the
release before the watch, the watch before the alarms, the context before
the measure of the quality.

---

## Part 5 — The rule of this specification

A requirement is closed when a machine checks it, and the check is in the
pipeline. A requirement that a person calls closed is not closed.

Both the requirements and the waves live in the registry of the machine:
`knowledge/tasks.jsonl` holds the tasks, and `aipdlc plan` prints them in
the order they are taken. The plan of the waves and this specification
cannot disagree, because a task of the wave that does not serve a
requirement is a task that serves nothing.
