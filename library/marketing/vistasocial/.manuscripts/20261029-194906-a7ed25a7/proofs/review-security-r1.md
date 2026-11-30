# Phase 17 — security review, round 1

Result: **4 merged finding groups; NOT PASS**. Read-only review; no application source/docs edited. All requests used synthetic credentials and loopback mock servers. No real credentials opened, no account requests, no confirmations, no publishing.

Review path: direct reviewer dispatch, security persona. Reviewed OAuth PKCE checklist and Phase 17 instructions. Scope: internal/cli, internal/vista, internal/snapshots, internal/ops, internal/client, internal/store, internal/mcp excluding cobratree, cmd. cliutil/cobratree inspected only to understand contracts; no findings assigned there.

## S1 — P1: generated typed writes execute without preview, including dogfood

Locations: `internal/cli/posts_delete.go:86`, `internal/cli/posts_save.go:667`; repeated generated endpoint shape. `internal/mcp/code_orch.go:1719` also reaches a mutating client call after boolean confirmation without an AnyHarness refusal.

Trigger: run `posts delete --publication-id synthetic-publication --config <mock-config> --json --no-learn` without any confirmation. In normal mode and with PRINTING_PRESS_DOGFOOD=1, a loopback server received one POST mutation each. In contrast, `api call` and `remote call` explicitly preview and refuse confirmed writes in harnesses. The common client only suppresses mutations under VERIFY without LIVE_HTTP; it does not supply this guarantee for DOGFOOD.

Evidence: `security-r1-scratch/cli_review_test.go`, `TestReviewGeneratedWriteDefault` via Go overlay, `-race`: both subtests failed, reporting one mutation with no confirmation. No actual Vista account contacted.

Fix: preserve full write capabilities behind explicit confirmation; add a common command/transport guard covering generated typed commands, REST and OAuth, and both harnesses. Do not patch 48 emitted copies. Template-shape retro candidate: endpoint command templates and code-orchestration generation; exact machine template path was not available in this worktree. Parent independently confirmed and is consolidating a preserved extension guard.

## S2 — P2: refresh transaction is not coordinated with logout or other processes

Locations: `internal/vista/auth.go:469-497`, `internal/vista/auth.go:151-160`.

Trigger A: a refresh reads an expired credential and waits on the mock token response; ClearCredentials completes successfully; the response arrives and SaveCredentials recreates the removed credential file. A completed logout therefore leaves a valid local session again.

Trigger B: two separate processes share the same expired rotating refresh token. The mutex is process-local. Both load the old token and make refresh requests; the mock provider accepts the first rotation and rejects the second with HTTP 400. One ordinary read fails, and providers with reuse detection can invalidate the token family.

Evidence: `security-r1-scratch/auth_review_test.go`, `TestReviewLogoutDuringRefresh` and `TestReviewCrossProcessRefresh`, using the test executable as two child processes and only mock HTTP. `go test -race -overlay ... ./internal/vista -run ^TestReview` failed with (A) restored credentials and (B) 2 refresh requests, 1 failed child. No Go race-detector warnings: this is persistent-state transaction concurrency.

Fix: a private per-config interprocess lock shared by refresh, final login save and logout; load/check/refresh/save under that lock. Ensure a session replacement or completed logout cannot be overwritten by stale work. Keep PKCE callback wait outside the lock. Add subprocess rotation and in-flight logout regression tests.

## S3 — P2: MCP SQL ignores OAuth mirror scope

Locations: `internal/cli/helpers.go:4283-4289`; `internal/mcp/tools.go:579` calls it. OAuth scope extension currently runs only through Cobra pre-run (`internal/cli/vista_scope.go`).

Trigger: with a normal default config containing only OAuth credentials and no REST key, vistaDefaultDBPath resolves `data-oauth-<session>.db`, but MCPStorePath reinitializes the generic API-key-only scope and returns `data.db`. Sync writes the scoped mirror; MCP sql opens an empty or pre-existing unscoped mirror. This can surface data from a previous session and breaks the advertised credential partition.

Evidence: `security-r1-scratch/cli_review_test.go`, `TestReviewOAuthMCPStoreScope` via Go overlay, `-race`: failed with `data.db` versus `data-oauth-<synthetic-session>.db`.

Fix: use the same actual auth-aware resolver for CLI sync, local commands and MCP SQL. Propagate malformed OAuth-file errors instead of falling back to a previous/unscoped identity. Consolidate with the contract reviewer finding. The helper is generated, so prefer a preserved resolver/hook adaptation rather than an untracked generator patch.

## S4 — P2: unescaped SQLite path can override read-only mode

Locations: `internal/store/store.go:144`; same concatenation in read-only driver probe at `internal/store/store.go:248`.

Trigger: OpenReadOnly is passed a filesystem path string containing `?mode=rw&ignored=`. It concatenates `file:` + path + `?mode=ro...`, so SQLite interprets the first query as URI configuration, opens the database before the question mark read-write, and accepts a CTE-wrapped INSERT. The caller's SELECT/WITH prefix gate relies on mode=ro to reject CTE writes. Literal `?` or `#` in otherwise valid filesystem names also changes which database is opened.

Evidence: `security-r1-scratch/store_review_test.go`, `TestReviewReadOnlyDSNPath` via Go overlay, `-race`: opened the synthetic database and successfully executed `WITH x AS (SELECT 1) INSERT INTO review_rows SELECT * FROM x` through the purported read-only Store.

Fix: construct a proper escaped file URI from a filesystem path (absolute when needed), and add read-only/query pragmas through url.Values after escaping. Reuse the same builder for the probe. Add a regression test using filenames with URI punctuation and assert the actual requested file is read without writes.

Template-shape retro candidate: generated `internal/store/store.go` SQLite read-only DSN builder (exact template location not available in this worktree). No generated file patched.

## Covered protections and limits

Observed protections: 256-bit state/verifier, S256, callback state rejection before token exchange, loopback-only callback, separate callback/exchange deadlines, redirect refusal for registration/token/MCP HTTP, token files 0600 with atomic save, no status token output, REST auth-header priority, OAuth shared HTTP cache disabled, scoped session IDs validated, bounded JSON/SSE responses and request payloads, request schema and thumbnail choice checks. Existing OAuth tests cover ordinary intra-process refresh serialization; the new failures above target the uncovered persistent-state cases.

No blocker inferred from hypothetical provider errors, DNS rebinding of thumbnail URLs, or secret field names not observed in actual responses. Thumbnail validation does not claim to download/prove upstream image provenance. All 93 operation classifications are being checked by the contract/correctness reviewers; this report does not claim independent live provider verification.

## Reproduction

From WORK, with RUN pointing at this run directory:

```sh
GOTOOLCHAIN=go1.26.10 go test -race -overlay "$RUN/proofs/security-r1-scratch/overlay.json" ./internal/vista -run '^TestReview' -count=1 -timeout=30s
GOTOOLCHAIN=go1.26.10 go test -race -overlay "$RUN/proofs/security-r1-scratch/cli-overlay.json" ./internal/cli ./internal/store -run '^TestReview' -count=1 -timeout=30s
```

Overlays add temporary tests from proofs; they do not modify the working source. Existing baseline `GOTOOLCHAIN=go1.26.10 go test -race ./internal/vista -count=1 -timeout=60s` passed (1.762s). Expected overlay round-1 result: failures described above. Convergence pending consolidation and fixes.
