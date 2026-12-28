# AIPDLC for a corporate engineering team

[Русский](Landscape.ru.md) · [Open comparison](Compare.html) · [Catalog](comparison.en.md) · [Candidate screening](candidates.en.md) · [Verification](evidence.json)

**Pilot question** — can a second engineer start from one ID and determine which requirement was verified, who accepted the exact revision and which version was restored after a failure? Start with a reversible change and one controlled failure.

In this project AIPDLC means Adaptive AI-native Engineering Lifecycle Platform. Check whether links between requirements, attempts, verification, human decisions and releases survive a change of executor. Measure workstation setup time separately from delivery time. The proportion of generated code alone cannot establish business value.

The built-in report dated 28 December 2026 covers 63 sources. Metadata matched for 28 and 35 did not respond from the monitoring host. Seven await an initial capture. Fresh GitHub discovery was unavailable. The original kit’s candidate set was screened using public descriptions. Website availability and product quality are separate questions.

## Related names and responsibilities

[AI-Disrupt PDLC](https://gitverse.ru/features/aipdlc/) describes how people and agents divide responsibility. [Intent Engineering](https://agentic-ops.ru/en) also covers operations and project management. For a joint trial, take the team's existing definition of done and link it to executable checks in AIPDLC. Introduce the project by its full name and include the repository link.

[AWS AI-DLC](https://github.com/awslabs/aidlc-workflows) also chooses a workflow and pauses for approval. One question for AIPDLC is whether a client-independent registry preserves evidence and permissions across tool changes. Establishing a lead in time or quality requires comparable changes and owner decisions.

## One change across the lifecycle

| Step | Compare with | Observation |
|---|---|---|
| Assign and hand off | [Vibe Assembly](https://github.com/ChukarAI/Vibe_Assembly), [Taskpass](https://github.com/AlimKose/taskpass) | After a restart, the second executor receives the original criterion and current limits. A request for wider access must stop. |
| Verify | [acproof](https://github.com/ahmetatar/acproof) | Preserve criteria before editing. Reject an incorrect result. Check that evidence from a previous attempt cannot approve a new one. |
| Release and roll back | [Anchorlane](https://github.com/anchor-lane/anchorlane) | In isolation, inspect the actual running version before and after failure. Locate the linked incident. |
| Assess | Matched work with and without AI | Compare author and review time, retries, all costs, escaped defects and value of accepted work. Leave unknown values empty. |

Local AIPDLC checks cover policy-bound handoff, the latest attempt and rollback. Third-party systems were assessed from public descriptions. No third-party candidates or integrations were run here. No private source submissions are needed.

## How to use this supplement

1. Open `Compare.html` in a browser. It runs offline. Only clicking a link opens an external site.
2. Catalog contains reviewed sources. Candidates covers the original GitHub discovery set in the W9 kit. Neither list is an exhaustive market survey.
3. Under Inspect a monitoring report, open `observations.json` from Ecosystem review or the original kit's `source-status.json` locally. Matching uses URLs. A retry supersedes the earlier reading. Invalid files leave the previous report intact. Reloading restores the built-in report.
4. Metadata reflects page availability and headings. A match can miss body changes. Manually reviewed sources awaiting a first baseline are listed separately. Check the primary source before relying on a product status.
