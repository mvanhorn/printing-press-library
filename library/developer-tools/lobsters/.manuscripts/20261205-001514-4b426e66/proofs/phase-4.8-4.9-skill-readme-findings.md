# Phase 14 + 15: SKILL / README / AGENTS correctness review

Reviewer: independent sub-agent, verified each doc claim against `--help` and live read-only runs.
Result: 3 errors, 12 warnings. All errors fixed; warnings fixed except template-only items noted below.

Fixed (research.json, regenerated):
- thread --format markdown recipe now adds --human-friendly (piped output was JSON).
- unseen description: "optionally mark them seen with --mark".
- rising description: "since your last observation; the first run records the baseline".
- Troubleshooting split: trends needs sync; rising needs a second run.
- Group heading renamed "Local tracking over time"; trigger phrase "run lobsters-pp-cli".

Fixed (hand edits to generated docs / hand-written code):
- Removed nonexistent commands (stories search, tags get, tags search) from Freshness covered paths.
- SKILL deliver sinks: four sinks incl. spacefast.
- README "Read-only by default" -> "Read-only"; not-found troubleshooting points at tags list.
- trends --help anti-trigger no longer names a nonexistent analytics command.

Left as template-owned (generator retro):
- Command Reference omits required positionals (rendered from template).
- AGENTS.md generic mutation/dry-run and platform credential sections on a no-auth read-only CLI.
- README credential wording for data-<hash>.db on a no-auth CLI.
- auto_refresh.go freshness registry lists commands that do not exist.

Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
