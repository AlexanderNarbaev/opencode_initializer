# First run on Linux or WSL2

To evaluate the engineering workflow without installing tools and services, use the [corporate pilot](../guides/corporate-pilot.en.md). Continue here to prepare a workstation.

## Inspect the checkout

Use a standard user account, Git and Bash. In WSL2 keep projects in the Linux filesystem. Check disk space, approved package sources and any existing local settings. Back up private configuration separately.

```bash
git clone https://github.com/AlexanderNarbaev/opencode_initializer.git
cd opencode_initializer
git rev-parse HEAD
bash -n setup.sh
bash setup.sh --help
bash setup.sh --dry-run --full
```

Read the planned changes. Verify the revision against your approved source. The installer can modify system packages, shell configuration and services. Some operations require sudo. Never share passwords, tokens or private configuration in a report.

## Apply and verify

```bash
bash setup.sh --full
bash setup.sh --health
bash dev.sh list
```

Start a new terminal to pick up shell changes. If installation stopped, read the last failed step in `~/.cache/opencode-setup/`. Correct its prerequisite and repeat the same install command. Progress is stored in `progress`. Review a failure before resetting anything.

[Everyday commands](../user-guide/index.en.md) · [Offline bundle](../guides/airgap-offline.en.md) · [Troubleshooting](../faq/index.en.md)
