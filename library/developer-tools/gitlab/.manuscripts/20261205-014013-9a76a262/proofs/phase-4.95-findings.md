# Phase 4.95 local code review: gitlab-pp-cli

Review path chosen: direct subagent dispatch (correctness, security, reliability, maintainability lenses in one reviewer) over hand-written internal/cli files.

Autofix summary: 12 findings autofixed in-place in 1 round (no VCS in working dir; diffs land in the publish commit): short --sha resolution, fixed-in "unknown" status when every tag lookup fails, tags_truncated flag, release pagination (5 pages) with truncation note, from-commit fallback, version-range filter documented, pre-release ordering in compareVersionish, MR digest truncation and too-large flags, pulse failed-lookup ordering and "100+" table cell, --ref/--sha exclusivity, approximate median labeled, --max-releases/--inspect-failed validation.

Template-shape retro candidates: none in code.

Out-of-scope retro candidates: none.

Surface-to-user findings: 1 left as-is with rationale. upstream check is annotated mcp:read-only while writing its own local upstream_seen table; that is CLI-local state only (no remote mutation), and --no-save / --since avoid it. Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

Convergence outcome: findings cleared at round 1 (go build, go vet, go test -race passed; live re-checks of affected commands passed).

Post-fix /simplify: skipped to stay within the lane time box; the edits are small, localized guards.
