# AIPDLC — Adaptive AI-native Engineering Lifecycle Platform

> **Date:** 2026-12-27
> **Status:** the plan of the waves; the waves themselves are the tasks of the system
> **Supersedes:** the plans of 2026-09 (`vision-2027.md`, `development-plan-2027.md`) — those described a product of skills; this one describes a system of software development

## The formulation

> **AIPDLC — Adaptive AI-native Engineering Lifecycle Platform.**
>
> A platform for building, operating, and continuously improving software
> products and the organizations behind them.
>
> It coordinates people, AI agents, models, tools, engineering processes,
> and infrastructure into an adaptive, evidence-driven system.
>
> It continuously evaluates capabilities, constraints, risks, quality,
> economics, and outcomes. It adapts autonomy and execution strategies to
> the actual strengths of people and AI systems, supports professional
> development, identifies organizational bottlenecks, and turns verified
> experience into reusable knowledge.
>
> Its purpose is not to maximize AI usage or code production. Its purpose
> is to improve the organization's ability to deliver valuable, reliable,
> maintainable software and evolve that ability over time.

The word **Adaptive** is not decoration. Adaptivity is one of the main
architectural requirements of the system: there is no single right way to
develop software, and a system that says there is one is wrong about most
of the organizations it meets.

## What this project is

The project stopped being an installer of machines. An installer is finished
when the machine is set up. This project is not finished when the machine is
set up: it is finished when the machine **develops software that lives**.

Software that lives is running somewhere, and while it runs, two things
happen to it:

- people want new things from it;
- it degrades.

Both are inputs to the work. A system of software development that ignores
them is a code generator with a test suite. The system of the machine has
to close the loop from what happened in production back into the work, and
that loop is the point.

And the deeper problem is not that the tools write too little code. It is
that **software development as a production process has not yet adapted to
the arrival of powerful models**. The models do many engineering
operations well, and none of the following comes with them: the
understanding of why the product exists, the agreement between research
and working software, the preservation of the architectural intent, the
proof that the solution works, the control of quality and cost, the
exploitation of the product, the analysis of incidents, and the
accumulation of engineering knowledge that does not vanish with the
context of one model or one person.

A very good answer from a strong model is not yet the right solution, safe
to develop for years. Closing that gap is the job of this project.

## The engineering cycle

```
        intent ──► plan ──► build ──► verify ──► release ──► run ──► operate
          ▲                                                                   │
          │                                                                   │
          └──────────────── learning from what happened ◄──────────────────┘
```

| Phase | What it means here | State |
|---|---|---|
| **intent** | the request of a person, of a client, of a monitor | partly — `tasksource` contract, four sources, two of them on |
| **plan** | the order, the walls, the forecast | **works** — priority is the order, dependencies are the walls, the forecast is the median of the history of both places |
| **build** | the agent does the work | **works** — local executor and the operator of the cluster, one protocol, one registry |
| **verify** | the checks of the project decide, not the model | **works** — the verdict is the answer of the gates; a skipped check says nothing |
| **release** | attest an artifact and retain a rollback path | human release decision |
| **run** | record what was deployed | depends on the deployment integration |
| **operate** | compare an observation with its expectation | a degradation can open a release-linked incident |
| **learn** | propose, review and adopt a lesson | only a confirmed lesson changes rules |

External services own deployment and continuous observation. The project
registry records their evidence and the decisions it supports.

## Release, operation and feedback

Release, runtime observation and incident handling require agreements
with the organization that runs the software.

1. **Release** needs a place to put things. Our system runs in a cluster
   it does not own and on a machine it does not control. The release
   target is whatever the operator of the cluster is: a Deployment, a
   Job, an image, a package. The system has to be able to *say* what it
   released and *prove* what it released is running.

2. **Run** needs a world to watch. The system cannot watch software it
   does not know the address of. The watchable thing is not the code but
   the **record of the deployment**: which artifact, which version, which
   config, which task produced it, and what happened to it since.

3. **Operate** needs incidents that come from outside, not only from the
   person who noticed. A monitoring system, a failing check in the
   running system, a complaint of a client, a degradation of a metric —
   all of them have to become incidents of the machine, and every incident
   has to be traceable to the release that caused it.

Without release and run there is nothing to operate, and without operate
there is nothing to learn from except our own mistakes — which is exactly
the "learning on its own right" that the goal of the machine forbids.

## The scenarios of a user — the stories that say what "works" means

These are the scenarios the waves are checked against. Each one is written
as a story of a person, because a scenario that cannot be told as a story
of a person is a feature, not a requirement.

### S1 — The client asks for something new while the old thing runs

> A client of the software wrote: "the report must show the week, not the
> day." The system turns the words of the client into a task, plans it
> next to the work that is running, hands it to an agent, checks what came
> of it, releases it, and says which release it was and what it changed.
> The client sees the new thing running.

**Done when:** a task from a person or a client reaches a release, and the
system names that release.

### S2 — The software degrades in production

> The report became ten times slower at 09:00. The monitor says so. The
> system opens an incident, links it to the release that changed that
> path, proposes what the lesson of it is, and a person confirms or
> refuses the lesson.

**Done when:** a signal from outside the machine becomes an incident, and
the incident names the release it came from.

### S3 — The lesson changes the machine itself

> The incident of the slow report was confirmed as a lesson. From that day
> the checklist of every task in that area carries the check that would
> have caught it, and the rule of it runs as a check of the verdict.

**Done when:** a confirmed lesson is a check that runs — in the machine and
in the cluster.

### S4 — The person changes the priority at any moment

> The boss says: "the migration is more important than the report." The
> system re-plans at once, and everybody sees the new order, the walls
> and the forecast.

**Done when:** the change of the priority changes the order in the plan of
every place at once, and the forecast says what the change costs.

### S5 — The system develops itself

> The project of the system is developed by the system: its tasks live in
> its registry, its incidents are its incidents, its lessons are its
> lessons, and its own checks are its verdict.

**Done when:** the work of this repository is planned and verified by the
system of this repository, and the gate of the registry can prove it.

### S6 — Two places, one product

> The same task is done on the machine of the person and in the cluster,
> and the protocol, the acceptance, the checks and the verdict are the
> same. The cluster is a different executor, not a different system.

**Done when:** the parity test runs on every push and compares both
places.

## The criteria — what "ready" means, measurably

| # | Criterion | How it is checked | State |
|---|---|---|---|
| C1 | One core, one set of contracts, one registry | the parity test of both places; the gate of the registry | `dev aipdlc readiness` |
| C2 | The order, the walls and the forecast are visible for every task | `aipdlc plan`, the card of the panel | `dev aipdlc readiness` |
| C3 | A change of the priority re-plans at once | the test of the planner | `dev aipdlc readiness` |
| C4 | An incident becomes a confirmed lesson, and the lesson becomes a check that runs | the test of the cycle of the lesson | `dev aipdlc readiness` |
| C5 | A release names the artifact | digest, attestation and rollback tests | `dev aipdlc readiness` |
| C6 | An observation can open an incident | watch tests | `dev aipdlc readiness` |
| C7 | The incident names the release | registry references | `dev aipdlc readiness` |
| C8 | The system develops itself | project tasks, verdicts and execution proof | `dev aipdlc readiness` |
| C9 | The parity job runs on pushes | required kind test in the test workflow | `dev aipdlc readiness` |
| C10 | An alarm can create work | alarm rules and registry | `dev aipdlc readiness` |

The [requirements](../requirements/aipdlc-requirements.md) give the full
criterion list. The registry records human decisions separately from test results.

## The waves

The waves are not a list of features. They are the order in which a
**working engineering system** is obtained: each wave ends with something
that works, and the next wave makes the thing that works bigger, safer or
more capable.

The order matters more than it looks. Before the system is scaled to
several executors, several models and several people, it must be able to
do **one** thing properly. A system that does ten things badly is not a
platform, and a platform that cannot do one thing well is not a platform
either.

### W0 — Integrity and architecture (C15, C16, C17, C18)

The system does not lose its state, and it does not hand out unproved
results as good ones.

- the model of the data is one: the task, the run, the verdict, the
  evidence and the operation are separate things, and the run is not the
  task;
- the verdict has one strict meaning: the work that the checks proved is
  done, and everything else is failed or unverified;
- the state of the machine survives the end of the process, and a
  concurrent writer does not lose its update;
- the acceptance of a task is checked by something that can be run, and
  not by the presence of a file;
- the operation of the machine is recorded: what ran, with which model,
  in which environment, and at what cost.

**Done when:** the system does not lose the state of the work, and every
verdict is backed by a check that ran.

### W1 — The complete local loop (C8, C19)

One engineering cycle, on one machine, without any paid service.

The development of the system itself is the first user of the system:
the tasks of this repository are the tasks of the machine, its incidents
are its incidents, and its lessons are its lessons.

The requirement becomes a task, the task becomes a plan, the plan is
executed by an agent, the result is verified, the evidence is written
down, and a person approves it.

**Done when:** the whole loop runs on a machine with no cluster and no
paid service, and the evidence says what was done and how it was checked.

### W2 — Reliable execution and governance (C20, C21)

The execution is safe, and the autonomy is a policy and not a switch.

- every task gets a workspace of its own, with limits of the filesystem,
  the network, the resources, the time and the tools;
- the keys are short-lived and belong to that execution only;
- the run is stopped completely, including the processes the agent
  started, and it can be taken up again;
- the rights are a matrix: every capability has its own policy, and the
  policy of the operation is decided by its ambiguity, its potential
  harm, how easily it can be undone, how well the assumptions are
  checked, the competence of the executor, and whether an independent
  way to verify exists;
- the merge of a critical change, the change of the security policy and
  the release into production are approvals, and the approval is a
  decision that is written down.

**Done when:** the system can work on its own inside the limits it was
given, and stops when it is told to.

### W3 — Evidence, evaluation and economics (C11, C12)

The quality of the work can be proved, and the cost of it can be counted.

- the run carries its measurement: the time, the tokens of every step,
  the money — comparable between the machine and the cluster;
- the context of every step carries only the relevant part, and the
  rules of the machine — the checklist, the confirmed lessons, the checks
  of the task — are re-injected at every step: a compaction that drops a
  rule forgets a lesson;
- the compaction is faithful: it drops and truncates, and does not
  rewrite in its own words; every removal is recoverable from the history
  of the run;
- the manifest of the context names what was chosen, why, and what was
  dropped;
- two ways of doing the same work are compared: which one was better, at
  what cost, and with what quality. A saving that costs quality is not a
  saving;
- the usage of AI is a hypothesis about the improvement of the process:
  every change of the process has a baseline, an expected effect, and a
  way to check it.

**Done when:** the system can say what it cost, what quality it gave, and
which way of working was better — and it can say that the use of AI did
not pay.

### W4 — Release and deployment (C5)

The system puts what it built somewhere, and it can take it back.

- the release names what it is: the artifact, the version, the digest,
  the task that produced it, the target, the time;
- the release carries its attestation: the digest, the list of what is
  inside, the provenance, the version of the sources;
- the release of a task in the cluster is a Deployment; on the machine it
  is the command that the person of the machine ran;
- the system knows the releases that are known good, and it can return
  to one of them;
- the panel says what is running now, from which task, since when.

**Done when:** a task that is verified becomes a release that is named,
and the release can be taken back.

### W5 — Production operations and learning (C6, C7, C10)

The system watches what it released, and it learns from what it saw.

- the watch states what is watched, how, and the condition that says it
  is well;
- the first watch is the check of the project, run against the
  **running** artifact and not against the tree;
- a failed watch becomes an incident that names the release it came
  from, proposed by the machine and confirmed by a person;
- the incident goes through the whole cycle: detection, evidence, cause,
  fix, independent check, protective test, knowledge;
- a confirmed lesson does not become a global rule by itself: it needs a
  reproducible check, a scope of application, and no conflict with the
  rules that are already there;
- a failure that lasts longer than its bound becomes a task of the
  system, and the person sees it in the plan.

**Done when:** a degradation of a release opens an incident, and the
lesson of it becomes a check that runs.

### W6 — Distributed and team engineering (C8, C9, C13, C14, C22)

The same product for a team, and for a cluster.

- the parity of the two places is checked by a machine, on every push;
- the answers of the system to another agent come from the core, and the
  tools have their contracts;
- every extension has a versioned contract: the capabilities, the
  permissions, the rules of failure, the idempotency of a repeated
  operation, the audit of its actions, and the compatibility with the
  versions of the core;
- the system works when the integrations are absent: without a CI it uses
  the local executor, without a tracker it uses its own, without a cloud
  model it uses a local one, and without that it leaves the manual
  process available;
- the registry of the knowledge is shared, and a lesson confirmed by one
  is applicable by the other.

**Done when:** the same contract runs in the two places, and the system
works with no integration at all.

### W7 — Intelligence and optimization (C23, C24)

The system gets better at the work it was built to do.

- the executor is chosen by the result and not by the name of the model:
  the model, the harness, the profile, the prompt, the tools and the
  context policy are compared as one configuration;
- a strong model does not get unlimited rights by itself, and a strong
  specialist does not have to pass the same approval twice;
- the competence of the people and of the agents is a dynamic profile
  that depends on the domain, the complexity, the environment and the
  results that were actually got — and it is not a rating of a person;
- the system finds the bottleneck that moved: the time of the feature
  fell and the time of the release did not, and the reason is found and
  named;
- the development of the people is a part of the system, and it is not a
  system of surveillance: what is counted is the result, and the
  specialist sees what is counted.

**Done when:** the system explains why it chose the executor, why it
limited the autonomy, and where the work is actually stuck.

## The principles of the architecture

They are not slogans: each one says what the system does **not** do, and
that is what makes it checkable.

| Principle | What it means |
|---|---|
| **Integration over Replacement** | the system strengthens the infrastructure of the organization and does not duplicate it |
| **Standalone-first** | the base product is useful without paid and external dependencies |
| **Local-first, Team-ready** | the local mode is complete; the team mode grows on the same architecture |
| **Modular by Design** | the integrations and the extensions have stable contracts |
| **Progressive Complexity** | the adoption starts simple and grows with the need, and the step from one level to the next is a configuration and not a rewrite |
| **Evidence-driven Engineering** | the system manages the evidence of the result and not only the tasks |
| **Adaptive Autonomy** | the rights and the independence depend on the context, the risk and the abilities of the executor |
| **Measurable Outcomes** | the result of the work is measured, and not the number of the AI calls |
| **Human Development** | the development of the specialists is a future part of the platform, and it is not replaced by opaque ratings |

### Who answers for what

The system is not a replacement for the engineering infrastructure of the
organization. It is the layer that **connects** it into one managed,
observable and adaptive process.

| Area | Who answers for it |
|---|---|
| The life cycle of the development | AIPDLC |
| The coordination of the people and the agents | AIPDLC |
| The policies, the autonomy and the approvals | AIPDLC |
| The engineering decisions and their history | AIPDLC |
| The evidence of the quality and the provenance | AIPDLC |
| The source code | Git, GitHub, GitLab and others |
| The management of the tasks | Jira, Linear, YouTrack or the built-in module of AIPDLC |
| CI/CD | GitHub Actions, GitLab CI, Jenkins and others |
| The development and the analysis of the code | IDE, LSP, compilers, static analyzers |
| The AI models | the cloud providers or the local inference services |
| The observation | OpenTelemetry, Prometheus, Grafana and others |
| The deployment | Kubernetes, Docker, the platforms of the cloud and others |

### What the system does not build itself

The list is a boundary, and the boundary keeps the project inside the
limits it can actually deliver:

- its own answer to Jira or to a universal system of project management;
- its own answer to GitHub or to GitLab;
- its own IDE;
- its own universal CI/CD;
- its own full system of monitoring and logging;
- its own cloud storage;
- its own universal agent runtime;
- its own HRM or ERP;
- its own set of language servers;
- its own infrastructure of training and hosting of the large models.

The exception is the minimum built-in functionality that the platform
needs to stand alone. This does not forbid any of them later: it says
that a built-in answer appears only when the key value of AIPDLC cannot
be delivered without it.

### The modes of the system

There is no single switch of autonomy, and no single way to develop
software. The four combinations below are examples, not modes:

| The specialists | The models | The rational regime |
|---|---|---|
| strong | weak | the person designs and decides, the AI helps with the routine |
| weak | strong | the AI gives more of the engineering support, and the decisions pass a stronger independent check |
| strong | strong | the difficult work is divided between the people and the agents, and the autonomy is higher |
| weak | weak | limited tasks, learning, research, the help of the experts, and the least risk |

A specialist is strong in one domain and weak in another, and a model is
good at one thing and bad at another. There is no single rating of a
person or of a model: the competence is a **dynamic profile** that
depends on the domain, the complexity of the task, the environment and
the results that were actually got.

### The autonomy of the operation is decided by its risk

The risk of an operation is: the ambiguity of the task, the potential
harm, how easily the action can be undone, how well the assumptions are
checked, the confirmed competence of the executor, the reliability of the
configuration of the model, the tools and the environment, and whether an
independent way to verify the result exists.

Autonomy is the **permitted degree of the delegation of a particular work
in particular conditions** — and it is not a property of a person or of
a model.

### The evidence of the readiness

The system tells what is proved and what is only claimed, and it names
the checks that are missing:

| State | What is actually proved |
|---|---|
| a conception | the idea is written down |
| a demonstrable prototype | the supposed interaction can be shown |
| a checked hypothesis | there are the results of a research with the users |
| an engineering implementation | the main technical requirements are implemented |
| a checked product | the functional, the integration and the security checks are passed |
| production-ready | the requirements of the operation, of the resilience, of the security and of the support are met |
| production-proven | the solution showed its stability in the real operation |

The states are configurable by the kind of the product and by its risks:
an internal prototype and a financial system do not carry the same
requirements. And the system must be able to say:

> The prototype is ready for a demonstration. The integration with the
> existing systems is not checked, the security is not assessed, the
> load is not tested, and the model of the operation is not designed. No
> conclusion about the readiness of the product for a launch can be made
> yet.

### The measures of the outcome

The measures are of the result, and not of the amount of the work: the
time from the idea to the result, the time of the work itself, the time
the work waits, the rework, the defects that reach the user, the rate of
the changes that cause trouble, the latency of the review, the cost of
one accepted result, and the business result itself.

They are not read apart: the time of the feature falling is not a success
when the quality and the cost of the support have become much worse.
And the use of AI is a **hypothesis about the improvement of the
process**: every significant change has a baseline, an expected effect and
a way to check it. The system must be able to say that the use of AI did
not pay, and to recommend not using it.

## What is deliberately not in the plan

The plan does not promise what the person of the machine decided not to
promise: a macOS run on a physical machine, a KVM run, the badges and the
reviews that need a second person, the publication in a marketplace, the
production-grade operator for a real cluster of a corporation. These are
not deferred by accident; they are out of the plan until the person says
otherwise.

## The rule of the plan

A wave is done when the criterion of it is **checked by a machine** and
the check is in the pipeline. A wave that is done when a person says so
is not done.

The plan lives in the registry: `knowledge/tasks.jsonl` holds the tasks of
the waves, and `aipdlc plan` prints them in the order they are taken.

### W8 — Evidence of readiness (C1, C2, C3, C4, C5, C6, C7, C8, C9, C10, C11, C12, C13, C14, C15, C16, C17, C18, C19, C20, C21, C22, C23, C24)

Use the [W8 acceptance specification](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/requirements/aipdlc-w8.en.md). Read the current state with `dev aipdlc readiness`. The project registry keeps local checks, historical CI jobs and external observations separate.

### W9 — Corporate pilot (C1, C5, C6, C7, C9, C10, C11, C12, C13, C14, C16, C17, C22, C24)

See the [W9 specification](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/docs/requirements/aipdlc-w9.en.md) for checks, scope and failure controls. The owner runs the corporate trial separately. Only explicit decisions count as acceptance.

### W10 — Operational validation (C1, C2, C3, C4, C5, C6, C7, C8, C9, C10, C11, C12, C13, C14, C15, C16, C17, C18, C19, C20, C21, C22, C23, C24)

Use [FR-023](../requirements/aipdlc-requirements.md) and the W10 validation guide for the local checks and limits. Keep owner reviews and external results separate from local tests.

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
