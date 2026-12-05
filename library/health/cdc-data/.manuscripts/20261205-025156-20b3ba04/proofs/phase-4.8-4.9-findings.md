# Phase 4.8 / 4.9 SKILL + README/AGENTS audit (subagent review, 11 live read-only commands)
Errors (fixed): README troubleshoot named a nonexistent `list` command (now points at `datasets --query` and `views`); SKILL anti-trigger named nonexistent `datasets search` (re-rendered from research.json).
Warnings fixed via research.json: quickstart doctor --dry-run comment, with-column sync requirement, values "first 8 columns" scope, nndss wording, anti-trigger on --domains scope.
Warnings left (generator template boilerplate, filed for retro): deliver sink count omits spacefast, exit code 1 undocumented, credential wording in no-auth README/AGENTS, placeholder literals in template bash blocks, "Filterable" bullet example lacks --select.
Clean: Unique Capabilities == novel_features_built (7), auth narrative accurate (keyless), read-only claims, anti-triggers present, display name "CDC Open Data", no marketing copy.
