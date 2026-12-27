# The protocol of the engineering cycle

> **Date:** 2026-12-27
> **Status:** the specification of the cycle; the wave **W1** is the work that closes it
> **Requirement:** FR-016 — one engineering cycle runs completely on one machine, without a paid service
> **Criterion:** C19

## Why this document exists

The system has the pieces of a cycle: a task, a run, a verdict, an
incident, a lesson. What it does not have is **the cycle itself** — the
path from a requirement to a result that a person accepted, and the
evidence that says what happened on the way.

The pieces are not the cycle. A task without a criterion that runs is a
wish with a priority. A run without an identity is a log line. A verdict
without evidence is an opinion of the machine about itself.

## The cycle

```
    requirement ──► plan ──► execution ──► verification ──► evidence ──► approval ──► outcome
         │             │            │              │             │           │           │
    REQ-001         order      X-attempt      checks       EV-…        AP-001      the state
                    walls                    of the       digest      by a        of the
                    forecast                project      method      person      requirement
```

Every arrow is a thing that is written down. Every thing that is written
down has its own identity, and the identity is of the thing and not of
the task it belongs to.

## The entities

### Requirement — `REQ-001`

The intent of the work, in the words of the person. It carries the
criteria that say what "done" means.

| Field | Meaning |
|---|---|
| `id` | `REQ-001` — the identity of the requirement |
| `title` | what is wanted, in one line |
| `description` | the whole of it, in the words of the person |
| `priority` | the order of the requirements among themselves |
| `status` | `proposed`, `approved`, `in_progress`, `done`, `rejected` |
| `criteria` | the acceptance criteria, each bound to a check |
| `task_refs` | the tasks that carry this requirement |
| `approved_by`, `approved_at` | who wrote it and when it was accepted for the work |

A requirement that is not approved is not executed. The person who writes
a requirement approves it by writing it — the author is the approver, and
the author is written down.

### Acceptance criterion — `AC-001`

The condition that says the work is done, **bound to something that can
be run**.

| Field | Meaning |
|---|---|
| `id` | `AC-001` — the identity of the criterion |
| `text` | the condition, in the words of the person |
| `check` | what proves it: a script, a test, a query, an evaluation |
| `expected` | what the check must say for the criterion to be met |
| `required` | whether the criterion must be met for the verdict to pass |
| `status` | `pending`, `pass`, `fail`, `unverified` |
| `evidence_refs` | the evidence that proves it |

**The presence of a file is not the proof of a criterion.** "The
authorisation works when the token expires" cannot be proved by the
existence of the file `auth.go`. The criterion names a check, the check
is run, and the answer of the check is the answer of the criterion.

A criterion without a check is `unverified`: it is not met, and the
verdict says that it was not proved.

### Execution — `R-T-001-1`

One attempt of one executor to do one task.

**A task and an execution are different things.** One task has several
attempts, several models, several executors and several workspaces, and
every attempt has its own identity: the run of the second attempt of
`T-001` is not the run of the first.

| Field | Meaning |
|---|---|
| `id` | `R-T-001-1` — the attempt, and the attempt it is |
| `task_ref` | the task the attempt is for |
| `attempt` | which attempt of the task this is |
| `executor` | `local` or `k8s` — who does the work |
| `agent` | which agent does it |
| `model` | which model the agent thinks with |
| `environment` | `local`, `cloud`, `corporate`, `cluster` |
| `workspace` | the isolated place the work happened in |
| `status` | `running`, `succeeded`, `failed`, `rejected`, `cancelled` |
| `exit_code` | what the harness answered |
| `started_at`, `finished_at` | when it began and ended |
| `artifacts` | the files the work left |
| `evidence_refs` | the evidence that was collected |
| `verdict_ref` | the verdict that judged it |

### Evidence — `EV-001`

What was collected, and how much it is worth.

**Evidence is a thing of its own.** It has an identity, a kind, a
source, a time, a digest, a link to the attempt and to the criterion it
proves, the method that produced it, and its trustworthiness.

| Field | Meaning |
|---|---|
| `id` | `EV-001` |
| `kind` | `artifact`, `test-result`, `evaluation`, `log`, `diff`, `report` |
| `source` | what produced it |
| `run_ref` | the attempt it came from |
| `criterion_ref` | the criterion it proves |
| `method` | how it was obtained: `check`, `command`, `human`, `system` |
| `digest` | the digest of the content |
| `path` | where the content is, when it is a file |
| `detail` | what it says |
| `trust` | `verified`, `unverified`, `claimed` |
| `created_at` | when it was collected |

The trust of the evidence is what the method gives it: the answer of a
check that ran is `verified`; the word of a person is `claimed` until a
check says otherwise; a check that was needed and did not run leaves
`unverified`.

### Approval — `AP-001`

The decision of a person about a result.

| Field | Meaning |
|---|---|
| `id` | `AP-001` |
| `subject_ref` | what is approved: the task, the requirement, the run |
| `subject_kind` | `task`, `requirement`, `run` |
| `decision` | `approved` or `rejected` |
| `by` | who decided |
| `reason` | why, when it was refused |
| `decided_at` | when |

The approval is the last step of the cycle and it is the only step that
a person alone can do. **Until the approval exists, the result is not
the result of the requirement** — the task is `awaiting_approval`, and
the forecast of the machine does not count it as done.

## The policy — who may do what

There is no single switch of autonomy. Every capability has its own
policy, and the policy of an operation is decided by the risk of that
operation.

| Capability | Default |
|---|---|
| `research` | autonomous |
| `specify` | autonomous, and the result is checked |
| `architect` | shared with the specialist |
| `plan` | autonomous within the given limits |
| `code` | in an isolated workspace |
| `test` | autonomous in the sandbox |
| `dependencies` | by the rules of the project |
| `network` | by the allowed directions |
| `branch` | autonomous |
| `pull-request` | autonomous |
| `merge` | by the policy of the project |
| `deploy` | by the risk and by the rights |
| `secrets` | a separate permission |

The risk of an operation is a function of six things: the ambiguity of
the task, the potential harm, how easily the action can be undone, how
well the assumptions are checked, the confirmed competence of the
executor, and whether an independent way to verify the result exists.

The score of the risk picks the row of the matrix. The decision carries
the reason with it: the person of the machine reads why the system chose
that amount of autonomy, and why it did not recommend a change.

## The steps of the cycle

1. **The requirement is read.** It must be approved; a requirement that
   is not approved is not executed.
2. **The criteria are bound.** Every criterion names a check. A criterion
   without a check is not met and the cycle says so.
3. **The task is made.** One task carries the requirement, its criteria
   and the checks of the project.
4. **The plan is built.** The order is read from the tasks, the walls
   are the dependencies, the forecast is the median of the history of
   the work of both places.
5. **The policy is asked.** The decision of the policy is written down
   with its reason. A decision of `denied` stops the cycle here.
6. **The workspace is made.** The work happens in a place of its own,
   with the limits it was given.
7. **The execution runs.** The attempt is written down before the work
   starts, so that a machine that was stopped in the middle says that the
   work was started and never finished.
8. **The verification runs.** The checks of the project decide, and the
   check of every criterion decides its own criterion. The verdict is
   strict: the work that nobody proved is not a pass.
9. **The evidence is collected.** Every artifact, every answer of a
   check and every log becomes evidence with a digest and a method.
10. **The task waits for a person.** The status is
    `awaiting_approval`. It is not `done`: nobody has accepted it yet.
11. **The approval is made.** The person approves or refuses, with the
    reason. On the approval the task becomes `done`, the requirement
    becomes `done`, and the history of the machine learns the time of
    the work — and only then.

## The failure of every step

| The step that failed | What the cycle says |
|---|---|
| the requirement is not approved | the cycle does not start |
| a criterion has no check | the criterion is `unverified`, and the verdict is not a pass |
| the policy denies the operation | the cycle stops, with the reason |
| the work did not finish | the attempt is `failed`, the task is `failed` |
| the checks did not pass | the verdict is `fail`, the task is `failed`, the evidence is kept |
| the checks could not run | the verdict is `unverified`, the task is `failed`, and the difference is said |
| the person refused | the task is `failed`, the reason of the refusal is kept, and the requirement is not done |

**The evidence of a failed work is kept.** The evidence of a work that
was refused is the most valuable thing the system has: it says what was
tried and what the machine found.

## What the cycle does not do

- It does not replace the tracker, the CI, the IDE or the deployment:
  the cycle is the layer that connects them.
- It does not approve itself. The system may check its own work, and the
  approval of the result of the work of the system is the decision of a
  person.
- It does not learn from the result without a person. The lesson is
  proposed by the machine and confirmed by a person, and the criterion
  that was proved becomes a check that runs.
