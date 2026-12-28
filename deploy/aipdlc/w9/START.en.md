# Evaluate AIPDLC inside your organization

[Русский](START.ru.md) · [W9 results](W9.en.md) · [Pilot scenario](Landscape.en.md) · [Comparison](comparison.en.md) · [Cost assessment](Costs.en.md) · [Practical checks](Checks.en.md)

1. Compare the archive SHA-256 with a trusted value. Extract it into a new directory on an isolated Linux x86-64 machine as a standard user. Open a terminal beside this file.
2. Check for Bash, Git, sha256sum, Python 3.10+, prlimit, merged /usr, Bubblewrap with --disable-userns and enabled user namespaces. No provider credentials or company code are required. Run the block below once. A checksum mismatch stops execution.

```bash
bash start.sh
```

3. Look for `ready` and `awaiting_approval`. Inspect the result and the evidence under `aipdlc-pilot/trial/knowledge/`. Continue in the [guide](aipdlc-pilot/README.en.md) after the first run. Acceptance applies only to the sample.
4. Optionally follow the same guide to run C1, open the [review form](aipdlc-pilot/Review.html) or rehearse database recovery. C1 needs jsonschema 4.19+. The database trial needs a separate approved host with local Docker and a preverified postgres:16-alpine image.
5. Keep private records internal. Feedback can describe one anonymized step, the expected and observed results and a priority improvement. Share only through an approved channel.

See Site decisions in the guide for the C1 procedure. Each summary needs a trial_id. Rerun older trials with this build and keep the site records private.

Fill out any legacy review without identity again. Earlier versions could mix identical answers across contexts. When comparing approaches, retain a control without AI and account for review time, rework and failed attempts.

## Next steps

- The [interactive catalog](Compare.html) supports offline search, filtering and comparison. Opening an external source requires a connection. [Candidates](candidates.en.md) are assessed separately.
- The [control without AI](analysis/README.en.md) includes instructions for entering local costs.
- Extract a fresh copy for another run. If company policy blocks user namespaces, refer the requirements to an administrator. Keep isolation enabled.

## W10 checks

Run `bash site.sh` from the bundle root. It checks the inner manifest and creates a private directory under your home. Use its printed path with the `records` subdirectory for C1. The default interpreter is `/usr/bin/python3` with jsonschema 4.19+. Set `C1_PYTHON` to use a different trusted interpreter. The owner decides which anonymized summary to allow for each site. The script sends nothing.

Run the [exercises](Checks.en.md) and [evaluate team effort](aipdlc-pilot/outcomes.en.md). The [context](Context.en.md), [team](Team.en.md) and [import](Integrations.en.md) guides also cover repository workflows. In the kit replace `dev aipdlc` with the absolute path to `aipdlc-pilot/aipdlc` and set `AIPDLC_ROOT` for your project. W9 results refer to the earlier revision. Catalog observations reflect the date of each check.
