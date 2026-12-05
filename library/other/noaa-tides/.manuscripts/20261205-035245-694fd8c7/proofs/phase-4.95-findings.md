# Phase 4.95 local code review: noaa-tides

Reviewer: independent sub-agent (correctness, security, maintainability) over the hand-written files.
Checks run by reviewer: go build, -race unit tests, -race live `conditions` fan-out (no races), live 46-day `surge` chunking (11040 rows each side, no duplicate timestamps).

| # | Severity | File | Finding | Fix |
|---|----------|------|---------|-----|
| 1 | Medium | internal/cli/conditions.go | Timeouts/5xx/429 were folded into `unavailable` and reported as not-found (exit 3) | Only NOAA no-data (404) goes to `unavailable`; any other error is returned (timeout now exit 5) |
| 2 | Low-Med | internal/client/noaa_datagetter.go | "No Predictions data was found" and "There is no MLLW for the station" mapped to 400 | `datagetterNotFound` covers all NOAA not-found wordings; chunk skipping uses `datagetterNoData`; unit test added |
| 3 | Low | internal/cli/tides_near.go | Human output always printed "ft" | Prints "m" for --units metric |
| 4 | Low | surge.go, flood_outlook.go, currents_slack.go | Raw API time strings printed to terminal | Wrapped in sanitizeTerminal |
| 5 | Low | tides_window.go, currents_slack.go | Local-date `today` and DST wall-clock durations undocumented | Help text documents both and points to --time-zone gmt |
| 6 | Low | internal/cli/noaa_helpers.go | --refresh still served the 5-minute response cache | --refresh uses GetNoCache |

All 6 fixed. Re-review round: verified live (timeout exit 5, invalid station exit 3, metric unit label). Tests: 1368 passed.

## Greptile round 1 (PR review), all fixed with regression tests

| # | File | Finding | Fix | Test |
|---|------|---------|-----|------|
| 1 | data_*.go | --agent compact kept only `type` | compact keeps t, v, type and current/met keys | TestCompactKeepsTideTimesAndHeights |
| 2 | currents_slack.go | zero crossing between two fast samples produced no window | interpolated minimal slack window at the crossing | TestComputeSlackWindowsZeroCrossingBetweenFastSamples |
| 3 | conditions.go | prediction timeout/5xx exited 0 | transport/server failure on any component prints partial output plus `failed` and exits non-zero; not-offered stays soft | TestConditionsFailureClassification |
| 4 | data_source.go | local station lookup used `<id>.json` | strip `.json` suffix | TestLocalResourceIDStripsJSONSuffix |
| 5 | noaa_helpers.go | catalog wrote to store under NOAA_TIDES_NO_LOCAL_DATA=1 | store not opened when opted out | TestCatalogStoreHonoursNoLocalData |

Post-fix publish live gate: PASS 220/220.
