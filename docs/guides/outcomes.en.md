# Evaluate team outcomes

Choose a cohort with known checks before starting. Prepare two independent copies of the same snapshot per task. Complete one with assistance and one without AI. Apply the same checks and defect observation window. Alternate the order to limit carryover. Have a reviewer decide on each result separately.

## Capture the work

Run these commands from `aipdlc-pilot` after starting the example. For your project replace the path to `trial` with the absolute path to your project registry root. Keep the directory printed by the last command. The example remains undecided until a person reviews it.

```bash
umask 077
export AIPDLC_ROOT="$PWD/trial"
private=$(mktemp -d "$HOME/aipdlc-review.XXXXXXXX")
./aipdlc outcomes --json
./aipdlc outcomes --template > "$private/cases.json"
printf '%s\n' "$private"
```

The summary reports retries, first-attempt acceptance, linked incidents and confirmed lessons. Check `usage_source` for token provenance. The panel reads only aggregates. The worksheet contains task identifiers. Keep it and all records inside the organization.

## Fill out the worksheet

Set `currency` in `cases.json` to a code such as `USD`. Preserve order, `task` and `receipt_sha256`. Regenerate after changes to a task, attempt, incident link or review. Include all tasks with completed attempts, including refusals.

- Enter `control_accepted` for the unassisted decision and attest to the same checks with `same_checks`. The registry supplies the assisted decision. In both `work` and `without_ai`, enter `source_sha256` for the same initial archive. The reviewer attests that the archive belongs to the task.
- Sum person-minutes across attempts. Split time among `author_minutes`, `review_minutes`, `rework_minutes` and `mentor_minutes` without double counting. Use the time-weighted hourly rate for all participants in `hourly_minor`.
- Use integer minor currency units such as cents. Record request charges in `provider_minor` (zero without AI), allocated subscription and infrastructure costs in `allocated_minor`, additional defect losses in `defect_minor` and accepted value in `value_minor`. Rejected work has zero value. Leave unknown quantities `null`.
- Record `escaped_defects`. Give the participant a similar task without hints. Set `independent_repeat` to `true` for an independent pass with the same checks. Leave it `null` without an observation.

Run the comparison from the same shell.

```bash
./aipdlc outcomes --assessment "$private/cases.json" --json
```

## Interpret results

`matched` counts complete pairs. Missing evidence appears in `gaps` and keeps the decision `unknown`. For complete cohorts `net_delta_minor` is assisted net value minus unassisted net value. Each net value deducts time, requests, allocated overhead and defect losses.

`review` invites discussion of expansion only for positive net value, an improvement over the control and no regression in acceptance, defects or independent follow-up in any pair. Other complete cohorts return `do_not_expand`. The owner decides. Check work conditions and errors in the task description before attributing results to the model.

For sensitive paths including authorization, secrets and CI workflows, the system checks declared files and actual deliveries. One path may require several permissions. Review policy and the entire change set before retrying a refused delivery.
