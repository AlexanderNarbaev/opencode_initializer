# AIPDLC architecture

An accepted change should be traceable from a requirement to a running build and back. Start with the [offline example](../guides/aipdlc-usage.en.md) or the [corporate trial](../guides/corporate-pilot.en.md). The workstation installer is optional for these exercises.

## Follow one change

| Decision | Owner | Record |
|---|---|---|
| What should change? | The requester states a requirement, an executable check and an expected result. | Requirement and task |
| What can start? | The planner orders eligible tasks by increasing priority number. Dependencies block execution. | Plan derived from tasks |
| Who can do it? | The owner limits tools, capabilities, context, risk, cost and network access. The selector checks those limits. | Policy and chosen route |
| What happened? | The executor receives a bounded input. A retry creates another attempt. | Run, context digest and artifacts |
| What passed? | The verifier runs the approved project checks. A skipped check leaves a gap. | Evidence and verdict |
| May the result proceed? | A reviewer examines the change and decides. A release also needs attestation and a rollback target. | Approval, release and deployment |
| What went wrong? | A monitor proposes an incident after sustained failure. A person confirms it and assigns follow-up work. | Observation, incident and task |

A proposed lesson has no effect until a person approves it. Approval of a task, a lesson, a release and an economic assessment are separate decisions.

## Components and boundaries

- **Project files.** JSON Schema contracts live in `contracts/`. Records in `knowledge/` belong to the project. The Go CLI in `core/cmd/aipdlc` coordinates the planner, executor, verifier and store. The panel reads the core reports and registry. An [independent client](../guides/integrations.en.md) can query MCP.
- **Local and shared work.** File locks protect concurrent updates. A recovery journal lets interrupted changes to several tables resume. An invalid journal requires investigation. For [team snapshots](../guides/aipdlc-team.en.md) PostgreSQL checks the parent revision and records the writer. Resolve conflicts in a separate copy. Git carries code and project policy.
- **Execution.** The Linux sandbox starts offline. A networked worker requires explicit authorization and a broker. The [context guide](../guides/aipdlc-context.en.md) explains private traces, mandatory rules and recovery. The operator in `operator/` runs tasks in pods. The parity trial uses a disposable kind cluster. Local corporate and cloud profiles do not certify a remote deployment.
- **Operations.** The [Docker trial](../guides/aipdlc-release.en.md) checks a static artifact against the approved digest, polls a local target and tests rollback. A deployment record describes a past event. Use the live probe for current state.
- **Measurement.** Compare equivalent tasks and keep failed attempts in the cost. Separate provider usage from estimates and test fixtures. The [evaluation guide](../guides/ai-evaluation.en.md) describes review, rework, defects and value.

## Check a checkout

Run from the project root. The final command verifies the recorded results against the current files. To repeat the trials, see the [execution procedure](../requirements/aipdlc-execution.en.md).

```bash
bash dev.sh aipdlc plan --explain
bash dev.sh aipdlc measure --json
bash dev.sh aipdlc readiness --profile pilot --require
bash scripts/check-contracts.sh
bash scripts/check-knowledge-consistency.sh
bash scripts/check-aipdlc-evidence.sh
```

## Design records

[Go core](adr/aipdlc-core-language.en.md) · [Project-owned records](adr/aipdlc-memory-in-project.en.md) · [W9 acceptance criteria](../requirements/aipdlc-w9.en.md) · [Earlier operator design](https://github.com/AlexanderNarbaev/opencode_initializer/blob/524909ca809809b3bbdd4bd6d944d98e5f6271b2/docs/architecture/aipdlc.en.md)
