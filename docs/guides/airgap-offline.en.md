# Prepare an offline installation

For the smaller engineering trial use the [portable kit](corporate-pilot.en.md). To install workstation tools, create a bundle on an approved connected machine matching the target architecture. Use a reviewed clean checkout. Check the bundle contents before transfer.

```bash
export BUNDLE_DIR="$HOME/.cache/opencode-setup/offline-bundle"
mkdir -p "$BUNDLE_DIR"
bash dev.sh bundle create
bash dev.sh bundle list
bash dev.sh bundle verify
```

Transfer the verified `opencode-offline-*.tar.gz` to the same directory on the target together with the matching installer revision. Check the archive checksum through a trusted channel. Keep one approved archive in that directory. The installer selects the most recent matching archive.

```bash
export BUNDLE_DIR="$HOME/.cache/opencode-setup/offline-bundle"
bash dev.sh bundle verify
bash setup.sh --airgap
bash dev.sh isolated status
```

Stop if verification fails. The bundle cannot supply arbitrary system dependencies, model weights or an internal package mirror. Enforce egress controls at the network boundary and test recovery on a representative host before rollout.
