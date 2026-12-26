# AIPDLC — the plan of the system of the machine

> **Date:** 2026-12-25
> **Status:** the plan of the waves; the waves themselves are the tasks of the system
> **Supersedes:** the plans of 2026-09 (`vision-2027.md`, `development-plan-2027.md`) — those described a product of skills; this one describes a system of software development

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

## The whole cycle, and where we are in it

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
| **release** | the work leaves the place where it was made | **missing** — the system does not put what it built anywhere |
| **run** | the software is running | **missing** — the system knows nothing about the software it made |
| **operate** | the software is watched; failures become incidents | **missing** — nothing watches what was released |
| **learning** | an incident becomes a confirmed lesson, and the lesson becomes a rule | **works** — incident → candidate lesson → a person confirms → the checklist and the rules grow; proven live in a cluster |

Five of eight phases work. The three that are missing are the three that
turn "a system that writes code" into "a system of software development":
**release, run, operate**. They are also the three that the market calls
the *operate phase of the agentic SDLC* — detection, triage, response,
learning after the code is in production.

## Why the missing three are the hard ones

The five that work are a **build system for agents**. The three that are
missing are what the industry is actually competing on, and they are hard
for reasons that are not about code:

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
| C1 | One core, one set of contracts, one registry | the parity test of both places; the gate of the registry | **holds** |
| C2 | The order, the walls and the forecast are visible for every task | `aipdlc plan`, the card of the panel | **holds** |
| C3 | A change of the priority re-plans at once | the test of the planner | **holds** |
| C4 | An incident becomes a confirmed lesson, and the lesson becomes a check that runs | the test of the cycle of the lesson | **holds** |
| C5 | The system releases what it built, and names the release | **new** — the contract of the release | missing |
| C6 | The system watches what it released, and opens an incident when it degrades | **new** — the contract of the watch | missing |
| C7 | The incident names the release it came from | **new** | missing |
| C8 | The system develops itself | **new** — the tasks of this repository are in its own registry | missing |
| C9 | The parity runs on every push | the cluster in CI | missing |
| C10 | Every part of the system is observed, and an alarm says what is wrong | the rules of the alarms | missing |

C1–C4 are closed. C5–C10 are the waves below.

## The waves

Each wave is a set of tasks of the system itself, in the registry, with
the checks that say the wave is done. The waves are ordered by what they
make possible, not by how hard they are.

### W0 — Integrity and architecture (C15, C16, C17, C18)

The system does not lose its state, and it does not hand out unproved
results as good ones.

- the model of the data is one: the task, the run, the verdict, the
  evidence and the operation are separate things, and the run is not the
  task;
- the verdict has one strict meaning: the work that the checks proved is
  done, and everything else is failed or unverified;
- the state of the machine survives a crash and does not lose an update
  of a concurrent writer;
- the acceptance of a task is checked by something that can be run, and
  not by the presence of a file;
- the operation of the machine is recorded: what ran, with which model,
  in which environment, and at what cost.

The audience of the system is settled here too: one person first, and the
team afterwards, with the same core and the same contracts. The individual
mode is not a reduced version of the team mode — it is the first one to
be finished completely, and it must not need a server, a database or a
cluster.

**Done when:** the system does not lose the state of the work, and every
verdict is backed by a check that ran.

### W1 — The release (C5)

The system puts what it built somewhere and knows what it put.

- the contract of the release: the artifact, the version, the digest, the
  task that produced it, the target, the time;
- the release of a task in the cluster is a Deployment; on the machine it
  is a command that the person of the machine ran;
- the record of the release goes into the registry and is read by the
  panel: what is running now, from which task, since when.

**Done when:** a task that is verified becomes a release in the registry,
and `aipdlc release list` names it.

### W2 — The watch (C6, C7)

The system watches what it released and opens the incident when it
degrades.

- the contract of the watch: what is watched, how it is watched, what
  says that it is well;
- the first watcher is the verdict of the running system: the check of
  the project, run against the running artifact, not against the tree;
- a failed watch is an incident of the machine, with the release in its
  references;
- the incident is proposed by the machine and confirmed by a person, like
  every other lesson.

**Done when:** a degraded release opens an incident that names the
release.

### W3 — The system develops itself (C8)

The project lives by the contracts of the system.

- the tasks of this repository are tasks of the system: they are in the
  registry, they are planned, they are verified by the verdict of the
  checks of the project;
- the incidents of the development of this repository are incidents of
  the machine;
- the lessons of this repository are lessons of the machine, and the
  check of the lesson runs as a check of the verdict of the task;
- the wave of the project is read from the registry, not from a file that
  nobody reads.

**Done when:** the gate of the registry can prove that the work of this
repository was planned and verified by the system, and the plan of the
project is the plan of the system.

### W4 — The parity on every push (C9)

The one promise of the system is that it is one product in two places.
That promise is checked by hand today.

- the cluster is raised in CI: kind, the CRDs, the operator, the image;
- the scenario of the parity runs in both places on every push;
- the parity is a gate of the merge, not a check of a person.

**Done when:** a push that breaks the parity does not go green.

### W5 — The alarms (C10)

The system knows what is wrong before the person asks.

- the metrics of the operator are read by the rules of the alarms;
- the alarms that matter: a task failed and nobody looked; the verdict
  says fail; the operator does not answer; the pull of the cluster does
  not answer; the lesson was proposed and nobody confirmed it for a week;
- the alarm is a task of the system: it is in the registry, it is
  prioritized with the rest.

**Done when:** a failure that lasts longer than the bound is a task that
the person sees in the plan.

### W6 — The peers and the models (C13, C14)

The system is a product, and a product has to work with the products
around it: the trackers of the work, the systems of the build, the
repositories, the chat, the systems of the enterprise.

- the sources of the work are pluggable, and a source that is on is asked
  on every turn: the tracker of the work, the issues, the queue of the
  builds, the alarms of the watch;
- the system answers by MCP: another agent asks the system what it is
  doing, what it learned, what it plans, and hands it a task;
- the registry is shared: the lessons of the system are the lessons of
  the team.

**Done when:** an agent of another system asks the system a question and
gets an answer that is the same answer the panel gives.

### W7 — The context and the measure (C11, C12)

The system reads only what is relevant, and it knows what it cost.

- the run carries its measurement: the time, the tokens of every step, the
  money — comparable between the machine and the cluster;
- the context of every step carries only the relevant part, and the rules
  of the machine — the checklist, the confirmed lessons, the checks of the
  task — are re-injected at every step: a compaction that drops a rule
  forgets a lesson;
- the compaction is faithful: it drops and truncates, and does not
  rewrite in its own words; every removal is recoverable from the history
  of the run;
- two ways of doing the same work are compared: which one was better, at
  what cost, and with what quality. A saving that costs quality is not a
  saving.

The modules of the context exist in the project and are reachable, but the
core does not use them: the run of a task sends the context as it is and
measures nothing.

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
