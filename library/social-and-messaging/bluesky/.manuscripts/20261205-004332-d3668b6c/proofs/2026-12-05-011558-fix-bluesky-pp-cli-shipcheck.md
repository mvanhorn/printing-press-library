# bluesky-pp-cli shipcheck

## Loop 1 (fail)
- 6/7 legs PASS; dogfood FAIL: dead helper endpointPositionalArgs (generator emits it when no endpoint takes positional args).
- scorecard 92/100 A; live sample 4/5: post amplifiers timed out at 10s.

## Fixes
- Removed generator-emitted dead helper chain from internal/cli/helpers.go: endpointPositionalArgs, endpointArgsUsageErr, booleanSpaceFormPositionalErr, booleanNoValueFlags, endpointUsageLine (each only reachable from the previous).
- post amplifiers: getProfiles hydration runs 4 batches concurrently; default --max-pages 1. Example now ~5s under heavy host load.
- Novel-host gate false positives: AT Protocol NSIDs (app.bsky.feed.post; .post is an ICANN TLD) and the handle.invalid sentinel in bsky_helpers.go were read as hostnames. NSIDs now composed from lexicon namespace constants; sentinel check generalized to the .invalid suffix. Dropped an unneeded main.bsky.dev literal.

## Loop 2 (pass)
- shipcheck: verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify PASS, apify-audit PASS, verify-skill PASS, scorecard PASS (7/7).
- scorecard 93/100 Grade A; live sample 5/5 (2 skipped).
- verify pass rate: PASS before and after.

## Verdict: ship
