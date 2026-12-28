# Troubleshooting

## Can I try AIPDLC without installing the workstation stack?

Yes. The [portable pilot](../guides/corporate-pilot.en.md) contains a deterministic worker. It requires no account or model call. Keep it separate from your work repositories.

## What changes after a failed installation?

Completed steps may have installed packages and services. Inspect `~/.cache/opencode-setup/` and repeat the original command after fixing the cause. Before removing components run `bash dev.sh uninstall preview`. Preserve project data and ignored settings separately.

## Why did the sandbox refuse to start?

Check Linux user namespaces, Bubblewrap, `prlimit` and the local security profile. Use `python3 -I pilot.py check` inside the kit. Ask the platform owner for an approved worker host if the host policy forbids unprivileged namespaces.

## Why is the result still awaiting approval?

Tests verify the declared criteria. A person must still inspect the result and record a decision. Altered evidence, a missing private trace or changed output can invalidate the review. See [context recovery](../guides/aipdlc-context.en.md).

## Does a passing pilot authorize production?

No. Check the production profile and read every missing observation. The organization still owns security review, access controls, load testing, operational monitoring and rollback.

```bash
bash dev.sh aipdlc readiness --profile production --require
```
