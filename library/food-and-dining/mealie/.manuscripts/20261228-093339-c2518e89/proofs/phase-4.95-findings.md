# Local code review

Review path: direct subagent dispatch (correctness, security reviewers in round 1; one reviewer for both in round 2).
Autofix summary: 22 findings autofixed in place across 2 rounds.
Convergence: round 2 findings (4) fixed and re-verified by build, tests and a live backup; no third review round was run.

## Out-of-scope / template-shape retro candidates
- internal/mcp/code_orch.go (low): `admin_backups.get` and `utils.download` are reachable through `mealie_read` without confirmation, including under MEALIE_MCP_READ_ONLY=1; output is capped at 60,000 bytes. Generator template; filed, not patched.
- internal/cli/auto_refresh.go (medium): command-path keys use resource names with underscores, not cobra's hyphenated names. Worked around in mealie_auto_refresh.go.
- Fully templated server URL ("{base_url}") is emitted as BasePath and doubles the host at runtime; all quality gates still pass.
- A literal default server URL suppresses <API>_BASE_URL from the MCPB manifest for per-instance apps. Worked around in internal/config/config.go.
- README/SKILL resource headings and auto-refresh path lists use underscore names.
