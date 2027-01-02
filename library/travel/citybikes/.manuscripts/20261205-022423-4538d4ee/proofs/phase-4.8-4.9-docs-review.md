# Phase 4.8 / 4.9 docs review (subagent, read-only)

Part A (SKILL semantic): PASS with 3 description warnings (summary "one-line"/"utilization", nearest "right network", history empty until snapshots). Fixed in research.json novel_features/novel_features_built and propagated.

Part B errors (all fixed):
- Command Reference omitted `stations` and duplicated `networks`: rewritten in README and SKILL.
- CITYBIKES_NO_LOCAL_DATA=1 claim vs snapshot writes: recordStationSnapshots now skips when local data is disabled.
- Manual MCP install installed only citybikes-pp-mcp: README/SKILL now install both binaries and mention CITYBIKES_CLI_PATH.

Warnings fixed: `list` command hint, per-credential db wording, credentials kept, team alias, sports learning-loop examples, deliver sinks (added spacefast), SKILL placeholder examples, AGENTS credential section.
Warnings left: AGENTS.md generic `devcli <command> --help` template lines (generator template text).
