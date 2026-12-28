# W10. Local operational validation

Updated 2026-12-28T10:19:49Z

AlexanderNarbaev accepted T-W10-001 through T-W10-006 at [b5f0e82387fb](https://github.com/AlexanderNarbaev/opencode_initializer/commit/b5f0e82387fbc543bb3e8310cabeae5b39ccc468) after the local checks passed. The [decisions](knowledge/approvals.jsonl) identify each task, run and verdict. The decision excludes external placement, production authorization, model ranking and economic return.

Read the [W10 criteria](docs/requirements/aipdlc-w10.en.md), [team outcomes](docs/guides/outcomes.en.md) and [руководство пилота](docs/guides/corporate-pilot.ru.md). External C1 reports remain at each site. The owner reviews each permitted anonymized summary separately.

## Previous decisions

AlexanderNarbaev accepted T-W9-001 through T-W9-006 at [49deb9678c](https://github.com/AlexanderNarbaev/opencode_initializer/commit/49deb9678c1c551755c81c427f84943dd603a9b2) after [CI passed](https://github.com/AlexanderNarbaev/opencode_initializer/actions/runs/52247356290). The decision covers the verified pilot scope. External installations and economic return are still open. See the [English guide](docs/guides/corporate-pilot.en.md), [русское руководство](docs/guides/corporate-pilot.ru.md) and [acceptance criteria](docs/requirements/aipdlc-w9.en.md).

The owner accepted T-W2-006 and T-W7-003 in [the published registry](https://github.com/AlexanderNarbaev/opencode_initializer/commit/e94a1059b936e14e13c4f8e43157d4c622bc03a6). AlexanderNarbaev also accepted T-W8-001 through T-W8-004 after their local cycles passed. See [the decisions](knowledge/approvals.jsonl) and [the implementation](https://github.com/AlexanderNarbaev/opencode_initializer/commit/efe1a0ded57ef4f2fa3ef68994987d6296f71c77). Product readiness still depends on the evidence required for each profile. Read [W8 acceptance](docs/requirements/aipdlc-w8.en.md) and the [wave plan](docs/plans/aipdlc-vision-2027.md).

```bash
bash dev.sh aipdlc plan --explain
bash dev.sh aipdlc readiness --json
bash dev.sh aipdlc measure --json
```

The panel and CLI read the [same findings](knowledge/readiness.json). Each describes a result, its scope, supporting tests and a remaining gap. [The execution receipt](knowledge/execution-proof.json) binds tests to the files they exercised. [The subscription study](knowledge/route-study.json) keeps automated checks separate from human reviews.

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
| W8 | C1–C24 | Evidence and missing checks by product profile, regression controls, results of paired public tasks |
| W9 | C1, C5–C7, C9–C14, C16, C17, C22, C24 | Isolated pilot, team snapshots, observation and rollback, interoperability, task context and economic evaluation |

## W9 scope

Check the [readiness registry](knowledge/readiness.json) for each finding. C1 remains partial. The cloud and corporate profiles ran locally. A disposable kind cluster exercised positive and negative controls. A company installation, independent security review and production rollout remain unverified. Each site keeps its private trial data. Only an authorized anonymous summary and a separate owner decision can enter the project registry. Readiness reports group those decisions by kit digest.

The [public change study](knowledge/change-study.json) preserves the failed edit. It establishes neither a preferred model nor a financial return. Costs, value, reviewer time, defects and rework belong in the [private evaluation](docs/guides/ai-evaluation.en.md). The [public tracker trial](knowledge/tracker-study.json) was read-only. CI links in the readiness registry apply to its recorded baseline.
