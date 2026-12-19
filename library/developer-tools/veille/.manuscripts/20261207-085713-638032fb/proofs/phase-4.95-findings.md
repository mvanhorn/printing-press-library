# Phase 4.95 local code review: veille-pp-cli

Run 20261207-085713-638032fb, 2026-12-07.

Review path: direct subagent dispatch (Agent tool), personas correctness and security+maintainability,
in-scope files internal/cli/{veille_core,veille_util,batch,clean,kyb,recheck,signup,spend,preflight,asn,wait,request}.go
and internal/store/extras.go. No reviewer read the keys file or called the Veille API.

Autofix summary: about 45 findings autofixed in place across 3 rounds (round 1: 2 high, 8 medium, ~15 low;
round 2: 1 high, 2 medium, 12 low; round 3: 4 low plus 2 minor notes). The working copy is not a git repo, so the
record is the tree itself and the patch file .printing-press-patches/veille-error-hints-and-flag-text.json for the
generated-file edits.

Template-shape retro candidates:
- internal/cli/intelligence_*.go, vat_*.go, promoted_stats.go (low): spec parameter descriptions keep Markdown code
  spans, and Cobra reads the first backticked word as the flag's value placeholder (`--is-async 202`, `--soft-fail error`).
  Patched in this CLI (backticks stripped); recorded as deferred_to_upstream in the patch file. The same template also
  truncated a long description mid-URL (intelligence domain --query).
- internal/cli/intelligence_domain.go, vat_iban.go (low): a stray `Aliases: []string{"list"}` on non-list commands.
  Removed here.
- internal/cli/root.go (low): persistent `--max-age` local-store freshness flag is declared but never read in a CLI
  without sync (dogfood "dead flag maxAge"); helpers.go `retainCLIQueryParams` is never called. Left in place
  (generated framework code).

Out-of-scope retro candidates: none.

Surface-to-user findings: none (no fix needed a scope or design tradeoff).

Convergence: round 3 correctness PASS; round 3 security/maintainability 4 low findings, all fixed after the round
(plus the two edge cases the correctness reviewer noted); 3-round cap reached with 0 outstanding.
