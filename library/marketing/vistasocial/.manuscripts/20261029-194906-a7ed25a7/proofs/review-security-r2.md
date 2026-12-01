# Phase 17 — security review, round 2

**NOT PASS: 2 confirmed finding groups**, both consolidated with other reviewers/root. Full original scope re-reviewed, not just the auth changes. No application source or docs modified during this review. All reproductions are temporary Go overlays, synthetic local data, and dry-run/locking only; no credentials or account endpoints accessed.

## R2-S1 — P2: credential-lock wait ignores a canceled request context

Locations: `internal/vista/auth.go:143-155`, `internal/vista/auth.go:560-563`.

The shared interprocess lock correctly prevents token rotation races, but WithFileLock blocks without the request context. refreshCredentials checks ctx.Err only after acquiring it. A short CLI/MCP timeout therefore cannot cancel while a peer owns the credential transaction; a slow peer token exchange can delay it for up to the peer's 25-second network budget. The same blocking helper is also used by the short generation phases of Login.

Confirmed reproduction: acquire the exact synthetic credential lock, start refreshCredentials with a 5ms context, wait for cancellation, then observe it remains blocked for at least another 20ms. Releasing the unrelated holder finally permits the canceled call to return. `go test -race` fails with `refresh ignored canceled context while waiting for credential lock`; no HTTP is required.

Evidence: `proofs/security-r2-scratch/auth_context_test.go`, `TestReviewRefreshLockHonorsContext`, mapped by `proofs/security-r2-scratch/overlay.json`.

Fix: context-aware credential-lock acquisition using the existing TryWithFileLock helper plus a short cancelable retry. Use it for request-bound refresh and Login lock phases. Retain blocking serialization where there is deliberately no caller deadline, and never run a deferred mutation after returning cancellation. No reserved-package edit needed.

## R2-S2 — P2: generated typed JSON input still rounds target IDs

Locations: `internal/cli/posts_save.go:617`, and its stdin decoding at `internal/cli/posts_save.go:176`; repeated generated command decoding shape.

The new api-call/transport decoders preserve json.Number, but generated handlers decode composite flag JSON and stdin into any/map using json.Unmarshal. Precision has already been lost before the new RequestGuard receives the body. A typed command can therefore target the adjacent numeric profile/publication ID instead of the caller's exact ID.

Confirmed dry-run reproduction: `posts save --profile-id '[9007199254740993]' --message synthetic --dry-run --json --no-learn` previews `profile_id: [9007199254740992]`. This uses no confirmation or request. The overlay captures the client's stderr preview and asserts the original integer survived; `go test -race` fails on the rounded body.

Evidence: `proofs/security-r2-scratch/typed_precision_test.go`, `TestReviewTypedPrecision`, mapped by the same overlay.

Fix: one preserved typed-endpoint bridge that decodes composite flag values/stdin with UseNumber and honors each field's exact wire binding, existing primitive types, explicit false/zero and nested objects. Do not patch 93 generated handlers. Template-shape retro candidate: generated endpoint composite/stdin JSON parsers; machine template path not available in this worktree. Root is consolidating a common bridge.

## R1 fixes verified by source and regression evidence

- All 48 typed mutation operations receive the extension preview wrapper; default execution sets effective dry-run, explicit execution under VERIFY/DOGFOOD is refused. RequestGuard is attached to REST and OAuth clients, including MCP construction, so raw MCP writes also encounter the harness boundary. Known read-only POSTs remain permitted.
- MCP_READ_ONLY continues to reject mutating code-orchestration endpoints before building a client; the Cobra mirror refuses unsupported write commands and confirmation-bypass flags. No reserved mirror code changed.
- REST/OAuth share request validation and thumbnail mutual exclusion/public-URL/processing checks. Body restoration preserves the outgoing bytes. Unknown mutating request paths are blocked in harnesses.
- Refresh rotation, logout and final login-save are serialized between processes. The generation check prevents a pending login from restoring logout or replacing a newer login. Credential saves remain atomic/private, with no OAuth values in status output. Callback state/S256, loopback binding, token-endpoint redirect refusal and independent consent/network deadlines remain intact.
- MCPStorePath now uses the same authentication-aware path as sync. The read-only SQLite URI builder escapes filesystem punctuation and adds mode=ro/query_only; the schema preflight uses the same builder. The previous path mode override cannot reach the underlying database as a URI query.
- Rechecked local snapshot/store paths, parameterized SQL, snapshot secret rejection, account-scope checks, bounded request and JSON/SSE response processing, token error redaction, REST auth precedence and OAuth shared-cache suppression. Rechecked ops read-only calculations, scope/projection safeguards and cmd activation without a new distinct security finding.

The full package race suite is being run by the root reviewer. This review does not claim live OAuth/provider verification. The completed focused auth/mock and full CLI checks from the autofix artifact remain the evidence for those paths; the two new overlay failures above are the outstanding round-2 findings.

Reproduce from WORK with RUN set to this run directory:

```sh
GOTOOLCHAIN=go1.26.10 go test -race -overlay "$RUN/proofs/security-r2-scratch/overlay.json" ./internal/vista -run '^TestReviewRefreshLockHonorsContext$' -count=1 -timeout=30s
GOTOOLCHAIN=go1.26.10 go test -race -overlay "$RUN/proofs/security-r2-scratch/overlay.json" ./internal/cli -run '^TestReviewTypedPrecision$' -count=1 -timeout=30s
```

Convergence pending merged round-2 fixes. No new reserved-package findings.
