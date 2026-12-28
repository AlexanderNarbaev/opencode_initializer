# Current Wave Status

> Last updated: 2026-12-28T03:57:18Z

## Status: ACTIVE — the wave of the system of software development

## Active Wave

- **Wave:** the system of the machine becomes a system of software development
- **Source:** user directive (2026-12-25): the system has to develop software
  that *lives* — release, run, operate — and the project itself has to be
  developed by the system
- **Plan:** [docs/plans/aipdlc-vision-2027.md](docs/plans/aipdlc-vision-2027.md)
- **Requirements:** [docs/requirements/aipdlc-requirements.md](docs/requirements/aipdlc-requirements.md)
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

## Execution and acceptance

Run `bash dev.sh aipdlc plan` for current work. The owner records acceptance
after a passing cycle. [Execution requirements](docs/requirements/aipdlc-execution.en.md)
describe the host checks and their limits.

## The waves

| Wave | Criterion | Evidence and limits |
|---|---|---|
| W0 | C15–C18 | Typed runs, operations and evidence, locked registry updates, executable criteria |
| W1 | C8, C19 | Offline Git lifecycle, evidence, refusal, retry, approval and scoped delivery |
| W2 | C20, C21 | Linux sandbox, broker protocol, isolated local corporate and cloud profiles, disposable kind. External installations remain untested. |
| W3 | C11, C12 | Context, experiment and outcome reporting |
| W4 | C5 | Attestation and rollback plan with human release control |
| W5 | C6, C7, C10 | Observations, release incidents and alarm tasks |
| W6 | C9, C13, C14, C22 | MCP interface and versioned contracts |
| W7 | C23, C24 | Reviewed comparable outcomes, owner risk and budget limits, opt-in paired verification |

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
- [x] **The autonomy is a test (W1, W2):** the whole cycle runs on a
      tree of its own with a harness of its own — no model of the cloud,
      no tracker, no forge, no key of anybody. The checks of the project
      are a configuration and not a part of the core: the core was bound
      to the project of the machine, and every check of this project was
      missing in another tree, and every one of them made the work
      unproved.
- [x] **The work is bounded (W2):** the time, the memory, the processor,
      the files and the size of the work place are all bounded, and the
      bounds are set in the child — a bound that is set in the parent
      would bound the parent too, and the parent is the machine of the
      person. The environment of the agent is built and not inherited,
      and the key of the run is short-lived: the agent receives a scoped broker socket only in an explicitly authorized profile.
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
