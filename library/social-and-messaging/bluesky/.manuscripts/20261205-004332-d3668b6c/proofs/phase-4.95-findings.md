# Phase 4.95 local code review: bluesky-pp-cli

- Autofix summary: 11 findings (0 high, 4 medium, 7 low) autofixed in place in one round (working dir, pre-publish; no commits yet). Areas: graph diff added/removed tracking and snapshot overwrite, whole-command deadline on paging commands, author-only thread depth, empty-page-with-cursor completeness, cache bypass for stateful commands, fresh --peek note, activity stop condition on indexedAt, bsky.app host check on profile URLs, amplifiers warning text, rune-safe truncation.
- Template-shape retro candidates: generated which.go emits `// pp:which-promoted` comments that are not gofmt-aligned (gofmt -l flags it after sync).
- Out-of-scope retro candidates: none.
- Surface-to-user findings: none.
- Convergence outcome: findings cleared at round 1 (go vet, go test, and live re-checks of graph diff, activity, post flatten, fresh, normalizeActor pass).
- Review path chosen: direct subagent dispatch (general-purpose agent covering correctness, security, maintainability, reliability). /simplify skipped to stay inside the lane time box.
