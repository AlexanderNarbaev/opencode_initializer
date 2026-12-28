# AIPDLC product requirements

The current evidence for each criterion is available through `bash dev.sh aipdlc readiness --json`. Dated implementation notes describe their original trials. See the [W9 scope](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/requirements/aipdlc-w9.en.md) and the [wave plan](../plans/aipdlc-vision-2027.md) for acceptance boundaries.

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

**What is done (2026-12-27):** the release is a task. It is the same work
of the machine as everything else — a requirement, criteria that say what
"done" means, an attempt, evidence, and a person who accepted it. What is
different is that it carries what goes out into the world: the artifact
with the digest that says what it is, the attestation that says what was
checked, and the way back.

The attestation is checked against the **file**, and not against the
record: a thing that changed after the attestation was not checked, and
the release says so. Nothing goes out without a person, and the release
that has no way back written down is refused **before** it goes out — the
release that nobody could take back is the release that nobody should
have made.

**W9 evidence.** An approved static artifact can be placed in the local Docker pilot. The operator verifies the running digest and rehearses rollback. See the [release procedure](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/guides/aipdlc-release.en.md).

- Wave: **W4**. Criterion: **C5**.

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
- Wave: **W5**. Criteria: **C6, C7**.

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
- Wave: **W6**. Criterion: **C9**.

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
- Wave: **W1**. Criterion: **C8**.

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

**What is done (2026-12-27):** the **manifest of the context**. Every step
says what it got and what it did not: the parts that the step is about,
the parts that carry a word that matters, and the parts that were left
behind — with the rule that chose each of them. The weight of a part is
**measured**, and not guessed: it is the cost of carrying it.

The manifest is what makes the compaction **faithful**: a compaction that
does not say what it dropped cannot be checked, and a compaction that
cannot be checked is a guess. And the compaction is **recoverable**: the
parts that were left keep their digests, so that a step that finds it
needs something can ask for it back.

**W9 evidence.** The [controlled context trial](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/guides/aipdlc-context.en.md) retains mandatory rules and restores omitted inputs by digest. Its result applies to controlled steps. A separate focused model prompt produced a compile error.

- Wave: **W3**.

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
- Wave: **W3**.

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

**What is done (2026-12-27):** there is **one boundary before the
model**, and it is `core/model`. Everything that touches a model goes
through it: the choice of the model, the route of the provider, and the
price of the token. The core of the system does not name a model, and a
new model is usable by the **change of a configuration** — the routing of
the machine is a data file that the person of the machine writes.

And the **executor is chosen by what came of it**, and not by habit: the
risk comes first (a way that does more harm than another way is not
chosen, whatever it brought), the result comes second (the way that made
more good work wins), and the cost comes last. A way that was never
tried is named as a candidate, and not chosen: the machine does not
guess.

**Automatic selection.** An external policy defines permitted ways,
risk, minimum sample size and the noise threshold. Comparable attempts
with traceable evidence inform the choice. Unreviewed successful runs
cannot increase the acceptance rate. A paired control can run on the
same inputs within a reserved budget. Its output never reaches the project
and its verification result carries no human approval.

- Wave: **W7**.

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

**What is done (2026-12-27):** the watch of what went out is the same
work of the machine as everything else. A signal is watched, the answer
of it is compared with what was expected, and a degradation opens an
**incident that names the release** — the incident of a thing that went
wrong is the incident of that thing, and not of the machine in general.
The incident carries the observation that opened it: what was watched,
what was seen, and what was expected. An incident that says nothing about
what was watched is a story, and a story does not become a lesson.

And the alarm **becomes a task**: the work of the fix is in the plan with
the other work, with an order and a wall, and it names the incident it
came from and the release that degraded.

The rules of the alarms **are in the registry** of the machine:
`src/data/alarms.json` names the signals, what is expected of them and
the threshold that was crossed. The person of the machine writes that
file, and the machine reads the expectation of the signal out of it —
the command line only names the signal.

**W9 evidence.** The pilot polls its local Docker target for a bounded interval. Sustained failure produces a proposal. A reviewer confirms the incident and assigns the follow-up.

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

**What is done (2026-12-27):** the machine is a **server of the tools**
as well as a command line. It answers the handshake of the protocol,
names the tools it has — the plan, the tasks, the requirements, the
rights, the outcome of the work, the incidents, the releases — and
answers each of them with the answer of the core and not with a second
answer. The answer carries the number of the question, and a notice is
answered with nothing.

The server is registered in the configuration of the machine as
`aipdlc`, and it is the core of the machine that serves it: one product
in every environment.

**W9 evidence.** [Versioned extension contracts](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/guides/integrations.en.md) cover the declared adapters. Compatibility with arbitrary third-party clients remains unverified.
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

### FR-016 — The system does one engineering cycle completely before it does many

**The system MUST be able to carry one requirement from its wording to
the evidence of its doing — plan, execution, verification, evidence,
approval — on one machine, with no paid service and no cluster.**

The first result of the system is not a set of capabilities. It is one
thing that works.

- The whole cycle MUST run without a paid service: no tracker, no
  cloud model, no commercial CI is needed for it.
- The system MUST work without an AI model as well: the project, the
  requirements, the process, the checks and the audit are the system,
  and the model extends it.
- The result of the cycle MUST be evidence: what was done, how it was
  checked, and by whom it was approved.

**Checks:** the cycle runs on a machine with no cluster and no paid
service; the result of the cycle carries its evidence; the absence of a
model leaves the manual process available.

**What is done (2026-12-27):** the cycle runs end to end — the
requirement with its criteria, the task that carries it, the plan, the
execution in an isolated workspace, the checks of the project, the check
of every criterion by its own check, the evidence with its digest and
its trustworthiness, the decision of a person, and the state of the
task. The reference test walks the whole path on a tree of its own with
a harness of its own: no model, no cluster, no paid service.

**What is done (2026-12-27, second part):** the work of the attempt
comes back into the tree of the project when the checks say that it is
good, and the change is written down with the attempt as the evidence of
the work. The work leaves the machine as a pull request: the system makes
the branch, the commit and the body, and the body says what was done, how
it was checked, what the evidence is, who accepted it — and what was not
done. The forge of the organization opens the pull request; the system
does not build a second GitHub.

**What is done (2026-12-27, third part):** the autonomy is a **test**,
and not a claim. The test of the standalone walks the whole cycle on a
tree of its own with a harness of its own: no model of the cloud, no
tracker, no forge, no key of anybody. The plan is built without the
cluster and without the network, the work waits for a person, the pull
request of the work that nobody accepted is **refused**, the machine has
no forge of its own and says that the pull request is opened by hand,
and the machine says whether it paid — and it says that it did not.

And the checks of the project are a **configuration**
(`src/data/gates.json`), and not a part of the core. The gates of the
machine were hard-wired in the code, and the core was then bound to the
project of the machine: the same core in another tree ran the checks of
this project, every one of them was missing there, and every one of them
made the work unproved. A tree that names no checks has no checks.

**Scope.** The offline test prepares a local Git branch and commit.
Opening the request requires an external forge. The profile tests in FR-015
do not establish that installation works on external infrastructure.

- Wave: **W1**.
- Criterion: **C19**.

### FR-017 — The autonomy of the system is a matrix, and the risk decides the row

**The system MUST NOT have a single switch of autonomy. Every capability
MUST have its own policy, and the policy of an operation MUST be decided
by the risk of that operation.**

The risk of an operation is the ambiguity of the task, the potential
harm, how easily the action can be undone, how well the assumptions are
checked, the confirmed competence of the executor, the reliability of the
configuration of model, tools and environment, and whether an independent
way to verify the result exists.

- The change of a critical file, the merge of a change, the change of
  the security policy and the release into production MUST be approvals
  of a person, and the approval MUST be a decision that is written down.
- A strong model MUST NOT get unlimited rights by itself, and a strong
  specialist MUST NOT have to pass the same approval twice.
- The system MUST say why it chose the executor, why it limited the
  autonomy, and why it did not recommend a change.

**Checks:** every capability has its own policy; the policy of an
operation is a function of the risk of the operation; the explanation of
the choice is written down.

**What is done (2026-12-27):** the matrix of the rights is in the core
(`core/policy`), the risk of an operation is a function of six measures,
and the decision carries its reason. The work that touches the
production, the security or the secrets of the product waits for a
person, and the machine says why.

**What is done (2026-12-27, second part):** the work of an attempt can
be stopped at any moment. The work is a group of processes of its own —
the agent and everything it started — and the cancellation kills the
group, not only the agent: the compiler that outlives the run keeps the
files of the project open, and the test that outlives the run keeps the
port. The work that was stopped is not done and not failed — it was
stopped, and the person of the machine stopped it. The attempt that is
made again is a new attempt with its own identity, and the evidence of
the first attempt stays where it is.

**What is done (2026-12-27, third part):** the rights of the machine
are a configuration that the person of the machine writes. The rules are
in `src/data/rights.json`, every rule carries its reason, a rule may
name the labels of the task it is about, and the rule of the organization
outranks the matrix of the core — the matrix is the default of the
machine, and the rights are the rule of the people who own it.

**What is done (2026-12-27, fourth part):** the execution is **bounded**.
The work of the machine must not be able to eat the machine: the time,
the memory, the processor, the files and the size of the work place are
all bounded, and the bounds are real — the process that asks for more
memory than the bound allows is stopped by the machine.

The bounds are set in the child, after the fork and before the work: a
bound that is set in the parent would bound the parent too, and the
parent is the machine of the person. And the agent is the head of its
own group of processes, with the signal of the death of the parent: a
machine that was killed does not leave an agent behind that writes in
the tree of the project.

The work place that is already too big is refused **before** the work
begins: the work is not started in a place that cannot hold it.

**Linux execution boundary.** A local attempt runs in a private Bubblewrap
workspace with a minimal environment, a restricted tool set and no host
network. Failure to establish isolation stops the attempt. Checks run in
a separate read-only context. Resource limits include bounded temporary
storage and per-process limits. They do not enforce a total cgroup budget.

A network profile requires explicit authorization. The owner supplies a
trusted external broker. It retains a temporary credential and enforces
the route, model, expiry and spending limit. The worker receives a Unix
socket for that attempt. The tests use a local issuer fixture. Issuance
and enforcement by a live provider remain untested.

Rights remain file-based. Separate decisions govern the operation and
acceptance of its result.

- Wave: **W2**.
- Criteria: **C20, C21**.

### FR-018 — The system stands on the work of others, and does not replace it

**The system MUST NOT build its own answer to the infrastructure of an
organization. It MUST connect what is there, and it MUST work without
any of it.**

The boundaries: the source code belongs to Git and its hosts; the tasks
to the tracker or to the built-in module of the system; the pipeline to
the CI of the organization; the code to the IDE, the language servers
and the analyzers; the models to their providers; the observation to
OpenTelemetry, Prometheus and Grafana; the deployment to Kubernetes,
Docker and the platforms of the cloud.

- The base installation MUST be useful without any paid dependency: the
  projects, the requirements, the tasks, the process, the execution, the
  checks, the evidence, the policies, the storage and the panel.
- The system MUST work when the integrations are absent, and it MUST say
  which one is absent.
- Every extension MUST have a versioned contract: the capabilities, the
  permissions, the rules of failure, the idempotency, the audit, and the
  compatibility with the versions of the core.
- The complexity MUST grow with the need: one machine, then a team, then
  the integrated engineering environment, then the organizational
  platform — and the step from one to the next MUST NOT require a
  different product.

**Checks:** the system works with no integration at all; the absent
integration is said; every extension has a versioned contract; the
migration from one level to the next is a configuration and not a
rewrite.

**What is done (2026-12-27):** the cycle runs with no integration at all
— no tracker, no CI, no model, no cluster. The base of the system is
local and complete.

**W9 evidence.** An independent client reads the MCP interface. The optional public tracker imports proposed tasks. [Team snapshots](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/guides/aipdlc-team.en.md) use a separate PostgreSQL role.

- Wave: **W6**.
- Criterion: **C22**.

### FR-019 — The state of the readiness of a product is told, with what is proved and what is not

**The system MUST distinguish what is proved from what is merely claimed,
and it MUST say which checks are missing.**

A prototype that can be clicked is not a product that is ready. The
system MUST be able to tell a person that the prototype is ready for a
demonstration and that the integration is not checked, the security is
not assessed, the load is not tested and the model of the operation is
not designed — and the statement MUST be bound to the evidence and to
the checks that are absent.

- The states of the readiness MUST be configurable by the kind of the
  product and its risks: an internal prototype and a financial system
  do not carry the same requirements.
- The system MUST NOT let a claim of readiness stand without the checks
  that prove it.
- The system MUST be able to say which checks are missing, and not only
  which ones passed.

**Checks:** the state of the readiness names the checks that are
missing; a state of the readiness without the checks is not accepted.

- Wave: **W7**.
- Criterion: **C23**.

### FR-020 — The system measures the result, and not the amount of the work

**The system MUST measure the outcome of the engineering, and it MUST
NOT measure the amount of the AI work as the success of the
engineering.**

The measures of the outcome: the time from the idea to the result, the
time of the work itself, the time the work waits, the rework, the
defects that reach the user, the rate of the changes that cause trouble,
the latency of the review, the cost of one accepted result, and the
business result itself.

- The measures MUST NOT be read apart: the time of the feature falling
  is not a success when the quality and the cost of the support have
  become much worse.
- Every significant change of the process MUST have a baseline, an
  expected effect and a way to check it.
- The system MUST be able to say that the use of AI did not pay, and it
  MUST be able to recommend not using it.

**Checks:** the measures of the outcome are in the system; the comparison
of two ways of working is reproducible; the system can say that the use
of AI did not pay.

**What is done (2026-12-27):** the outcome of the work is measured. The
measures are the lead time, the cycle time, the review latency, the
rework, the defect escape, the cost of an outcome and the business
outcome — and not the volume of the work. The times are the medians, and
not the averages: the work that took a day does not decide what the work
of the week costs, and a forecast built on the average is a forecast
that nobody believes.

**The system must be able to say that the machine did not pay**, and it
says it when less than half of the outcomes were accepted, when the cost
of the work is not written down, or when more than half of the outcomes
had to be done again. A system that can only report success is a system
that reports nothing, and the report of a machine that did not pay is
not a failure of the machine — it is the reason to change what the
machine does.

**Measurement limits.** A run records the price basis and whether usage
came from the harness. An estimated token count cannot establish a measured
network cost for automatic selection. Business outcomes require owner input.

- Wave: **W3**.
- Criterion: **C24**.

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

**Local acceptance (2026-12-28).** The parity job runs a shared success
case and a failing control on Linux, in isolated corporate and cloud
profiles and in a disposable kind cluster. It checks the output, verdict,
criteria and waiting state. External installations remain untested.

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
| C1 | One core, one set of contracts, one registry | FR-015 | parity, gate of the contracts | `dev aipdlc readiness` |
| C2 | The order, the walls and the forecast are visible | FR-004 | the plan, the card of the panel | `dev aipdlc readiness` |
| C3 | A change of the priority re-plans at once | FR-004 | the test of the planner | `dev aipdlc readiness` |
| C4 | An incident becomes a confirmed lesson, and the lesson becomes a check that runs | FR-003 | the test of the cycle | `dev aipdlc readiness` |
| C5 | The system releases what it built, and names the release | FR-001 | `aipdlc release list` | `dev aipdlc readiness` |
| C6 | The system watches what it released, and opens an incident | FR-002 | the incident names the release | `dev aipdlc readiness` |
| C7 | The incident names the release it came from | FR-002 | the references of the incident | `dev aipdlc readiness` |
| C8 | The system develops itself | FR-006 | project plan, registry and execution receipt | `dev aipdlc readiness` |
| C9 | The parity runs on every push | FR-005 | the cluster in CI | `dev aipdlc readiness` |
| C10 | Every part is observed, and an alarm is a task | FR-010 | the rules of the alarms | `dev aipdlc readiness` |
| C11 | The context stays clean, the rules survive, the quality holds | FR-007 | the run of a long task | `dev aipdlc readiness` |
| C12 | The system knows its cost and knows whether it got better | FR-008 | the comparison of two ways | `dev aipdlc readiness` |
| C13 | The system is ready for the models of tomorrow | FR-009 | two models, one core | `dev aipdlc readiness` |
| C14 | The system works with the products around it | FR-011 | the answer of the MCP | `dev aipdlc readiness` |
| C15 | One person can use the system with no server and no cluster | FR-012 | standalone CLI | `dev aipdlc readiness` |
| C16 | The team mode is the same product, not a second one | FR-012 | shared contracts and kind | `dev aipdlc readiness` |
| C17 | The state of the machine survives a crash and a concurrent writer | FR-013 | locked single-registry updates and crash recovery | `dev aipdlc readiness` |
| C18 | Every acceptance criterion is bound to a check that runs | FR-014 | criterion verdicts and exact answers | `dev aipdlc readiness` |
| C19 | One engineering cycle runs completely without a paid service | FR-016 | offline Git lifecycle | `dev aipdlc readiness` |
| C20 | The autonomy is a matrix, and the risk decides the row | FR-017 | rights and operation risk | `dev aipdlc readiness` |
| C21 | The execution is isolated, and it can be called off | FR-017 | Linux sandbox and cancellation | `dev aipdlc readiness` |
| C22 | The system stands on the work of others and works without them | FR-018 | the system works with no integration | `dev aipdlc readiness` |
| C23 | The state of the readiness names the checks that are missing | FR-019 | the missing checks are named | `dev aipdlc readiness` |
| C24 | The system measures the result, and not the amount of the work | FR-020 | reviewed outcomes and bounded comparisons | `dev aipdlc readiness` |

Read the current findings and supporting tests with `bash dev.sh aipdlc readiness`.

---

### FR-021 — Show the scope of each finding and run the project through its own cycle

- Wave: **W8**.

Use the [W8 acceptance specification](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/requirements/aipdlc-w8.en.md). Read the current state with `dev aipdlc readiness`. The project registry keeps local checks, historical CI jobs and external observations separate.

### FR-022 — Evaluate the system on an isolated corporate pilot

- Wave: **W9**.

See the [W9 specification](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/requirements/aipdlc-w9.en.md) for checks, scope and failure controls. The owner runs the corporate trial separately. Only explicit decisions count as acceptance.

### FR-023 — Verify operation and learning on a local pilot

- Wave: **W10**.

Use the W10 validation guide in this directory (`aipdlc-w10.en.md` or `aipdlc-w10.ru.md`). Keep owner reviews and external results separate from local tests.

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
| **W8** — evidence | C1–C24 | receipts distinguish local, CI and external claims |
| **W9** — pilot | C1, C5–C7, C9–C14, C16, C17, C22, C24 | compare live results with the W8 gaps |
| **W10** — local operational validation | C1–C24 | test change safety, team operation, context and evidence |

## Part 5 — The rule of this specification

A requirement is closed when a machine checks it, and the check is in the
pipeline. A requirement that a person calls closed is not closed.

Both the requirements and the waves live in the registry of the machine:
`knowledge/tasks.jsonl` holds the tasks, and `aipdlc plan` prints them in
the order they are taken. The plan of the waves and this specification
cannot disagree, because a task of the wave that does not serve a
requirement is a task that serves nothing.

## Executable wave registry

The CLI reads priorities and decisions from `knowledge/tasks.jsonl`. The execution specification describes the [acceptance checks](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/requirements/aipdlc-execution.en.md).

| Wave | Tasks |
|---|---|
| W0 | T-W0-001, T-W0-002, T-W0-003, T-W0-004, T-W0-005 |
| W1 | T-W1-001, T-W1-002, T-W1-003, T-W1-004, T-W1-005 |
| W2 | T-W2-001, T-W2-002, T-W2-003, T-W2-004, T-W2-005, T-W2-006 |
| W3 | T-W3-001, T-W3-002, T-W3-003, T-W3-004, T-W3-005 |
| W4 | T-W4-001, T-W4-002, T-W4-003, T-W4-004, T-W4-005 |
| W5 | T-W5-001, T-W5-002, T-W5-003 |
| W6 | T-W6-001, T-W6-002, T-W6-003, T-W6-004 |
| W7 | T-W7-001, T-W7-002, T-W7-003 |
| W8 | T-W8-001, T-W8-002, T-W8-003, T-W8-004 |
| W9 | T-W9-001, T-W9-002, T-W9-003, T-W9-004, T-W9-005, T-W9-006 |
| W10 | T-W10-001, T-W10-002, T-W10-003, T-W10-004, T-W10-005, T-W10-006 |
