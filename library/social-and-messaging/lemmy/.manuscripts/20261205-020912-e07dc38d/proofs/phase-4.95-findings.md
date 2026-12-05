# Phase 4.95 local code review: lemmy-pp-cli

Review path: direct subagent dispatch (one general-purpose reviewer covering correctness, security, maintainability) over the hand-written files plus the couldnt_find classifier case.

Autofix summary: 8 findings (2 error, 1 warning, 5 nit) autofixed in place in round 1 (thread --focus depth/duplicate focus comment, http/https-only instance hosts, rune-safe firstN, hook parity in clientForInstance, modlog --top validation, blocked-by-software in human federation summary, typed exit codes for instance compare / federation summary). New unit tests: focus tree, scheme rejection. go vet clean, go test ./internal/cli passes.

Template-shape retro candidates: none.
Out-of-scope retro candidates: none.
Surface-to-user findings: none.
Convergence: findings cleared at round 1 (fixes verified live: thread 1 --focus 5 --max-depth 1, instance compare ftp://x exits 2).
Post-fix /simplify: skipped under the lane's 100-minute time box; fixes were small and localized.
