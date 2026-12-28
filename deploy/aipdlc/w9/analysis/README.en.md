# W9. What a shorter prompt saved

[Русский](README.ru.md) · [Measurements](results.json) · [Patch verification](../evidence.json) · [Control costs](#control-without-ai)

**Across six pairs, shorter prompts cut total tokens from 7,886 to 3,535, a 55.2% reduction. One edit stopped compiling.** When asking for a loop over a collection, keep the field type and a short example. Test that guidance on your own changes before adjusting routing.

This analysis uses data from [PR #13](https://github.com/AlexanderNarbaev/opencode_initializer/pull/13) at `d8ab243ca3`. It adds no provider calls, owner decisions or external deployments. The study reconstructs functions from the published snapshot `524909ca80`. Full prompts include surrounding source. Focused prompts retain the signature and task description. Each of three tasks has one attempt per model and context combination.

## Original results

| Executor | Context | Project checks | Input | Output | Request time, s |
|---|---|---:|---:|---:|---:|
| M3.1-Flash, fixed | full | 3/3 | 2,456 | 2,589 | 147.401 |
| M3.1-Flash, fixed | focused | 2/3 | 434 | 2,138 | 20.096 |
| M3, initial W7 choice | full | 3/3 | 2,516 | 325 | 7.313 |
| M3, initial W7 choice | focused | 3/3 | 637 | 326 | 5.421 |

M3 consumed fewer total tokens and responded faster in all six pairs with identical text. The first Flash call took 127.890 seconds and heavily influenced the total. Median request times were 8.0815 seconds for Flash and 2.126 for M3. W7 kept the initial route throughout. This comparison cannot establish the effect of learning. The provider counted different input token volumes for the same text on the two models.

The 12 original attempts used 11,421 tokens, including 1,236 for the failed edit. The provider surcharge was USD 0. Individual answers have no human review. W9 task acceptance covered the implementation of the system. The cost per accepted change and return remain unknown.

## Additional checks

These probes were written after inspecting the responses. Use them to identify missing tests. They cannot establish an independent model ranking. The original 11/12 result stands.

* **T-W2-001.** The full prompt included a nearby loop over the labels. The focused prompt omitted it. Flash compared the slice index to a string. Changing only `for label` to `for _, label` locally passed the original checks and 216 label sequences. The other three answers and published control passed too. One observation cannot establish why the model made that choice.
* **T-W3-001.** One nanosecond short of 200 days, both the published implementation and focused M3 returned 17,280,000 instead of 17,279,999 completed seconds. The other three answers passed. The checks also covered offsets, fractional intervals and leap days.
* **T-W8-003.** The reference and all four answers returned 0 instead of −0.5 for the minimum and maximum signed integers. This numerical stress test lies outside ordinary nonnegative durations.

This build includes fixes for INC-028 and INC-029. [Before](before.txt) · [After](after.txt). The two CLIs produced identical reports on the original registry. Historical comparison results stand.

For developers. Replay from the root of a full checkout with Git history requires Linux x86-64, Python 3.10+, Go 1.26.12 installed, prlimit and Bubblewrap. No provider is contacted. This step is optional for the pilot.

```bash
GOTOOLCHAIN=go1.26.12 python3 -I deploy/aipdlc/w9/analysis/replay.py
```

## Control without AI

Start in the extracted `analysis` directory. Keep the original kit intact. Store private inputs in a restricted directory outside the project and kit. The example uses the bundled study. For your own study, pass the same `--study /private/study.json` to both `aipdlc-value.py` commands.

```bash
umask 077
pilot=../aipdlc-pilot
work="$(mktemp -d)"
printf '%s\n' "$work"
python3 -I "$pilot/scripts/aipdlc-value.py" --template > "$work/review.json"
python3 -I baseline.py "$work/review.json" --template > "$work/control.json"
```

Fill in the AI reviews in `review.json` and leave the baseline totals empty. In `control.json` record one row for the same task and source snapshot without AI. Preserve the order and identifiers. If you change currency, use the same code in both files. Include every attempt, even rejected work. Add nonoverlapping author, review and rework minutes at a common or weighted hourly rate. Record allocated infrastructure costs, defect costs and escaped defects separately. Avoid double-counting rework. Count value once for accepted work. Assign zero value to rejected work. Leave unknowns as `null`.

```bash
python3 -I baseline.py "$work/review.json" --control "$work/control.json" > "$work/combined.json" &&
python3 -I "$pilot/scripts/aipdlc-value.py" --review "$work/combined.json"
```

This tool refuses to replace an existing baseline. The kit CLI checks answer identity. Leave decisions open when `matched_cases=false` or the decision is `unknown`. Run `python3 -I test_baseline.py "$pilot"` for the local tests. Their example costs never enter the report.
