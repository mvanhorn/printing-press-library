# Phase 17 — correctness/reliability, final round 3

**PASS — no remaining correctness/reliability findings confirmed in the final reviewed tree.** Findings cleared at round 3 for this reviewer; root owns merged convergence across every reviewer persona.

Review path: direct reviewer subagent, correctness/reliability persona. Reviewed the full original surface: CLI endpoint registrations and common body bridge; ops selectors and views; snapshot normalization, pagination, completeness, persistence and mirror checkpoints; SQLite store paths/state and generated client; CLI/MCP entrypoints; MCP registry/read/SQL metadata paths excluding cobratree. Included the final context-aware credential locking, runtime session pinning, snapshot scope integration, auth-header override guard, numeric lexeme wrapper, anyOf/oneOf parsing, CSV string-array compatibility, numeric profile-filter canonicalization, and auth set-token dry-run/harness boundary.

No source edits during this review. No account HTTP/writes, confirmation flags, publication or git actions. Go toolchain for every check: `GOTOOLCHAIN=go1.26.10`.

## Final readback evidence

- Exact scalar ID 9007199254740993 survives typed-flag preview unchanged. Independent before/after probe evidence remains in `review-correctness-r3-probe.log` and `review-correctness-r3-verify.log`.
- Independent local SQLite probe now returns the same one observed collision for both `--profile-ids '1,2'` and `--profile-ids '1, 2'`. Final readback: `review-correctness-r3-filter-verify.log`; original reproduction: `review-correctness-r3-filter-probe.log`.
- The final `auth set-token` wrapper returns dry-run/refusal before invoking the generated handler. The destructive-auth annotation is present. Focused tests pass with a reader that fails on stdin access, covering verify, dogfood, and dry-run modes; no credentials are saved by those paths.
- The earlier normalization, bounded/repeated pagination, scope/projection absence checks, mirror progress checkpoints, literal SQLite path handling, and authentication context fixes remain consistent on review. No new out-of-scope findings confirmed.

## Checks read back

Passed against the final reviewed production changes:

- `go test -race ./internal/cli ./internal/vista -run 'TestVistaTyped|TestVistaSnapshot|TestVistaSync|TestAuthHeadersCannotChangeSelectedAccount' -timeout 60s` (CLI 8.254s; vista 2.169s).
- After the final profile-filter/auth-token boundary patch: `go test -race ./internal/cli -run 'TestOpsProfileIDsCanonicalizedBeforeFiltering|TestVistaAuthTokenHarnessAndDryRunNeverReadOrSave' -timeout 60s` (2.191s).
- Independent external Go overlay scalar/filter probes, using temporary synthetic SQLite/config state and no network.

The overlay and test source live under RUN/proofs (`review-correctness-r3-overlay.json`, `review-correctness-r3-probe_test.go`), never inside WORK. Root runs the consolidated full race/build verification; this PASS concerns the reviewed correctness/reliability surface and its confirmed findings, not production live behavior.
