# Phase 4.95 local code review: deps-dev-pp-cli

Review path: direct subagent dispatch (combined correctness, security and reliability reviewer persona) over the hand-written internal/cli files.

Autofix summary: 7 findings plus 1 JSON-shape note autofixed in place in round 1 (audit --fail-on and licenses --deny now exit 5 when lookups failed, SPDX expression matching for --deny, release outranks its pre-releases in compareVersions, compare fails on partial advisory data and checks graph errors, cached nodes carry checked:false when unverified and affected reports them, scorecard --below ignores inconclusive checks, vet sanitizes remote text on stderr, null list fields default to []). Unit tests added for licenseDenied and pre-release ordering.

Template-shape retro candidates:
- internal/cli/helpers.go:543 (low): generic 404 hint says "Run the 'list' command" on a CLI with no list command. Comes from the generator's not-found helper template; not patched here.
- AGENTS.md "Platform Credential References" section (low): tenant credential boilerplate emitted for a keyless API.

Out-of-scope retro candidates: none.

Convergence outcome: findings cleared at round 1 (go vet clean, go test ./internal/cli pass, fixes verified live).

Post-fix /simplify: skipped under the lane time box; the fixes are small, local edits.
