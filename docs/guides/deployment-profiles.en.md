# Choose a workstation profile

Use `DEPLOYMENT_PROFILE` when previewing setup. This influences the initial permissions generated for OpenCode. Inspect the resulting configuration before giving an agent access to a repository.

```bash
DEPLOYMENT_PROFILE=corporate bash setup.sh --dry-run --full
```

Use `personal` for a personal workstation, `corporate` for a managed environment, `hybrid` for a mix of local and managed tools, and `airgapped` for an offline environment. The generator also recognizes `air-gap` and `airgap`. Unknown values fall back to `personal`.

A profile name alone cannot enforce network isolation. Follow the [offline procedure](airgap-offline.en.md). The [AIPDLC pilot](corporate-pilot.en.md) runs separately. Its readiness profiles (`demo`, `pilot`, `production`) specify which evidence must be present.
