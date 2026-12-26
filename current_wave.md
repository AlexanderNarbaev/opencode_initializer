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
| W1 — the release | C5 | not started |
| W2 — the watch | C6, C7 | not started |
| W3 — the system develops itself | C8 | **in progress** — the tasks of the waves are in the registry |
| W4 — the parity on every push | C9 | not started |
| W5 — the alarms | C10 | not started |
| W6 — the peers and the models | C13, C14 | not started |
| W7 — the context and the measure | C11, C12 | not started |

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
