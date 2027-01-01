# Phase 4.95 local code review: languagetool-pp-cli

Review path: direct subagent dispatch (one agent covering correctness, security, maintainability and reliability) over internal/lt/*.go and the hand-written internal/cli LanguageTool commands. A separate Phase 4.9 docs audit agent ran in parallel.

Autofix summary: 14 findings autofixed in place in round 1 (the working tree is not a git repo yet; see the PR diff). They cover:
- A paced-batch deadline (ltBoundCtx).
- git `--base` option-injection guard plus `--end-of-options`.
- Robust diff path parsing: quotePath, tab and prefix handling, --no-renames.
- The word list applied in `changed`.
- An explicit config load error instead of a silent public-API fallback.
- TLS and static headers shared with the generated client.
- A typed exit 10 for local DB errors.
- `--data` offset fixes, and --data rejected outside check.
- SARIF columnKind.
- Staged content read from the index.
- The per-file words ratio.
- stats/report error typing.
- 5xx and transport retries.
- Rune-safe truncation.

Template-shape retro candidates:
- internal/cli/helpers.go boundCtx: wraps a whole command in a single --timeout. For hand-written paced multi-request loops this kills batches longer than one timeout. Worked around with ltBoundCtx; the generator should offer a paced-batch variant.
- internal/cli/helpers.go ExitCode: untyped errors default to exit 1, which collides with the "findings" code convention used by lint-style CLIs.
- internal/cli/which.go: emitted with trailing-comment alignment that gofmt rewrites, so the file is non-gofmt after every shipcheck/dogfood sync.

Out-of-scope retro candidates: none.
Surface-to-user findings: none.
Convergence: findings cleared at round 1. Post-fix tests, vet and live smoke all passed; the live probe is blocked only by the upstream 503 outage.
