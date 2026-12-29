# Phase 4.95 local code review (flow-pp-cli)

**Autofix summary.** 18 round-1 findings (security S1-S10 and correctness C1-C18, no critical, 1 high) were autofixed in place. Round 2 then found 2 medium and 6 low issues, and round 3 found 2 medium and 2 low; these were refinements of the earlier fixes and were all autofixed in place. Each fix has a content-asserting test (internal/flowrpc/transport_fix_test.go, internal/cli/flow_fix_test.go, internal/cli/flow_fix2_test.go and others). The tree is not a git repo, so there are no commit hashes.

The ambiguous-write synthetic status was moved from 409 to 502 by hand: the generated `classifyAPIError` turns HTTP 409 into a successful no-op under the persistent `--idempotent` flag.

## Template-shape retro candidates

- **internal/cli/which.go** (low). The generated file is not gofmt-clean: comment alignment on three `// pp:which-promoted` lines. It comes from the which.go template. Filed, not fixed, because the file is generated (DO NOT EDIT).
- **internal/cli/helpers.go:1260** (medium, generator design). `classifyAPIError` maps any "HTTP 409" to a successful "already exists (no-op)" when `--idempotent` is set, whatever the endpoint or the meaning of the 409. A transport that reports "outcome unknown" or a real conflict as 409 would then be read as success. This CLI works around it (ambiguous writes are reported as 502). It comes from the helpers.go template. Filed because the fix belongs in the generator: only map 409 for endpoints that declare idempotent create semantics.
- **internal/cli/helpers.go:1384** (low). `retainCLIQueryParams` is dead code for this CLI, flagged by the dogfood dead-function check. It comes from the helpers.go template.
- **internal/cli/models_list.go:22** (low). The generated Example selected `key,display_name,retires_at`, which are not fields of the response type. Fixed by a recorded patch (`.printing-press-patches/flow-models-list-example-fields.json`). The template is the endpoint Example emitter; examples should come from the response schema's fields.
- **set-token / pm_* commands** (low). The generated auth set-token help reads as JWT boilerplate, and the generic pm_* load/orphans/stale commands come from the default scaffold. Both were flagged in Phase 15 and left as generated.

## Out-of-scope retro candidates

None in internal/cliutil/ or internal/mcp/cobratree/.

## Surface-to-user findings

None.

**Convergence outcome.** Round 3 (the cap) found 2 medium and 2 low refinements; they were autofixed and verified by tests and gates. No findings remain open.

**Review path chosen.** Direct subagent dispatch with general-purpose agents: round 1 correctness and security reviewers, rounds 2-3 combined verification reviewer, and a single fix agent resumed across rounds.
