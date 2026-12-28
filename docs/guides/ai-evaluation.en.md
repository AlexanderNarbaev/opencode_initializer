# When does an assistant help?

Compare one accepted change with the same work done another way. Keep the revision, acceptance tests, permissions, time limit and review standard fixed. Vary one factor per pair. Record the effect of the instruction, context and tools separately from the choice of model.

## Make work fit the executor

Give a narrowly specialized worker one file, its types, examples and a failing check. Split a larger task at testable boundaries. Ask a planner for assumptions, risks and alternatives before granting an implementation step. Any executor may stop and state a missing prerequisite. Preserve the decision and hand off the smallest reproducible example.

In the [owner policy](aipdlc-usage.en.md) add `require_capabilities` at the top level. Each label adds requirements. The `*` entry applies to all tasks. An optional `task_labels` on a way requires at least one matching label. The input ceiling includes mandatory rules. Example fragments for a task labeled `data` follow.

```json
{"require_capabilities":{"*":["review"],"data":["sql"]}}
```

```json
{"id":"query-review","harness":"/srv/workers/check-query","capabilities":["review","sql"],"task_labels":["data"],"max_input_bytes":32000}
```

The owner declares skills and approves the harness. A declaration does not grant permissions or prove competence. When the default lacks a required skill or input capacity, the first suitable allowed route must keep the network mode and stay within its cost ceiling. If none qualifies, a person must decide. Changing the policy changes the evidence used for comparisons.

## Public replay

The [observations](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/knowledge/change-study.json) cover Go functions for risk, elapsed time and median at revision `524909ca`. Each response replaced only a function body in an isolated copy. Published implementations passed and intentionally bad edits failed. The baseline reuses published code. It gives no estimate of unaided developer time.

| Input | Input tokens | Output tokens | Checks passed |
|---|---:|---:|---:|
| With neighboring code | 4,972 | 2,914 | 6/6 |
| Signature and instruction | 1,071 | 2,464 | 5/6 |

The short risk prompt led to one uncompilable change. The answer treated a slice index as a string label. Include type declarations when removing context. A single observation cannot identify the cause. The fixed Flash route passed 5/6, the selected M3 route passed 6/6. The selection stayed at its starting model. The subscription surcharge was zero. No winner or financial return has been established.

```bash
python3 -I scripts/aipdlc-changes.py --controls
python3 -I scripts/aipdlc-changes.py --replay
python3 -I scripts/aipdlc-value.py
```

These commands use the local Git history, Go and Bubblewrap. They never request a model. The authorization for the recorded study is exhausted.

## Review privately

Use a separate, protected file. Keep a single currency and the same workload in every group. Record each attempt including failed ones. Set a field to zero only when its measured value is zero. Keep unknowns as `null`. Classify a failure as `prompt`, `missing_context`, `tooling`, `project`, `model`, `other` or `unknown` only after examining the trace.

```bash
umask 077
review="$(mktemp)"
python3 -I scripts/aipdlc-value.py --template > "$review"
printf '%s\n' "$review"
```

For your own comparison, add `--study /private/study.json` when generating the template and when running the report. Follow the published study’s `attempts` format. If you supply `answer`, compute `answer_sha256` over its exact UTF-8 bytes, including spaces and line breaks.

Keep the attempts in their original order and leave `identity` unchanged. The template binds each review to its task, source snapshot, prompt, response, model, context, route, verification result and measurements. Identical responses to different prompts can take different amounts of time to review. Older files without `identity` lack this link. Generate a new template and review each entry again. A mismatch stops the calculation.

Enter the control group’s cost (`cost`), delivered value (`value`) and escaped defect count (`defects`) in `baseline`. The decision stays `unknown` until all three values are available. Fill in the per-attempt `reviews` and run the report.

```bash
python3 -I scripts/aipdlc-value.py --review "$review"
```

Total cost includes author, review and rework minutes at the stated hourly rate, provider expense, allocated subscription or infrastructure cost and defect cost. Divide by accepted changes only after all decisions. Record value once per accepted outcome. Compare net value and escaped defects with the same scope of work in the baseline. The report makes no automatic purchase or routing change.

Confirm that `baseline.cases` matches the work in the control group. Supply one attempt per task and snapshot for each variant. Match prompt digests within each context setting. When samples differ, `matched_cases` is `false` and the decision stays open.

## Check measurement boundaries

Measure completed seconds between the two timestamps. From midnight on 1 January 2026 UTC to 23:59:59.999999999 on 19 July UTC, exactly 17,279,999 whole seconds have elapsed. Local history, cluster import and the report must agree. A valid subsecond interval contributes zero to the report. Missing or reversed timestamps give an unknown duration. Only positive durations qualify for forecasting.

When comparing changes, keep the checks used for the original decision. Record additional boundary tests separately and apply them to the published implementation too. For an even sample the middle two integers are added exactly before conversion to a floating-point median. The extremes of a signed integer type give −0.5. This is an arithmetic stress test outside the range of normal durations.
