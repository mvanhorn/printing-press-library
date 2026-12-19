# Phase 14/15 SKILL + README review: lemmy-pp-cli

Review path: one general-purpose subagent (SKILL semantic review + README/SKILL/AGENTS correctness audit), live checks against lemmy.world.

Fixed:
- error: missing post exited 5 (Lemmy returns HTTP 400 couldnt_find_post). helpers.go classifyAPIErrorOnly now maps HTTP 400 + couldnt_find to exit 3; verified posts get 999999999 -> 3, communities get --name nonexistent -> 3.
- error: README troubleshoot named non-existent "federation instances"; source fixed in research.json.
- warnings fixed in research.json and synced to README, SKILL, root.go, which.go, tools.go, manifests: users activity "top items per community" -> "top-scored items overall"; posts crossposts no longer claims "every post"; headline "Every public read" -> "The common public reads"; recipe "18 KB" -> "~20 KB"; generic "Run the list command" hint now names real list commands.

Template-shape retro candidates (not patched; generator boilerplate):
- SKILL.md/AGENTS.md literal placeholders in executable examples (`which "<capability ...>"`, `devcli <command>`).
- SKILL.md "Filterable / --select" bullet example lacks --select.
- SKILL.md says "Three sinks" for --deliver; spacefast:<name> is a fourth.
- AGENTS.md "may mutate remote state" and README "per credential"/"credentials are kept" wording in a read-only no-auth CLI.
