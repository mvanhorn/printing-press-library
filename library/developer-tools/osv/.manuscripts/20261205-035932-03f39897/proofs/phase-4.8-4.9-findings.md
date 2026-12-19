# Phase 4.8 / 4.9 findings (all fixed)
- SKILL: scan missing from command reference -> added with recipe; exit code 1 (gate) added to SKILL and README exit tables.
- README/SKILL: bare `query` examples returned HTTP 400 -> now include --package-name/--package-ecosystem/--version; --select example moved to `vulns <id>`.
- README/SKILL: removed nonexistent `sync` and `list` mentions; replaced "Manage <resource>" headings; --deliver sink list includes spacefast; profile example uses gate.
- AGENTS.md: removed tenant platform-credential section (no-auth CLI).
