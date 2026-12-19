# adsb-lol polish

Scorecard 86 -> 86, verify 100%, go vet 0, workflow-verify and verify-skill pass, PII clean.
Fixed after polish: thin MCP descriptions for military_list and network_stats (mcp-descriptions.json + mcp-sync); restored the narrative MCP server description that mcp-sync truncated to "adsb." (patch mcp-server-description-not-truncated). Live dogfood re-run after the change: 160/160 pass.
Skipped: 3 dead helpers and 49 gosec findings in generator-written files (retro); gosec G304 in keyless_pacer.go is a fixed filename under the CLI cache dir.
Note: dogfood --research-dir rewrites internal/cli/which.go without gofmt; gofmt -w applied after each run.
