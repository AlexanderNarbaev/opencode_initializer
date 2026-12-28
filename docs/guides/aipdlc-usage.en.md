# Working with AIPDLC

## Run the offline example

From the initializer checkout, use Bash on Linux with Go, Git, Python, a merged
`/usr`, `prlimit` and Bubblewrap supporting `--disable-userns`. Unprivileged
user namespaces must work. Run the example in a fresh shell. It creates a
temporary Git repository and a deterministic worker outside it. No provider
or external forge is involved.

```bash
set -eu
cli="$PWD/dev.sh"
scratch="$(mktemp -d)"
export AIPDLC_ROOT="$scratch/project" AIPDLC_HARNESS="$scratch/worker"
unset AIPDLC_EXECUTION_POLICY
mkdir -p "$AIPDLC_ROOT/knowledge" "$AIPDLC_ROOT/scripts"
cp -R contracts "$AIPDLC_ROOT/"
(
  cd "$AIPDLC_ROOT"
  git init -qb main
  git config user.name "Local example"
  git config user.email "example@example.invalid"
  printf 'knowledge/\n' > .gitignore
  printf '%s\n' '#!/bin/bash' 'test "$(cat result.txt)" = answer && echo verified' > scripts/check.sh
  chmod +x scripts/check.sh
  git add .
  git commit -qm seed
)
printf '%s\n' '#!/bin/bash' 'echo answer > result.txt' > "$AIPDLC_HARNESS"
chmod 700 "$AIPDLC_HARNESS"
aipdlc_demo() { bash "$cli" aipdlc "$@"; }
aipdlc_demo requirement add Report --by owner --criterion "Correct answer" --check scripts/check.sh --expected verified
aipdlc_demo task add Report --id T-DEMO --requirement REQ-001 --artifacts result.txt
aipdlc_demo plan
aipdlc_demo cycle --task T-DEMO
cat "$AIPDLC_ROOT/result.txt" "$AIPDLC_ROOT/knowledge/verdicts.jsonl"
```

Inspect the result before recording a decision. Only a human reviewer runs
the following commands. The example prepares a local branch and commit.

```bash
aipdlc_demo approve --task T-DEMO --by reviewer
aipdlc_demo pr --task T-DEMO --open=false
```

To request a retry, use `aipdlc_demo approve --task T-DEMO --by reviewer --refuse --reason retry`
before approval. Preserve the evidence. A later attempt has its own ID.
Changes that pass checks are delivered to the working tree before human
review. Review is required for completion and PR preparation.

## Owner policy and measured selection

Without an owner policy the executor runs offline. Supply a self-contained
worker with `AIPDLC_HARNESS`. The default command is `dsh`. The sandbox has
an allowlist of tools including Bash and Python. A program needing a separate
Node runtime or user configuration needs an adapted worker. The workspace
uses bounded temporary storage. CPU, address space and file limits apply
to processes. These limits do not provide aggregate cgroup accounting.

Set `AIPDLC_EXECUTION_POLICY` to an absolute file outside the project,
owned by the operator and protected with mode 0600. Adapt these example paths
and limits. The harness files must also be external and executable.

```json
{
  "project": "/srv/repo",
  "default": "local",
  "risk_bound": 50,
  "min_samples": 3,
  "noise": 0.05,
  "compare": true,
  "comparison_budget_usd": 0,
  "ways": [
    {"id":"local","harness":"/opt/team/local","risk":10,"network":false,"max_cost_usd":0},
    {"id":"candidate","harness":"/opt/team/candidate","risk":15,"network":false,"max_cost_usd":0}
  ]
}
```

Use `bash dev.sh aipdlc choose --task T-DEMO` to inspect the decision.
The owner can select an allowed candidate with `cycle --way candidate --task T-DEMO`.
Labelled work is compared within the same labels and environment. Unlabelled
work uses the same task ID. Changed route definitions exclude older observations.
The default remains in place with insufficient data or a difference inside
the noise threshold. Extra checks share the initial snapshot. They cannot
deliver files or approve a task.

A network route additionally needs `network: true`, a `route`, a matching
`model`, a positive `max_cost_usd`, an external `broker` executable and
`cycle --network --timeout 600`. The session limit is fifteen minutes.
The broker reads one JSON line containing `version`, `run_id`, `nonce`,
`route`, `model`, `max_cost_usd`, `expires_at` and `socket`. It opens the
Unix socket and echoes those fields with `scoped: true`. The broker keeps
the temporary credential and enforces expiry and spend. The worker gets
`AIPDLC_PROVIDER_SOCKET` with no direct network access. A comparison reserves
its upper bound in the policy's adjacent `.reservations.jsonl` ledger before
launch. Reservations survive failures. The budget covers extra comparisons.
It is separate from the cost ceiling for the primary run.

Rebuild the project receipt on a host with Docker and kind.

```bash
python3 tests/ci/verify_aipdlc.py
```

`bash scripts/check-aipdlc-evidence.sh` checks its
recorded commands, outcomes and source digests offline. The receipt relies on
the host that produced it. It carries no external signature. Cloud and
corporate profiles run locally. Only kind exercises a live cluster.

## Operating checklist

1. Agree on a requirement, expected output and failing example before dispatch. Work from a clean copy. Use `plan --explain` to inspect priority and dependencies.
2. Use `cycle --task ID --dry-run` to inspect the decision. During execution use `running`. To stop an attempt, use `cancel --task ID`. Keep its verdict and evidence.
3. Read the diff and verification results before approval. Look for missing checks and changes outside the agreed scope. Human approval and a passing check answer different questions.
4. For a release, use the [deployment trial](aipdlc-release.en.md). Check the running digest, test recovery, and confirm only a reproducible incident.
5. Record the cause and propose a lesson. A person must approve it before the next cycle uses it. Reject incorrect proposals with a reason.

The following commands list available arguments. Run them from the project root in a clean shell.

```bash
bash dev.sh aipdlc task --help
bash dev.sh aipdlc incident --help
bash dev.sh aipdlc lesson --help
bash dev.sh aipdlc sync --help
```

## Further reading

[Corporate trial](corporate-pilot.en.md) · [Capabilities and outcomes](ai-evaluation.en.md) · [Context and recovery](aipdlc-context.en.md) · [Team registry](aipdlc-team.en.md) · [MCP and sources](integrations.en.md)

Earlier extended examples are available in the [historical guide](https://github.com/AlexanderNarbaev/opencode_initializer/blob/524909ca809809b3bbdd4bd6d944d98e5f6271b2/docs/guides/aipdlc-usage.en.md). Use the current CLI help for flags.
