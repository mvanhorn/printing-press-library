# Phase 4.95 local code review: nhl-pp-cli

Review path: direct subagent dispatch (general-purpose reviewer over the hand-written files: nhl_logic.go, the six novel command files, live_paths.go and the client.go PATCH hooks). The reviewer ran go vet, the unit tests and the live binary.

## Findings and autofixes (9 found, 9 fixed)

| # | Severity | Finding | Fix |
|---|---|---|---|
| 1 | medium | Player IDs from search results went into request paths unchecked; ParseInt accepted +N and -N | `nhlPlayerIDRe` (`^[0-9]{1,10}$`) guards numeric input and filters search hits |
| 2 | medium | Division seeds were measured against the conference's first team out (SEA division 3 showed -5) | Division seeds are measured against their division's 4th-place team; live SEA now shows 0 |
| 3 | medium-low | Playoff OT losses were reported as OTL | `gameResult` takes the game type; OTL only for regular season (also in the h2h opponent OTL count) |
| 4 | medium | players compare human rows used only player A's keys | Union of both players' keys, `-` for missing values |
| 5 | low | Blank player argument exited 5 | Returns usageErr (exit 2) |
| 6 | low | No-match player with --json printed no JSON envelope | `resolvePlayerErr` writes the envelope for typed not-found errors |
| 7 | low | API strings printed to the terminal unsanitized | Human output goes through `termSafeWriter`, which strips control runes except newline and tab |
| 8 | low | players form printed season 0.00 / delta +0.00 for toi_minutes | Prints `-` when there is no season or delta value |
| 9 | low | Other now/current endpoints still cached for 5 minutes | Added /standings/, /player/, /club-stats/, /skater-stats-leaders/, /goalie-stats-leaders/, /playoff-bracket/, /playoff-series/ to the live list, with tests |

## Verification

- gofmt clean, go vet clean, go test ./... passes (internal/client had one timing flake under parallel load; it passed on 3 isolated reruns)
- Live checks: standings race W (SEA division 3 now 0), players form no-match --json (envelope, exit 3), blank arg (exit 2), players compare skater vs goalie

## Retro candidates

- Generator: no spec knob to mark live endpoints as uncacheable (`responseCacheTTL` applies to every GET).
- Generator: typed cliError returns from classifyAPIError skip the --json error envelope.

Convergence: one review pass; every finding fixed, nothing deferred.
