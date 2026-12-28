# W8. Evidence of readiness

Updated 2026-12-28T05:12:04Z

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
