# Local code review

Review path: direct subagent dispatch; correctness/reliability, security, maintainability/API-contract. All three reviewers review the complete scoped tree in every round. Reserved cliutil/cobratree excluded.

Autofix summary:All confirmed findings fixed in place across three merged review rounds; durable patch records and focused behavioral proofs retained. No Git repository exists for this generated working tree; patch records and source files are the local change record.

## Template-origin retro candidates
- Generated typed endpoint handlers call mutations without a default preview or dogfood harness refusal. Local preserved command/client hooks enforce the approved policy across all48 mutations, including MCP clients; no per-handler template patch.
- internal/store/store.go raw path concatenation can interpret URI parameters instead of a literal filename. A preserved safe-read URI helper plus minimal call sites mitigates read-only opens, with tests for literal query/fragment characters and attempted writes. Generator templates should inherit this fix upstream; writable opens now use the same literal URI helper; both template call sites are protected and recorded.
- Generated MCP SQL path and auth metadata assumed REST key scoping; preserved store-path resolver now shares actual OAuth/REST scheme. OAuth and code-orchestration metadata now use a preserved runtime helper, and registry details support every POST endpoint.
- Generator emitted a hidden tail scaffold with no usable GET collections for this all-POST API. Removed during shipcheck; no approved feature was removed.

## Out-of-scope reserved findings
No reserved-package edits.

## Surface-to-user tradeoffs
None; fixes preserve approved features and make incomplete evidence conservative. No network/account write executed during tests.

Convergence: all three reviewers returned PASS on the final round3 tree, including the final filter/auth guard readback; no outstanding findings. Codex skips Claude-only simplify.
