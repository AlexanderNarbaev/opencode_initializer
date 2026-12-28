# Isolated release trial

Use a test checkout, a local Docker socket at `/var/run/docker.sock` and a trusted cached `alpine:3` image. The pilot serves a small static file over HTTP on container loopback. It publishes no ports, mounts no checkout, runs without network access and never pulls an image. Each release needs a distinct name and a completed task with a passing attempt, explicit task approval and a declared regular file up to 4 MiB. Keep both files and their original checks available until deployment. Project rights in `src/data/rights.json` can refuse deployment.

The following example assumes that the tasks produced the named files. Replace the example task IDs and set `REVIEWER` to your name only when you are ready to approve. First approve the fallback, then the candidate. The fallback marker `empty` cannot be deployed on its own.

```bash
aipdlc release prepare --title baseline --version 1 --tasks T-baseline --artifacts A-baseline.html --rollback-method docker-pilot --rollback-ref empty
aipdlc release approve --id REL-baseline --by "$REVIEWER"
aipdlc release prepare --title next --version 2 --tasks T-next --artifacts A-next.html --rollback-method docker-pilot --rollback-ref REL-baseline
aipdlc release approve --id REL-next --by "$REVIEWER"
aipdlc release deploy --id REL-next --target docker-pilot --json
aipdlc release running --id REL-next --target docker-pilot --json
```

Save the full container ID from `deployment.id`. The pilot checks the fallback before switching to the candidate. The running check compares the HTTP response and container file with the approved SHA-256. Deployment records in `knowledge/deployments.jsonl` distinguish local runs from runs with `CI=true`. A changed build or an inaccessible container aborts the observation.

Run the probe repeatedly within the `max_gap` of the `pilot_http` rule in `src/data/alarms.json`. A sustained HTTP failure lasting at least `duration` produces a proposal in `knowledge/observations.jsonl`. Review the proposal before setting `PROPOSAL` and assigning `OWNER`. Confirmation measures again and creates the incident and dependent task together. Recovery or a missed interval invalidates the proposal.

```bash
aipdlc watch monitor --release REL-next --signal pilot_http --samples 3 --interval 1s --json
aipdlc watch confirm --proposal "$PROPOSAL" --by "$REVIEWER" --owner "$OWNER"
aipdlc plan
aipdlc release rollback --id REL-next --target docker-pilot --by "$REVIEWER"
aipdlc release running --id REL-baseline --target docker-pilot
```

When the trial ends, inspect the saved container ID and remove only that container with `docker --host unix:///var/run/docker.sock rm -f "$CONTAINER_ID"`. Its private files disappear. Docker changes and registry writes are separate operations. After interruption inspect the container and repeat the running check before relying on a registry entry.

For an automated demonstration run `bash tests/ci/release.sh /absolute/path/to/aipdlc` from the repository root with jq and Python jsonschema. The demonstration uses fixture reviewers in a disposable project. Human acceptance of the pilot remains a separate decision.
