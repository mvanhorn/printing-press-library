# Phase 17 — correctness/reliability, round 2

Read-only review of the full original surface (CLI, ops, snapshots, store/client/cmd, MCP excluding cobratree), including cross-component effects of the merged round 1 fixes. No source mutations or account HTTP/writes during this review. Reproduction probes are Go overlays outside WORK, using synthetic temporary state and `GOTOOLCHAIN=go1.26.10`.

## Confirmed findings

### R2-C1 [P2] OAuth credential locking waits beyond the caller deadline

- Locations: `internal/vista/auth.go:155`, `internal/vista/auth.go:561-563`.
- The new transactional credential lock is acquired with context-free `WithFileLock`; the callback checks `ctx.Err()` only after acquiring it. A concurrent refresh holds this lock over its token exchange, so a new request whose timeout has expired can still wait for that entire peer operation. ScopeKey also uses the same context-free lock before command work.
- Repro: hold the credential transaction lock on a synthetic temporary config; invoke refreshCredentials with a 1ms deadline; it remains blocked after 80ms and returns DeadlineExceeded only when the holder releases the lock. Recorded elapsed: 81ms. No HTTP was performed.
- Fix: context-aware credential transaction acquisition using the existing nonblocking lock primitive plus cancellable waits; thread command/caller context through the relevant scoped lookup and refresh/login paths.
- Consolidation: same issue independently reported by the security reviewer; merged as one shared R2 finding.

### R2-C2 [P2] Writable SQLite DSN interprets a literal question mark in the requested filename

- Location: `internal/store/store.go:215` (`OpenWithContext`).
- The writer appends SQLite query options directly to an unescaped pathname. `Open(".../literal?scope.db")` creates `.../literal`, then the repaired read-only path correctly looks for the actual literal filename and cannot reopen the writer's database. Filesystem permission hardening also targets the requested literal path rather than the database that was actually opened. This is a valid filename case, not an attempt to supply a SQLite URI.
- Repro: open/close a synthetic DB at a temporary `literal?scope.db`; output is `literal_file_exists=false truncated_file_exists=true`; `OpenReadOnly` with the same requested path fails. No existing user data touched.
- Fix: construct the writable DSN using the same escaped absolute `file:` URI builder as read-only mode, then add its fixed write pragmas via URL query values. Test literal `?`, `#`, and `%` names through write/read round trips and verify permissions on the actual requested file.
- Template provenance: the direct pathname concatenation is generated boilerplate. Normally a template-shape retro candidate; root explicitly elected to fix this small active defect and record its generator provenance rather than defer it.

## Validation / review outcome

The round 1 fixes for collection extraction, bounded continuation/repetition checks, operational scope/projection containment, and conservative mirror checkpoints remain consistent on review. No additional unique correctness findings confirmed in the other original-scope packages. Other reviewer personas own the shared JSON precision/MCP metadata findings.

Repro evidence: `review-correctness-r2-overlay.json`, `review-correctness-r2-vista-probe_test.go`, `review-correctness-r2-store-probe_test.go`, and `review-correctness-r2-probe.log` under RUN/proofs. Probe command: `GOTOOLCHAIN=go1.26.10 go test -overlay <RUN>/proofs/review-correctness-r2-overlay.json ./internal/vista ./internal/store -run TestReviewR2 -v` (passes while asserting/logging the observed defects).

Round 2 is not yet clear: one shared context-lock finding and one writable DSN finding are handed off for merged autofix. Root is running consolidated full race/build checks and will dispatch all reviewer personas for round 3 after the merged fixes.
