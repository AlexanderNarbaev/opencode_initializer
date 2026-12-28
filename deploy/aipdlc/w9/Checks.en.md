# Additional W10 checks

[Start](START.en.md) · [Русский](Checks.ru.md) · [Evidence](evidence.json)

Run each block from the directory containing this file. Use a verified copy on Linux x86-64 under a standard account. You need the [pilot prerequisites](aipdlc-pilot/README.en.md), space in /tmp and permission to execute temporary files. The examples use synthetic tasks and local workers. No company data, keys or paid calls are needed. Temporary directories are removed on exit.

## Handoff, context and integration

```bash
(
  set -eu
  sha256sum -c CONTENTS.sha256 --quiet
  unset AIPDLC_EXECUTION_POLICY AIPDLC_GITHUB_REPOSITORY AIPDLC_CONTEXT_PLAN PYTHONPATH PYTHONOPTIMIZE
  kit="$PWD/aipdlc-pilot"
  bash checks/handoff.sh
  cd checks
  bash tests/ci/context.sh "$kit/aipdlc"
  bash tests/ci/interop.sh "$kit/aipdlc"
  python3 -I -B tests/ci/interop_exports.py "$kit/aipdlc"
  python3 -I -B tests/ci/learning.py "$kit/aipdlc"
)
```

| Check | Expected outcome |
|---|---|
| Worker capabilities | The task requires `verify`. The core selects `qualified`. Forcing `basic` produces an expected refusal. The result passes its checks and waits for a person. |
| Context | Full and compact input produce identical files and check results. Token counts are estimates. The `k8s offline fixture` line exercises the pod code path without starting a cluster. |
| Integration | The sample tracker cannot assign an owner or execute commands. A separate MCP client compares tasks and the plan with the CLI. Disabling integration preserves history. |

## Deployment and recovery

Run only on an approved dedicated host with local Docker, /var/run/docker.sock, jq and Python with jsonschema 4.19+. Verify `alpine:3` and `postgres:16-alpine` beforehand. Never point these checks at a live database or remote Docker. The containers have no network access. HTTP is checked inside the container. Decisions in this scenario apply only to fixtures.

```bash
(
  set -eu
  sha256sum -c CONTENTS.sha256 --quiet
  unset AIPDLC_EXECUTION_POLICY AIPDLC_GITHUB_REPOSITORY AIPDLC_CONTEXT_PLAN PYTHONPATH PYTHONOPTIMIZE
  kit="$PWD/aipdlc-pilot"
  cd checks
  bash tests/ci/release.sh "$kit/aipdlc"
  bash "$kit/tests/ci/team.sh" "$kit/aipdlc"
)
```

Expect a verified rollback after sustained degradation. In the PostgreSQL exercise a single publication wins a concurrent revision conflict, a reader cannot write, and writers can continue the restored history.

These exercises cannot establish external placement. For a separate C1 decision, see [site decisions](aipdlc-pilot/README.en.md). The handoff example in `checks/handoff.sh` was prepared for this kit. The other scripts under `checks/tests/ci` come unchanged from the revision identified in the report.
