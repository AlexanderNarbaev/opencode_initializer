# Onboard a team

Separate workstation setup from the decision to share project history. A developer can try the [private pilot](corporate-pilot.en.md) without installing the full stack. Connect the [PostgreSQL registry](aipdlc-team.en.md) when colleagues need to review the same work.

## Agree on a baseline

| Owner | Decision | Evidence |
|---|---|---|
| Platform team | Reviewed revision, Linux distribution and package mirrors | Record the revision, inspect the dry run and repeat after interruption |
| Project owner | What can be read, changed and shared | Exercise rejection and verify a clean rollback |
| Reviewer | A test with a known failure and success | Inspect evidence and make an explicit decision |
| Developer | Task, environment and feedback | Record time, rework and missing context |

## Reproduce one workstation

Follow [first run](../getting-started/index.en.md) on a disposable development machine. Keep local credentials out of Git. Share the revision and reviewed configuration templates with the next developer. Compare the following outputs after removing internal identifiers.

```bash
git rev-parse HEAD
bash setup.sh --health
bash dev.sh list
bash dev.sh aipdlc status --json
```

For CI use the project's own checks. The workstation installer may change system state. Keep it out of a shared runner unless it is explicitly provisioned for installation tests. Use the [integration guide](integrations.en.md) for external task sources.
