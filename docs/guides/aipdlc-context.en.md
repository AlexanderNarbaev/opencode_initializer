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
  "parts": [{"id": "input", "text": "The input is 41."}],
  "steps": [
    {"id": "read", "text": "Read the input.", "refs": ["input"]},
    {"id": "write", "text": "Use the saved result to write answer.txt."}
  ]
}
```

Each step takes only its named fragments, in source order. Its instruction and
the mandatory rules must fit alongside them. An unknown reference, a duplicate
identifier or an impossible budget stops the plan before the first invocation.
The offline control uses `full: true` and enough room for all fragments.
The comparison requires identical output bytes and all the same passing checks.
A regression or a skipped check fails it.

```bash
bash tests/ci/context.sh /path/to/aipdlc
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
