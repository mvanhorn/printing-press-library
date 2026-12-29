# Phase 4.95 local code review: capturekit-pp-cli

Review path: direct subagent dispatch. Round 1: correctness + maintainability reviewer, security reviewer (in parallel). Round 2: one combined correctness + security reviewer over the fixes. /simplify was not run; the duplication the round-1 reviewer named (two worker pools, a second URL-file reader, a dead date layout) was consolidated by hand (runPool, readURLInputs).

Autofix summary: 26 findings autofixed in place across 2 rounds (round 1: 1 high, 9 medium, 7 low; round 2: 1 high, 3 medium, 5 low). No git history in the working copy; the fixes are covered by new tests in capturekit_logic_test.go (TestFileNamesDoNotCollide, TestStoreURLRedactsSignatures, TestSanitizeJobBody, TestSanitizeJobKeepsResult, TestS3EnvNotUsedUnderMCP, TestS3EnvNotUsedInMCPServer, TestBatchManifestNeedsSameRun). go build, go vet, go test ./... and go test -race ./internal/cli/ pass.

Main fixes, for the record: batch resume now requires the same endpoint and --param set and keys items by a URL hash; env S3 credentials are never attached inside the MCP server or its children; job args and error bodies are scrubbed in the transport before any caller or cache sees them; --proxy is kept out of flags, dry-run output and retry logs; signed query values are redacted from every stored URL; file names hash paths and queries that would otherwise collide; mcp:read-only removed from diff, page-diff, batch and request (they spend credits).

## Template-shape retro candidates

- The generated typed commands capture, content and analyze carry mcp:read-only although each call spends a credit (same convention across generated endpoint commands). Left as generated; the hand-written commands no longer claim it.
- The generated --max-age persistent flag and retainCLIQueryParams helper are emitted for a spec with no sync resource and no generated query-param commands, which dogfood then flags as dead (removed here in phase 12).
- `dogfood --overwrite-command-mirror` did not rewrite the command_mirror_capabilities block in internal/mcp/tools.go after research.json descriptions changed; the four descriptions were aligned by hand.
- Generated README/SKILL boilerplate mentions `sync`, `workflow archive`, `auth-status` and a `list` command that this CLI does not have (fixed locally in phase 15).

## Out-of-scope retro candidates

None.

## Surface-to-user findings

None.

Convergence: round-2 findings all fixed and covered by tests; no third reviewer round was run.
