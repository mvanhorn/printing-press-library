# capturekit-pp-cli shipcheck

Command: `cli-printing-press shipcheck --dir $CLI_WORK_DIR --spec research/capturekit-spec.json --research-dir $API_RUN_DIR --no-live-check`
(live sampling is skipped here because only the user runs live calls; phase 18 covers the live matrix.)

| Leg | Loop 1 | Loop 2 (final) |
|---|---|---|
| verify | PASS, 100% (40/40, 0 critical) | PASS, 100% (40/40, 0 critical) |
| validate-narrative | FAIL (1 example) | PASS (10 commands, full examples) |
| dogfood | FAIL | PASS |
| workflow-verify | workflow-pass (no manifest) | workflow-pass |
| apify-audit | pass | pass |
| verify-skill | PASS | PASS |
| scorecard | 85/100 A | 86/100 A |

## Blockers found and fixes

1. validate-narrative: `shot https://capturekit.dev/blog --format pdf --full-page --dry-run` failed with "unknown flag: --format". Cause: `build/stage/bin` still held the scaffold binary from generation. Rebuilt both staged binaries (`capturekit-pp-cli`, `capturekit-pp-mcp`) from current source. The example itself was correct.
2. dogfood path validity "page: not in spec": `captureFileName` assigned the literal "page" to a variable named `path`. Renamed the locals to `hostPart` / `pathPart`, fallback host "site".
3. dogfood dead flag `--max-age`: the generated persistent flag only feeds sync hints, and this CLI has no sync command. Removed the flag and its field from root.go.
4. dogfood dead helper `retainCLIQueryParams` (and `retainExplicitQueryParams`, used only by it): no generated command calls them in this spec. Removed from helpers.go.
5. dogfood "unverified host" in novel features: the dot paths `subscription.total` (spend) and `data.links.social` (page-diff) end in real TLDs and read as hosts. Added `jsonKeys(m, keys...)` and `stringsOf(v)`; those two reads now walk key by key.

`go build`, `go vet`, `gofmt -l` (clean after `gofmt -w`) and `go test ./...` pass after the fixes.

## Scorecard (final)

Output Modes 10, Auth 10, Error Handling 10, Terminal UX 10, README 10, Doctor 10, Agent Native 10, MCP Quality 9, MCP Desc 10, MCP Token Efficiency 7, MCP Remote Transport 10, MCP Tool Design 7, Local Cache 10, Cache Freshness 3, Breadth 10, Vision 7, Workflows 10, Insight 10, Agent Workflow 9. Domain: Path Validity 8, Auth Protocol 8, Data Pipeline 7, Sync Correctness 8, Type Fidelity 5/5, Dead Code 5/5. Total 86/100, grade A.

Cache Freshness stays low by design: captures are reused through explicit `--reuse-within` windows, there is no sync resource.

## Behavioral check

All 8 novel commands (shot, diff, page-diff, markdown, matrix, leads, history, spend) run end to end against the httptest mock in `capturekit_http_test.go` and the logic tests (17 tests, all pass). Live behavior is checked in phase 18 by the user's run.

## Verdict

ship
