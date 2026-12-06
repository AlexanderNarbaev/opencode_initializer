# Inventory and verification

OpenCode Initializer bootstraps development environments for engineers and platform teams. The shell entry point selects a setup mode and draws on shell libraries, configuration templates, and provider catalogues. The deployment profiles are personal, corporate, airgapped, and hybrid. See `src/lib/33-services.sh` for profile handling.

At revision `79dd020e6d32dc8e8db83acc8bfc1379c06e2519`, these checks count different things.

| Surface | Count | Scope |
| --- | ---: | --- |
| Tracked shell files directly under `src/lib` | 97 | Files, including helpers |
| MCP entries in root `opencode.json` | 17 | Configured entries, including entries that can be disabled |
| Plugin entries in root `opencode.json` | 7 | Declared list entries |
| LSP entries in root `opencode.json` | 10 | Declared configuration |
| Entries in `src/data/providers.json` | 22 | Provider catalogue |

```bash
git ls-files src/lib | awk '/^src\/lib\/[^/]+\.sh$/ {n++} END {print n+0}'
jq '{mcp: (.mcp | length), plugins: (.plugin | length), lsp: (.lsp | length)}' opencode.json
jq '.providers | length' src/data/providers.json
bash scripts/check-doc-counts.sh
bash -n setup.sh
```

The platform manifest has separately declared catalogue totals. It needs reconciliation against the tracked tree and profile transformations before it can drive headline counts. The earlier quarantine total has no tracked source of truth established here. Configured entries are not a compatibility or end-to-end test result.

See [LICENSE](../LICENSE) for MIT terms and `.gitmodules` for upstream project boundaries. Use the release and CI evidence for the revision under review. Full installation, air-gapped operation, and production adoption need environment-specific evidence. The next documentation milestone is an executable profile-by-profile inventory. Confirm individual contribution and AI-assisted attribution against reviewed change history before making personal implementation claims.
