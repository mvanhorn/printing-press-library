# swiss-transport-pp-cli shipcheck

## Runs
- Run 1: 7/7 legs PASS, scorecard 92/100 (A). Gaps: dead_code 1/5 (4 dead generated helpers), live sample probe 6/7 (coach output lacked the destination name).
- Run 2: after removing dead helpers and adding coach destination fields: 94/100, sample probe 6/7 (last timed out at 10s with 6-per-page scanning); 2 more cascaded dead helpers.
- Run 3: last uses 16 per page and the overnight-gap rule: 94/100, sample probe 7/7.
- Final: dead helpers removed (0 dead). Total: 97/100 - Grade A, Passed: 7/7 (100% pass rate, 0 skipped), Verdict: PASS (7/7 legs passed).

## Fixes applied
- Removed 6 never-called generated helpers in internal/cli/helpers.go (decodeStdinJSON, endpointPositionalArgs, hasChangedLocalFlags, requiredInputWaived, booleanSpaceFormPositionalErr, endpointArgsUsageErr, booleanNoValueFlags, endpointUsageLine cascade).
- coach: added train_destination and destination.
- last: 16 connections per page, default 3 pages, service day ends at the first 90+ minute pause crossing midnight (fixes a 03:45 early-morning connection being reported as "last").

## Verify pass rate
- verify PASS on every run.

## Remaining
- Cache Freshness 5/10: intentionally no cache.enabled; this is a live real-time API and the upstream asks clients not to poll.

## Verdict
ship
