# Current Wave Status

> Last updated: 2026-12-25T15:00:00Z

## Status: ACTIVE — the wave of the system of software development

## Active Wave

- **Wave:** the system of the machine becomes a system of software development
- **Source:** user directive (2026-12-25): the system has to develop software
  that *lives* — release, run, operate — and the project itself has to be
  developed by the system
- **Plan:** [docs/plans/aipdlc-vision-2027.md](docs/plans/aipdlc-vision-2027.md)
- **Requirements:** [docs/requirements/aipdlc-requirements.md](docs/requirements/aipdlc-requirements.md)
  — twelve requirements, fourteen criteria, eight scenarios
- **The plan lives in the registry:** `knowledge/tasks.jsonl` holds the tasks
  of the waves, and `aipdlc plan` prints them in the order they are taken
- **The panel says where we are:** the card "Where the Machine Is" reads the
  criteria out of the specification and the work out of the registry

## What was closed before this wave

- [x] **The week of the foundation (2026-12-17):** the seven contracts, the
      core in Go, the panel, the local executor, the operator of the cluster,
      the parity, the documentation, the release v17.0.0, Scorecard 8.4, 485
      tests, 9 workflows green.
- [x] **The cycle of the lesson works end to end**, proven live in a cluster:
      incident → candidate lesson → a person confirms → the rule of the lesson
      runs as a check of the verdict.

## What this wave is for

The cycle of the software development life cycle has eight phases. Five work
(plan, build, verify, and the two ends of the learning). Three do not:

| Phase | State |
|---|---|
| release — the system puts what it built somewhere and names it | **missing** |
| run — the system knows what is running | **missing** |
| operate — the system watches what it released and opens an incident | **missing** |

These three are the *operate phase of the agentic SDLC*: detection, triage,
response, learning after the code is in production. Without them the machine
is a code generator with a test suite.

## The waves

| Wave | Criterion | State |
|---|---|---|
| **W0** — integrity and architecture | C15, C16, C17, C18 | **in progress** — the verdict, the keys and the pipeline of the local path are fixed |
| **W1** — the complete local loop | C8, C19 | **in progress** — the cycle runs end to end and the work leaves the machine as a pull request; the same protocol in the other environments is not yet proven |
| **W2** — reliable execution and governance | C20, C21 | **in progress** — the rights of the machine are a configuration and the work can be stopped; the limits of the network and the resources are not yet the limits of a container |
| **W3** — evidence, evaluation and economics | C11, C12, C24 | **done** — the outcome is measured, the machine can say that it did not pay, the comparison of two ways of working says who won and whether the difference is real, and the context of every step says what was taken and what was left |
| **W4** — release and deployment | C5 | **in progress** — the release is a task with the attestation and the way back; the release does not yet go out by itself |
| **W5** — production operations and learning | C6, C7, C10 | **in progress** — the watch opens an incident that names the release and an alarm that becomes a task; the observation of a running release is not yet automatic |
| **W6** — team and extensions | C22 | **in progress** — the machine answers as a server of the tools and every contract carries its version; the extensions of the third party are not yet promised by a contract |
| **W7** — intelligence and optimization | C24 | **in progress** — one boundary before the model and the choice of the way by what came of it; the machine does not yet run the comparison by itself |
| **W4** — release and deployment | C5 | not started |
| **W5** — production operations and learning | C6, C7, C10 | not started |
| **W6** — distributed and team engineering | C8, C9, C13, C14, C22 | not started |
| **W7** — intelligence and optimization | C13, C23, C24 | not started |

The order is not a list of features: it is the order in which a **working
engineering system** is obtained. Before the system is scaled to several
executors and several people, it must do **one** thing properly.

## Fixed in this wave so far

- [x] The webhook of the operator works: the cluster is told to trust the
      certificate of the operator (in **PEM**, not DER), and the webhook
      watches only the pods of the operator — 35 TLS errors and a webhook that
      was asked about every pod of the cluster are gone.
- [x] The tests of the operator run in CI for the first time (28 of them), and
      the toolchain of the job says go 1.26 — the version the dependencies of
      the operator need.
- [x] The registry of the project is clean again: the history of the forecast
      carried the runs of a test, and every task of the machine had a forecast
      of 21 seconds that no history of the project supported. The forecast
      says "no history" again.
- [x] The plan of the waves exists, and its tasks are in the registry of the
      machine — the project begins to live by its own contracts.
- [x] **The integrity of the system (W0), first part:** the local path
      verifies the work like the path of the cluster does; a check that
      was needed and did not run is "unverified" and not "pass"; the
      status of the task follows the verdict; the history carries only
      the work that was proved; the keys of the machine are not given to a
      route that is not known; the whole tree of processes of the agent is
      stopped when the run is called off.
- [x] The gate of the agreement: the requirements, the plan of the waves
      and the registry are one thing in three views, and the gate says
      when they drift apart.
- [x] The audience of the system is settled: one person first, the team
      afterwards, one core and one set of contracts in both.
- [x] The formulation of the project: **Adaptive AI-native Engineering
      Lifecycle Platform** — the purpose is not to maximize the use of AI
      and not to produce more code, but to improve the ability of the
      organization to deliver valuable, reliable and maintainable
      software, and to evolve that ability over time.
- [x] The nine architectural principles are written down, and each of them
      says what the system does NOT do: integration over replacement,
      standalone-first, local-first and team-ready, modular by design,
      progressive complexity, evidence-driven engineering, adaptive
      autonomy, measurable outcomes, human development.
- [x] The boundary is written down: what the system answers for and what
      belongs to Git, the tracker, the CI, the IDE, the models, the
      observation and the deployment.
- [x] **The engineering cycle (W1, first part):** the requirement with
      its criteria, the task that carries it, the plan, the execution in
      an isolated workspace, the checks of the project, the check of every
      criterion by its own check, the evidence with its digest and its
      trustworthiness, the decision of a person, and the state of the task.
      The reference test walks the whole path with no model, no cluster and
      no paid service.
- [x] **The rights of the machine (W2, first part):** the matrix of the
      rights is in the core, the risk of an operation is a function of six
      measures, and the decision carries its reason. The work that touches
      the production, the security or the secrets waits for a person.
- [x] The registry of the machine is written in one step: a machine that
      was stopped in the middle of the write does not leave a registry that
      is half of the old one and half of the new one.
- [x] The attempt has its own identity: the second attempt of a task is
      not the first attempt again, and the evidence of each belongs to it.
- [x] **The delivery (W1):** the work of the attempt comes back into the
      tree of the project when the checks say that it is good, and the
      change is written down with the attempt as the evidence of the work.
      The memory of the machine is not the work of the attempt, and the
      delivery does not take it for a removal.
- [x] **The rights are a configuration (W2):** the person of the machine
      writes the rules of the organization, every rule carries its reason,
      and the rule of the organization outranks the matrix of the core.
- [x] **The work can be stopped (W2):** the work is a group of processes
      of its own, and the cancellation kills the group — not only the
      agent. The work that was stopped is stopped, and not failed.
- [x] **The forge opens the pull request (W2):** the system does not
      build a forge; the forge of the organization opens the pull request
      that the system made. A machine with no forge still makes the work.
- [x] **The release is a task (W4):** the same work of the machine as
      everything else, and what is different is that it carries what
      goes out into the world — the artifact with its digest, the
      attestation that says what was checked, and the way back. The
      attestation is checked against the file, and not against the
      record. The release that nobody could take back is refused before
      it goes out.
- [x] **The watch of what went out (W5):** a signal is watched, the
      answer is compared with what was expected, and a degradation opens
      an incident that names the release — and an alarm that becomes a
      task in the plan with the other work. The rules of the alarms are
      in the registry of the machine.
- [x] **The work is bounded (W2):** the time, the memory, the processor,
      the files and the size of the work place are all bounded, and the
      bounds are set in the child — a bound that is set in the parent
      would bound the parent too, and the parent is the machine of the
      person.
- [x] **The registry has one writer at a time (W0):** the change of the
      registry is made under a lock and is a merge, and not a rewrite: a
      writer that read the file and wrote it back would lose whatever
      was written in between.
- [x] **The ways of working are compared (W3):** the same work, done
      two ways, measured the same way, with the difference written down.
      The comparison says who won and whether the difference is real: a
      difference inside the noise is not a difference.
- [x] **The outcome is measured (W3):** the lead time, the cycle time,
      the review latency, the rework, the defect escape and the cost of
      an outcome — and the machine must be able to say that it did not pay.
      A system that can only report success is a system that reports
      nothing.
- [x] **The pull request (W1):** the system makes the branch, the commit
      and the body — and the body says what was done, how it was checked,
      what the evidence is, who accepted it, and what was not done. The
      forge of the organization opens the pull request; the system does
      not build a second GitHub.
