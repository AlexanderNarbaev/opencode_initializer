# AIPDLC execution and acceptance

This specification refines FR-013 through FR-017 and FR-020 for the current wave.

## W0 and W1 — durable proof

One task may have several attempts. Reserve a new run ID under a writer lock.
Record the execution environment, operation, cost basis and outcome against that
attempt. Each verdict identifies its run and evidence. Keep the earlier records
after a refusal or retry. Writers in Go and Python lock the same sidecar during
read, modification and atomic replacement. Reject malformed rows and duplicate
identities. Preserve unrelated fields and rows during concurrent updates.

An approved requirement supplies named criteria, runnable project checks and
nonempty expected answers. Task criteria cannot discard them. A missing check,
missing proof or unknown decision cannot establish acceptance. A failed process
cannot pass. Consult rights before execution. Approval requires the waiting
state, a successful current run, its passing verdict and its evidence. A new
attempt invalidates prior authorization for delivery and review.

Exercise the public CLI on an existing temporary Git repository with a local
harness and no credentials. Inspect the evidence, reject a missing proof, retry
and record a human decision. Run project checks against the project registry.
Record defects as incidents. Only a person may confirm a lesson.

## W2 — bounded execution and parity

Each attempt has a private workspace. Apply file, network, process, memory,
time and tool constraints before starting work. Refuse unavailable isolation.
No ambient provider secret may reach autonomous work. A credential for a
networked run must be scoped and expiring. Removing a copy of a permanent
secret does not expire the secret.

Exercise one scenario on local, corporate and cloud profiles and in kind.
Compare actual work, checks, verdict and waiting state. Keep the environment
as run metadata. Report the difference between a local profile test and a
real external installation. A missing cluster is a skip outside a required
parity run and a failure in the required run. Clean up only test-owned objects.

## W7 — measured selection

Choose only a configured, authorized way with comparable observations and
an accepted outcome. Apply the risk bound before comparing quality, cost per
accepted result and duration. Retain the configured route when evidence is
insufficient. Record the selected way and explanation with the attempt.
No selection can grant permissions or silently start a paid experiment.

## Owner decisions

Use Linux bubblewrap by default and explicit network opt-in. Cloud and corporate
acceptance covers isolated local profiles. External installations are untested.
The owner can authorize automatic comparisons within a budget. Charge a
conservative reservation under lock before invoking a networked contender.
No implicit monthly allowance. No routing change on a tie within noise.
A comparison runs on the same input, never delivers changes, and cannot
substitute for human approval. Only a policy outside the repository can
authorize a harness or budget.

## Reproduce a W9 receipt

Use a disposable Linux checkout with full Git history, including the baseline named in the study. Prepare Go, Node.js, Bash, Git, Bubblewrap, prlimit, jq, Docker with Compose, kind and a Python environment with pytest, jsonschema and testcontainers for PostgreSQL and Redis. Follow the versions and system prerequisites in `.github/workflows/test.yml`. Preload the container images and dependencies approved by your organization. This run uses local services, builds images and creates a disposable cluster. It replays recorded answers without calling a model.

Start with a clean copy and no provider credentials. The first command replaces the local receipt only after the checks pass. Keep source files unchanged during the run.

```bash
python3 tests/ci/verify_aipdlc.py
bash scripts/check-aipdlc-evidence.sh
for check in scripts/check-w9-*.sh; do bash "$check" || exit 1; done
(cd core && go build -o bin/aipdlc ./cmd/aipdlc)
python3 -I tests/ci/panel.py
```

The receipt binds the checked inputs and observations to their digests. It does not establish who ran the tests. Check CI against the exact commit separately. For a trial with no build or cluster, use the [portable kit](../guides/corporate-pilot.en.md).
