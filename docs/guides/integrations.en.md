# AIPDLC integrations

## Check a project

Run these commands from a working copy. Keep an independent copy of its history for the trial. The default source is the local task registry. A legacy standalone tree without either registry uses the built-in policy and reports that it has no source configuration.

```bash
bash dev.sh aipdlc extension check
bash dev.sh aipdlc extension list
bash dev.sh aipdlc source --json
```

The core checks `src/data/aipdlc-extensions.json` against its built-in policy. Each adapter declares its version, compatible core, capability, permissions, failure handling, idempotency and audit record. Unknown fields, missing adapters, incompatible versions and extra permissions block use. The inventory describes supported boundaries. Listing an adapter grants no credentials and opens no connection. The project’s network policy and isolation settings still apply.

## Connect a tracker

On a disposable copy, put a JSON array of proposals in `knowledge/inbox.json`. Each entry needs a stable string `id` and a one-line `title`. For example, use `[{"id":"ticket-7","title":"Check the export"}]`. Then enable the file adapter.

```bash
bash dev.sh aipdlc extension migrate
bash dev.sh aipdlc source --pull
```

For public GitHub Issues, explicitly choose the repository and authorize that same name in the invoking process. The adapter makes an anonymous HTTPS GET to the public API. It rejects redirects and excludes pull requests. These commands switch the active tracker and then restore local-only mode.

```bash
bash dev.sh aipdlc extension migrate --github AlexanderNarbaev/opencode_initializer
AIPDLC_GITHUB_REPOSITORY=AlexanderNarbaev/opencode_initializer bash dev.sh aipdlc source --pull
bash dev.sh aipdlc extension offline
```

Migration changes only `src/data/task-sources.json`. For a legacy registry, retain a backup and install the current data files before migrating. Repository-supplied commands and arbitrary URLs are unsupported. The GitHub repository name remains in the disabled configuration. Imported proposals and previous decisions remain in the project.

Each real `cycle` or `run` pulls enabled sources before dispatch. A dry run skips imports. Supply the same environment authorization on every GitHub turn. A missing inbox, denied network access, malformed response or incomplete page aborts the batch and stops dispatch. Check stderr for source counts and failures. The limits are 100 records, 2 MiB and a 12-second HTTP timeout. Resolve the failure or use `extension offline`.

An inbox ID is scoped to its source. A GitHub issue is identified by repository and number. Repeat imports preserve local edits. Imported proposals need an approved requirement before execution. Remote commands, checks, issue bodies, owners and permissions never become execution inputs.

## Import a local export

Use a trusted Git working copy with the project registries. On a disposable copy, bind the checkout to the tracker key and grant the invoking process access to one export format. The command reads local files without contacting any service. It leaves automatic source pulls unchanged.

The exporting team supplies a detached manifest and communicates its SHA-256 through an independent trusted channel. Put that digest in `TRUSTED_SHA256`. A digest packaged alongside an untrusted export cannot establish who supplied it. Here is the manifest shape for a Jira batch.

```json
{
  "version": "1.0.0",
  "kind": "jira",
  "project": "OPS",
  "revision": "<full Git commit ID>",
  "event": "batch-42",
  "exported_at": "<RFC3339 timestamp with zone>",
  "sha256": "<lowercase SHA-256 of the input file>"
}
```

```bash
git config --local aipdlc.project OPS
AIPDLC_INTEROP_ALLOW=OPS:jira bash dev.sh aipdlc interop jira \
  --manifest export.json --sha256 "$TRUSTED_SHA256" --input issues.json
```

This previews the result as JSON. Review the sanitized input, then repeat with `--apply` to record the receipt in `knowledge/imports.jsonl` and add any new proposals to `knowledge/tasks.jsonl` in one transaction. Keep the receipts with the local project. Team sync excludes them. The project’s `specify` policy applies to all formats. JUnit also checks `test`, and Prometheus checks `research`. The policy labels are `interop` and the chosen format. A refusal or a request for approval stops the import.

Use the same format in the manifest, command and grant. For example, use `AIPDLC_INTEROP_ALLOW=OPS:junit` with `interop junit`. Supply a regular UTF-8 input file up to 2 MiB and a manifest up to 64 KiB. The project key must match `[A-Z][A-Z0-9]{1,31}`. Use a stable event ID matching `[A-Za-z0-9][A-Za-z0-9._-]{0,47}`. Each event belongs to its project and format. A retry of the same current event preserves local edits. Reusing its ID for another manifest fails. The export must be at most 24 hours old, within the current Git revision and no older than the last recorded export for the same subject. The commit ID identifies HEAD. It does not attest uncommitted changes or authenticate a CI worker.

| Format | Expected input | Result |
|---|---|---|
| `jira` | A complete search page with `issues[].key` and `fields.summary`. Any `fields.project.key` must match the project. | A proposal such as `T-TS-WORK-jira-OPS-41`. |
| `youtrack` | An array with `idReadable` and `summary`. Any `project.shortName` must match. | A separate proposal such as `T-TS-WORK-youtrack-OPS-41`. |
| `junit` | Add `task_ref` for an existing task to the manifest. Supply XML with `testsuite` or `testsuites` and named `testcase` elements. | The core recounts cases and checks declared totals. A failure or error gives `fail`. Skips without failures give `incomplete`. An empty report, DTD or unsupported outcome is refused. |
| `prometheus` | Add `release_ref` and `release_digest` from the approved release’s `id` and `attestation.subject_digest`. Supply an instant query response with a single series. | The core checks the latest release record, its approval, the artifact bytes and the enabled rule in `src/data/alarms.json`. Pilot releases require the live probe. |

Keep each tracker batch within 100 issues. Only the key and one-line summary become task inputs. Remove private data from summaries before export. An issue body, external owner, remote status or command cannot authorize work.

For Prometheus, use a successful `vector` response without warnings. The metric needs `__name__` matching the rule signal, `project`, `revision`, `release` and `unit`. Use `percent` for availability, error rate and saturation, or `milliseconds` for latency. The `value` pair contains Unix seconds and a numeric string. The sample must be at most five minutes old, between release and export. A second event cannot claim the same measurement.

A valid `fail`, `incomplete` or `degraded` result exits with code 3. With `--apply` it also proposes an investigation. Other valid results exit with code 0. Invalid input or denied access exits with code 1. Proposals appear in `plan` and need an approved requirement before `cycle`. An import never creates a verdict, approval, deployment or confirmed incident. Review the original evidence at its source.

## Check interoperability

Run `aipdlc mcp-server` under a trusted local client with access to this project. It answers read-only JSON-RPC requests over stdio. A client can read project data, so keep its output private. The offline test launches an independent Python client and compares the tasks and plan with the CLI. Run the optional public test separately.

```bash
work="$(mktemp -d)"
(cd core && go build -o "$work/aipdlc" ./cmd/aipdlc)
bash tests/ci/interop.sh "$work/aipdlc"
python3 -I -B tests/ci/interop_exports.py "$work/aipdlc"
bash tests/ci/public-tracker.sh "$work/aipdlc" BurntSushi/toml
```

The public trial checks read-only import and preservation of history in a temporary copy. It does not exercise private tracker credentials or publication. Team synchronization through PostgreSQL remains a separate explicit operation.
