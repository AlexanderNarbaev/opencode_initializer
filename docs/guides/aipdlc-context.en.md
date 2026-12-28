# Context and costs in AIPDLC

A controlled step is one invocation of the harness or the explicit pod command.
The core cannot see internal model turns. Each invocation receives the task,
acceptance conditions, checks, default checklist, approved lessons and rules
verbatim. A missing optional registry means that no such rules are configured.
Unreadable or invalid registries stop execution. The standard prompt has a
16,384-byte limit. Tokens are reported separately.

## Running an offline comparison

Set `AIPDLC_CONTEXT_PLAN` to the path of a private UTF-8 JSON file outside
the project. The plan is for one offline task. The usual rights checks, time
limit and isolated workspace still apply. A custom plan cannot use the
provider broker. Keep the file away from the agent and out of version control.

```json
{
  "budget_bytes": 4096,
  "full": false,
  "parts": [
    {"id": "rule", "text": "Use the highest risk floor.", "required": true},
    {"id": "type", "text": "Labels []string"},
    {"id": "example", "text": "for _, label := range request.Task.Labels { ... }", "requires": ["type"]},
    {"id": "input", "text": "func riskFloorOf(request Request) int", "requires": ["example"]}
  ],
  "steps": [
    {"id": "edit", "text": "Implement this function.", "refs": ["input"]},
    {"id": "verify", "text": "Run the checks."}
  ]
}
```

The short W9 prompt omitted a slice iteration example. One edit used an
index where a string was needed. Here the owner links the signature to the
example and the example to the type. The `required` rule survives every
step. For `edit`, the step's `refs` and all transitive `requires` also retain
the type, example and signature. Each fragment appears once in source
order. The core relies on declared dependencies. It cannot infer missing
ones from the source code.

Use `context preview` to inspect the fragment IDs and the required, selected
and full UTF-8 byte counts per step, including separators. The preview keeps
the text private and neither invokes the harness nor creates a run record.
Use `choose --task` to check a configured route. Its window must fit the
longest step, including criteria from the linked requirement. The executor
checks the limit again before dispatch.

An empty required fragment, an unknown or repeated reference, a cycle,
a duplicate ID or an impossible budget on any step stops the plan before
the first invocation. The offline control uses `full: true` and enough room
for all fragments. The test requires identical output bytes and all the
same passing checks. A skipped check fails it.

```bash
bash tests/ci/context.sh /path/to/aipdlc
AIPDLC_CONTEXT_PLAN=/private/plan.json dev aipdlc context preview --task T-EXAMPLE --json
AIPDLC_CONTEXT_PLAN=/private/plan.json dev aipdlc choose --task T-EXAMPLE --json
AIPDLC_CONTEXT_PLAN=/private/plan.json dev aipdlc cycle --task T-EXAMPLE --json
dev aipdlc context restore --digest "$CONTEXT_DIGEST" --part input > /private/input.txt
```

Use the run's `context_digest`. Omitting `--part` prints the entire private
trace, including the prompts. Store sensitive output in an access-controlled
location. Local traces live under `.aipdlc/context/` with file mode 0600.
Keep them with the project backup. The operator requires an agent image with
`/aipdlc/aipdlc`. It supplies `AIPDLC_CONTEXT_PROMPT` to explicit commands and
emits a final `AIPDLC_MEASUREMENT=` record. The trace lives under
`/tmp/.aipdlc/context/` on the work volume and expires with it. Preserve that
directory privately before deleting the volume if later recovery is required.

For public project tasks only, `AIPDLC_PUBLIC_CONTEXT=1` permits replay of a
standard single step from the registered task, requirement and rules. The
operation stores timing and the synthetic flag. An absent private trace is
accepted only if the rebuilt trace has the exact recorded SHA-256. A damaged
trace always fails. Custom plans remain private.

## Reading the results

`usage_measured` distinguishes harness totals, estimates and mixed data.
The fallback rounds each input and output up at four bytes per token.
An explicit pod command and a local `AIPDLC_HARNESS` override cannot report
provider spend. A known unit price permits an `estimated_money` figure.
Measured token charges require trusted usage and a common currency. These
figures exclude fixed subscription fees. The forecast requires a distinct
run, proof, matching duration and human approval. Overrides, full controls
and unbound imported durations are excluded. The offline comparison exercises
the pod entrypoint locally. Live kind parity is a separate check.

## Comparing routes without new requests

From the project root, replay the choices on recorded W9 attempts. W9
completed each edit check before issuing the next request. Use `--serial`
only for this protocol. Overlapping intervals are rejected. Otherwise
supply an RFC 3339 `verified_at` per attempt. A result with unknown timing
contributes to totals and cannot influence later choices.

```bash
dev aipdlc choose replay --study knowledge/change-study.json --serial --json
dev aipdlc choose replay --study knowledge/change-study.json --serial --review /private/review.json --json
```

The second command uses [private reviews](ai-evaluation.en.md). Preserve
each attempt's `identity` and provide its `accepted` decision, reviewer
in `by` and the actual RFC 3339 decision time in `decided_at`. Review follows
verification. Later decisions cannot change earlier choices. Reviews without
a name or time do not count. An answer that failed verification cannot be
accepted. The owner supplies reviewer names and times. The command checks
their association with the attempt and cannot authenticate the reviewer.

Use one revision, declared `fixed` and `default` models, zero surcharge
and one attempt per arm on the same task snapshot and prompt within each
context mode. Restrict the model names with a comma-separated `--allow` list.
Replay makes no new calls, writes no registry and leaves live routing unchanged.

The `checks` simulation uses project checks. The `human` simulation uses
per-answer decisions. Within each context mode, both results of a prior
pair must be available strictly before the current pair starts. Until
`--min-samples` pairs are available (default 2), the policy uses `fixed`.
Switching requires a success-rate gain above `--noise` (default 0.05).
On an exact tie with some successes, relative savings in total tokens must
exceed the same threshold. Totals include failures. The separate
`after_warmup_totals` cover choices with sufficient prior evidence.

An observed adaptive advantage requires complete human reviews, enough
distinct tasks for both decisions after warmup and an acceptance-rate
gain above the threshold over both constant routes. W9 had no per-answer
reviews. Both check-based switches concerned the same task. A null
`winner` leaves the advantage unconfirmed. This retrospective exercise
cannot establish learning by the live router or a return on investment.
