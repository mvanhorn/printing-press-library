# Phase 15 README/SKILL/AGENTS audit (ban-adresse)
Errors fixed: README `--concurrency` (no such flag) -> `--chunk-size or --rate-limit`; config path corrected to ~/.config/ban-adresse-pp-cli/config.toml.
Warnings fixed: CRUD "not found / list" troubleshooting replaced; --idempotent/--stdin/offline-store bullets replaced by a read-only note; `sync --resources reverse` hint removed; exit code 1 (--strict) documented; French search-csv / reverse csv descriptions translated (CLI Short, MCP tool description, README, SKILL); README link now https://adresse.data.gouv.fr; deliver sink count reconciled (4, spacefast listed); "Manage X" headings replaced; `create` alias removed from read-only `reverse csv`.
Not changed: root `import` command text is generator-owned framework surface (no create endpoints exist, so it is inert).
AGENTS.md: PASS.
