# AIPDLC corporate pilot

Use an isolated directory to test dispatch, output, tamper detection and review. Clear the Linux tools with an administrator first. Use a standard account on Linux with merged `/usr`, Bash, Git, Python 3.10+, Bubblewrap with `--disable-userns` and `prlimit`.

## W10 kit for Linux x86-64

[Download the Linux x86-64 W10 kit](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip) · [SHA-256](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip.sha256)

Only the ZIP is needed for transfer. Obtain the checksum over a trusted channel, place both files in an empty directory and run the commands below. Stop on mismatch. Open `W10/README.en.md`. This example uses unzip.

```bash
sha256sum -c aipdlc-w10-linux-amd64.zip.sha256 &&
unzip aipdlc-w10-linux-amd64.zip -d W10
```

For a different revision, a temporary build may be available. Obtain the ZIP and an independently verified checksum from the builder. For a published build, open [Tests runs](https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/test.yml) and find a successful run of the intended revision with the `aipdlc-w10-linux-amd64` artifact. Compare the inner archive SHA-256 with the `pilot` log or trusted build record. Stop on mismatch.

Unzip into an empty directory. Start with `README.en.md`. After `ready / awaiting_approval` see `aipdlc-w10/START.en.md` and the [outcome guide](outcomes.en.md). Extract a fresh copy to repeat. Use the same archive at both sites. Run `bash site.sh` from `aipdlc-w10` for C1. Keep records inside each site.

## Prepare a private copy

Use a reviewed checkout on a Linux build machine matching the target architecture. The build requires Go 1.25 or later. It uses the standard library and writes only to a new directory outside the project. If you received the kit already, start at the next section.

```bash
git rev-parse HEAD
python3 -I scripts/aipdlc-pilot.py build "$HOME/aipdlc-pilot"
```

Record the printed SHA-256 of the manifest alongside the revision in an independently trusted place. Transfer the directory according to company policy, preserving executable bits. No workstation bootstrap is required. The kit includes the CLI, schemas, sample worker, public study and an optional PostgreSQL setup script.

## Run and inspect

Compare the first line with the trusted digest before executing any code. Stop on any mismatch. Change to the actual directory if it differs.

```bash
cd "$HOME/aipdlc-pilot"
sha256sum SHA256SUMS
sha256sum -c SHA256SUMS
python3 -I pilot.py check
python3 -I pilot.py run
python3 -I pilot.py inspect
cat trial/result.txt
```

Expect `ready` and `awaiting_approval`. The offline worker writes a marker. The project verifies it. Inspect the attempt and evidence in `trial/knowledge/`. The trial refuses to reuse a directory. To repeat, preserve it under a different name. On a sandbox error, stop and ask the platform team to check user namespaces.

Only the reviewer who accepts the sample should run the next command. Use an internal identifier. Approval applies to this sample alone.

```bash
python3 -I pilot.py accept --by "$USER"
python3 -I pilot.py feedback --area review --rating 4
```

The rating is an example. Choose 1–5 and a category from `setup`, `execution`, `review`, `value`, `integration`. Inspect the JSON before sharing. The command prints only the scenario, state, category and rating. Nothing is uploaded. Keep private traces, approvals, names and financial inputs inside the company.

## Optional checks

Run these commands from the unpacked directory after verifying its checksum. Building from source requires a full Git clone including the documentation and tests.

### Compare profiles

C1 requires Python with `jsonschema` 4.19 or later. Choose a new private directory outside the kit. The trial checks the supplied binary, schemas, operations and verdicts on this machine. It runs the same task with different inputs under the `local`, `corporate` and `cloud` profiles. The correct result 42 awaits review. The incorrect result 41 is rejected.

```bash
python3 -I -B c1/field.py run "$HOME/w9-review"
python3 -I -B c1/field.py verify "$HOME/w9-review"
python3 -I -B c1/field.py summary "$HOME/w9-review"
```

The summary shows the manifest digest and check results. It is never sent automatically. Every profile reports `environment_verified: false`. The site owner must attest to the actual deployment. Retain the private directory, deployment log and decision internally.

### Site decisions

**At each actual site**, run the same verified kit independently. Retain the log and the site operator's confirmation inside the organization. Only after clearance to share, prepare a separate file outside the kit. Use a new path if the file already exists.

```bash
umask 077
python3 -I -B c1/field.py summary "$HOME/w9-review" > "$HOME/c1-summary.json"
```

Review the summary before sharing. It includes a `trial_id` marker, kit digest, executor, profiles and check results. The marker carries no name, path or organization. For older kits without this marker repeat the trial with the updated package. Transfer only the permitted summary through an approved channel.

**As project owner**, keep both summaries outside the repository as `c1-corporate.json` and `c1-cloud.json`. Compare the SHA-256 of `SHA256SUMS` against a trusted value obtained independently. Work from the kit directory and specify an absolute path to a separate project checkout containing `contracts`.

```bash
export AIPDLC_ROOT="$HOME/review-project"
kit_sha256="$(sha256sum SHA256SUMS | cut -d' ' -f1)"
./aipdlc site status --kit-sha256 "$kit_sha256" --json
```

The next command records a decision. Only run it after confirming the company deployment, the owner's approval and permission to publish this summary.

```bash
./aipdlc site record --site corporate --summary "$HOME/c1-corporate.json" \
  --kit-sha256 "$kit_sha256" --decision approve --owner-confirmed --publish-summary
```

Use `--decision reject` to decline or withdraw a current approval. Reapproval requires a fresh run. For the independent cloud site, separately verify placement and permission, use `--site cloud`, its own `c1-cloud.json` and the decision for that site. Repeat `site status`.

The command only updates the project's local `knowledge/site-reviews.jsonl`. The flags record the owner's declarations. The organization controls identity and write access. A pair of approvals (`both_approved`) applies only to the exact kit digest. Readiness displays site decisions separately from local checks. They grant no production authority.

### Compare with work without AI

Open `Review.html` locally in a trusted browser with sync disabled. For your own data, load the study first. Enter costs, value and defects for the control group, then review the attempts. Leave unknowns blank. To resume, load the same study followed by your review. Legacy files without `identity` cannot identify each attempt reliably. Review those results again manually.

Save JSON to a private directory. Use the first command for the included example or the second for a custom study. Supply your own paths.

```bash
python3 -I scripts/aipdlc-value.py --review "$HOME/review.json"
python3 -I scripts/aipdlc-value.py --study "$HOME/study.json" --review "$HOME/review.json"
```

Treat `matched_cases=false` or `unknown` as inconclusive. Discuss expansion with the owner. Form decisions apply to this comparison only. Keep costs and reviews inside your organization.

### Restore the team registry

On a separate approved host with local Docker and a preverified `postgres:16-alpine` image, test competing writers and history recovery. The test creates and removes its own offline containers, uses synthetic tasks and checks permissions after restoration.

```bash
bash tests/ci/team.sh ./aipdlc
```

## Test one real change

Use an isolated copy of a non-sensitive repository with a known test. Start from a clean revision. Confirm that a deliberately broken output fails. Compare the same requirement with and without assistance. Count review time, retries and defects. Do not connect production services or a model by default.

The following commands assume an existing test `scripts/check.sh` printing `verified`, a declared output `result.txt` and your own audited executable worker outside the project. Substitute real paths. Do not overwrite an existing registry. Inspect the diff before accepting.

```bash
export AIPDLC_ROOT="$HOME/review-copy"
export AIPDLC_HARNESS="$HOME/approved-worker"
export ISOLATED_CIRCUIT=true
unset AIPDLC_EXECUTION_POLICY AIPDLC_CONTEXT_PLAN AIPDLC_GITHUB_REPOSITORY
test -x "$AIPDLC_HARNESS" && test -d "$AIPDLC_ROOT/.git" || exit 1
mkdir "$AIPDLC_ROOT/knowledge" "$AIPDLC_ROOT/contracts" || exit 1
cp contracts/*.schema.json "$AIPDLC_ROOT/contracts/"
./aipdlc requirement add Report --by "$USER" --criterion 'Report verified' --check scripts/check.sh --expected verified
python3 -I scripts/aipdlc.py task add Report --id T-REPORT --requirement REQ-001 --artifacts result.txt
./aipdlc cycle --task T-REPORT
git -C "$AIPDLC_ROOT" status --short
./aipdlc measure --json
```

For feedback, share the steps, expected result, observed result and what you would change first. Use invented names and remove raw data. Preserve required evidence, then discard the isolated copies under your retention policy. No daemon needs to be stopped.
