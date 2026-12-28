# Security boundaries and audit

## Before trying a change

Use the [offline pilot](../guides/corporate-pilot.en.md) with a disposable repository and an approved worker. Review the project checks before executing them. Limit access to the checkout, traces and registry. Keep credentials outside the project and deny provider access until the owner approves data, routing, budget and scope.

## Inspect a sample

The scanner reads standard input. Try this synthetic example from the repository root.

```bash
printf '%s\n' 'test@example.org' | python3 -I scripts/pii-guard.py
```

Expect exit code `1` and a JSON result containing `pii_found` and `redacted`. A clean sample returns `0`. Patterns can miss sensitive content and flag harmless text. Inspect output privately. Check each integration separately to establish whether it invokes this scanner.

## Decide what to retain

Keep receipts for the requirement, run, checks, decision, deployment and rollback together. Keep the recovery directory for [context](../guides/aipdlc-context.en.md) private. [Team synchronization](../guides/aipdlc-team.en.md) shares registry rows, which can include project details. Review them before publishing a snapshot. Agree on access, retention, backups and removal with the responsible team.

Use `bash dev.sh aipdlc readiness --profile production --require` for the recorded evidence gaps. A successful isolated trial cannot certify company controls.
