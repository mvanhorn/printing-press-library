Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# opendota-pp-cli build log

## Generation
- Spec: OpenDota OpenAPI 3.0.3 (v31.1.1) from https://api.opendota.com/api, derived overlay: dropped POST /request/{match_id}, POST /players/{id}/refresh, GET /request/{jobId}, GET /explorer and the api_key scheme; added x-resource-id overrides (heroes id, pro-matches match_id, leagues leagueid, teams team_id, pro-players account_id, sub-resources), x-rate-class daily, x-pp-default-rate-limit 1 req/s, summaries from descriptions, clean operationIds for sub-resources, /search renamed to search-players with --query (wire q), x-learn hero/team aliases.
- Generator gate note: the in-process `go test ./...` gate timed out (5m) twice under host load avg ~80 (20+ parallel lanes); final generate ran with --validate=false and gates were run manually: go vet, go build, go test -count=1 ./... all pass.

## Priority 0/1
- Generated endpoint surface covers all 37 absorbed rows. Default sync limited to heroes, hero-stats, pro-matches, pro-players, teams, leagues (patch record opendota-sync-defaults-skip-live-and-hero-rankings-fanout). Removed the per-hero /rankings dependent (127 calls per heroes sync; rows had no primary key).

## Priority 2 (all hand-code)
1. whois (live): search -> profile -> wl -> heroes -> recentMatches, hero names from local store or one /heroes call. Verified with account 87278757 (Puppey): Immortal, 2209W/1213L, top Chen/Enchantress/Enigma, recent match values match raw API.
2. meta (local): per-bracket and pro win rates from synced hero-stats. Verified bracket 5 list and --pro (default floor 1 with --pro because pro samples are small).
3. matches summary (live): verified on 9119576104 (LGD Gaming 30-19 Yellow Submarine, 46:12, DreamLeague Season 30).
4. draft (live, <=5 calls): verified pudge,am,lion; unknown hero exits 2 with a usage error; fetch failures reported in fetch_failures + stderr.
5. pool (live, 1-2 calls): verified 87278757 all brackets; bracket 8 has zero picks upstream, so a note explains it.
6. team-form (local): verified "LGD Gaming" over 100 synced pro matches with window_from/window_to; unknown team returns empty with an honest note.
- Shared helpers in internal/cli/opendota_shared.go with table tests (resolveHero, bracketRate, ratio, matchWon, rankTierLabel, termSafe).
