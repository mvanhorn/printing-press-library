# Greptile round 1 fixes: aviationweather

1. Local reads: AWC selectors are translated before matching stored rows (single ids= to icaoId, format= ignored, other selectors fail closed). Test: TestLocalQueryTranslatesAWCSelectors.
2. brief PIREP corridor: great-circle cross-track distance to each route segment instead of distance to 10 NM sample points. Test: TestPirepCorridorUsesCrossTrackDistance.
3. crosswind: wind_status fixed/variable/calm/missing; components null when unknown; best runway only for a known fixed direction. Test: TestCrosswindUnknownAndVariableWind.
4. taf-window: prevailing and worst_case report each element's extreme (category, ceiling, visibility, wind, gust) with the driving group. Test: TestTafWorstCaseTracksEachElement.
5. trend: help now states the applied fog rule (spread 1C or less, or 3C or less and closing). Test: TestTrendFogRiskMatchesHelp.

Pre-push self-review (lane policy rev 5): inputs are now validated before --dry-run on all six novel commands (TestNovelCommandsValidateBeforeDryRun); --json, --csv, --agent, --select and --quiet checked live on crosswind, taf-window, trend, categories and alternates.

Gates after the fixes: go test ./... pass, go vet clean, verify 48/48, full live dogfood 160 passed / 0 failed / no hollow features (paced at 1.5 req/s).

Round 2: invalid input on all six novel commands under --dry-run --json now writes {"success": false, "dry_run": true, "error": ...} and keeps exit code 2 (awcInputErr wraps dryRunValidationErr). Test: TestNovelCommandsValidateBeforeDryRun checks exit code and JSON shape. Live dogfood rerun after the change.
