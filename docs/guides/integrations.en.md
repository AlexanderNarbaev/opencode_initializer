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

## Check interoperability

Run `aipdlc mcp-server` under a trusted local client with access to this project. It answers read-only JSON-RPC requests over stdio. A client can read project data, so keep its output private. The offline test launches an independent Python client and compares the tasks and plan with the CLI. Run the optional public test separately.

```bash
work="$(mktemp -d)"
(cd core && go build -o "$work/aipdlc" ./cmd/aipdlc)
bash tests/ci/interop.sh "$work/aipdlc"
bash tests/ci/public-tracker.sh "$work/aipdlc" BurntSushi/toml
```

The public trial checks read-only import and preservation of history in a temporary copy. It does not exercise private tracker credentials or publication. Team synchronization through PostgreSQL remains a separate explicit operation.
