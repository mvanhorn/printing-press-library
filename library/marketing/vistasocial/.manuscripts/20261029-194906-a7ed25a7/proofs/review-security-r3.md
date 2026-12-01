# Phase 17 — security review, round 3

**PASS — no unresolved security finding in the current reviewed tree.** Full original scope reviewed: internal/cli, internal/vista custom OAuth/MCP, internal/snapshots, internal/ops, internal/client, internal/store, internal/mcp except cobratree, and cmd. Reserved cliutil/cobratree were read only to establish framework behavior; neither was edited. Root's parser/auth-header corrections made during this round were re-read and the original reproductions now pass.

No source changes by this reviewer during round 3. No actual credential file, account endpoint, posting or publication was used. Temporary overlays contain synthetic data only.

## Current-tree verification

- All 93 typed endpoint commands route through the common body bridge. Numeric JSON is decoded with UseNumber; stdin is bounded, explicit booleans/zeros and nested fields survive, and the canonical string-list parser preserves CSV/single-string fields, tags and media URL syntax. The normalized wire-name collision scan over all schemas found zero collisions. The 48 state-changing operations preview until explicit execution; the 45 read operations keep read intent in the common CLI engine.
- Shared REST/OAuth RequestGuard validates known requests and rejects known/unknown writes under VERIFY and DOGFOOD before transport. Hosted MCP capability calls preserve preview behavior and MCP_READ_ONLY still rejects mutating orchestration calls. Thumbnail URL/offset mutual exclusion, local URL restrictions and video-processing validation apply to both auth routes.
- ValidateAuthConfig now refuses divergent x-api-key, Authorization and Cookie config overrides before client execution and before scope selection/capture. An identical canonical REST key override and ordinary headers remain allowed. It prints header names/instructions without values. The previous reproduction in which a mock account-B response entered account-A's mirror is rejected before any request.
- OAuth state/verifier entropy, S256, state validation, loopback redirect binding, independent consent/network budgets and token-endpoint redirect refusal remain intact. Credential files are private and atomically replaced; refresh/login/logout share a stable interprocess lock and generation control. Request-bound lock waits honor cancellation. Established scopes do not wait on refresh, and Runtime rejects a replacement login while allowing token rotation in its pinned session.
- Snapshot capture checks selected scope against the bound client and current credentials before each read and before opening the database. REST changes, OAuth replacements and header overrides cannot silently relabel another account's data. MCP SQL uses the same scoped mirror resolver. Fresh capture suppresses shared HTTP cache reuse.
- SQLite readers, writers and schema probes use escaped literal file URIs. Reader mode=ro plus query_only rejects CTE writes and prevents URI punctuation from retargeting the database. Parameterized store queries and read-only SQL gates remain intact. Snapshot secret-field rejection, account/projection checks, operation-specific collections, pagination bounds and conservative completeness remain in place. No further distinct security issue found in ops or command startup.
- Error paths, auth status and machine output do not expose token/refresh values in the reviewed normal paths. Request and JSON/SSE response bodies remain bounded. No unsupported claim of live provider verification is made.

## Validation

```sh
GOTOOLCHAIN=go1.26.10 go test -race -overlay "$RUN/proofs/security-r3-scratch/overlay.json" ./internal/cli -run '^TestReview(HeaderOverrideCannotMislabelSnapshot|TypedStringArrayCompatibility)$' -count=1 -timeout=30s
GOTOOLCHAIN=go1.26.10 go test -race ./internal/vista ./internal/store ./internal/mcp -count=1 -timeout=90s
```

PASS: overlays 2.403s; vista 3.139s; store 14.421s; mcp 4.721s. Round-2 auth cancellation repro and command build also passed in the assigned autofix validation. Root owns the final complete-suite/build record.

## Separate machine retro candidates

These concern recurring generated patterns; they are not unresolved production security findings in the reviewed tree. The root's extension fixes and durable proofs retain the local correction evidence.

- Generated endpoint JSON parsing (`internal/cli/posts_save.go:617` and stdin parsing around :176): json.Unmarshal into any rounds numeric IDs. Preserve UseNumber in the generator, not 93 hand-patched handlers. Existing emitted handler bodies remain in the tree, but their RunE functions are replaced by the preserved common bridge. The generated string-list contract must also be retained during such a bridge.
- Generated endpoint write handling (`internal/cli/posts_delete.go:86` and sibling handler shape): ensure newly printed typed commands inherit explicit preview/execution and all-harness write protections. The common bridge/RequestGuard now enforce this locally.
- Generated SQLite DSN shape (`internal/store/store.go` read-only and write open helpers): centralize escaped filesystem URI construction and fixed modes for reads, writes and schema probes. The reviewed tree uses the new literal-path builders and regression tests.
- Non-production verification behavior to examine in the code-orchestration template: `internal/mcp/code_orch.go` POST read branch uses c.PostWithHeaders rather than PostQuery. With VERIFY=1 and no LIVE_HTTP opt-in, the generic client returns verify_noop before RequestGuard, even for a classified read. Ordinary execution, DOGFOOD, and the normal mock verifier with LIVE_HTTP=1 are unaffected. This is a generic harness/read-intent template concern, not a newly opened write/auth boundary; root was notified separately.

Exact machine template paths were not available inside this worktree. No new reserved-package finding was identified.

Review path: direct reviewer dispatch, security persona. Security findings cleared in the final round-3 tree.

## Final round-3 readback of the closing guards

PASS retained after reviewing the final two focused guards. `validateOpsInputs` canonicalizes validated profile IDs with ParseUint/FormatUint; trimming spaces and leading zeros therefore reaches the same existing profile filter without changing account scope. The `auth set-token` wrapper checks dry-run before stdin, refuses VERIFY/DOGFOOD before calling the original handler, and marks the command destructive-at-auth for the matrix. Outside those conditions it calls the unchanged original RunE, preserving ordinary token setup. No input, authentication-file mutation, or publication was used by this readback.

Focused regression validation PASS (2.691s):

```sh
GOTOOLCHAIN=go1.26.10 go test -race ./internal/cli -run 'Test(VistaAuthTokenHarnessAndDryRunNeverReadOrSave|OpsProfileIDsCanonicalizedBeforeFiltering)$' -count=1 -timeout=30s
```

This is final readback within round 3, not an additional review round. No new security finding or source edit.
