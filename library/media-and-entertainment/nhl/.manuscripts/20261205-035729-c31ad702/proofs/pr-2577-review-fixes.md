# PR #2577 Greptile review fixes: nhl-pp-cli

Greptile scored the first head 3/5 with 4 threads. Each is fixed with a regression test in `internal/cli/nhl_pr_review_test.go`.

| Thread | Fix | Regression test | Live check |
|---|---|---|---|
| players compare publishes one MCP input | Use string is `compare <player-a> <player-b>` | TestPlayersCompareMCPMirrorsBothPlayers registers the MCP tree, asserts 2 required inputs and that the mirrored argv carries both IDs | `players compare ovechkin crosby` |
| stats list commands cannot read synced tables | teams/seasons/glossary/franchises read stats-team/stats-season/stats-glossary/stats as lists; flat stats collections skip URL parent inference (patch nhl-stats-local-reads) | TestStatsListCommandsReadSyncedCollections writes rows through the sync upsert path, then runs each command with --data-source local | real sync, then local reads returned 62/109/321/40 rows |
| statCell drops digits | integers print exactly, rates with 3 decimals | TestStatCellKeepsExactCounts | career goals 930, points 1694 |
| duplicate dir flags overwrite each other | one repeatable `--sort field[:ASC|DESC]` sent as the API's JSON sort array; dir-2/dir-3 removed from CLI, MCP tools and tools manifest; spec declares dir once (patch nhl-stats-sort-spec) | TestStatsSortSpec | `--sort goals:ASC --sort points:DESC` returns 0-goal skaters ordered by points |

Verification: go vet clean; go test ./... 1330 passed; full live dogfood 278/278 PASS, novel features 6/6; phase5-acceptance.json refreshed in both the embedded and archived copies.

## Follow-up: cross-platform MCP mirror test

Greptile flagged that TestPlayersCompareMCPMirrorsBothPlayers wrote and executed a POSIX shell script, which fails on Windows. The test now uses the Go test binary itself as the fake companion CLI (helper-process pattern: an init hook echoes argv and exits when NHL_TEST_ARGV_ECHO=1), so it runs on every OS. `GOOS=windows go vet ./internal/cli/` passes. The acceptance fingerprint covers test files, so live dogfood was re-run: 278/278 PASS, novel features 6/6, and the marker was refreshed in the embedded and archived copies.
