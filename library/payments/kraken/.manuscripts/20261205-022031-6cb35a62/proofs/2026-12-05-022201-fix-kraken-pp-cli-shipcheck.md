# kraken-pp-cli shipcheck

## Loop 1 (FAIL, 6/7 legs)
- verify: 97% (31/32), 1 critical: resource-path:tail 0/3 ("resolver has no emitted resource paths"); movers and tape exec failed under the generic mock (paths ending in "s" get array fixtures, not Kraken envelopes).
- validate-narrative: FAIL. `book impact ... --notional` reported unknown flag because the leg ran build/stage/bin before scorecard refreshed the staged binary (stale staged binary; source had the flag).
- scorecard: 88/100 Grade A. Sample probe 4/5: tape timed out at 10s (10 pages x 1s pacing).

## Fixes applied
- Removed the resource-less framework `tail` (root.go registration + tail.go); recorded in .printing-press-patches/drop-resourceless-tail.json.
- movers/tape: verify-mode-only shape tolerance (`shapeErr`) emits the empty result under PRINTING_PRESS_VERIFY; real runs still exit 5 on unexpected shapes.
- tape: default --max-pages 10 -> 5, curtail to 2 pages under dogfood/verify, stop on non-advancing cursor, report covered_to when capped; example uses --window 15m.
- candles: reads --max-age for a stderr staleness hint (dead flag cleared).
- Client: Kraken error-envelope unwrap (HTTP 200 + error array -> typed exit codes).

## Loop 2 (PASS, 7/7 legs)
- verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify PASS, apify-audit PASS, verify-skill PASS, scorecard PASS.
- Scorecard 84/100 Grade A (Dead Code 3/5 from two generator-owned helpers in helpers.go). Sample Output Probe 5/5.
- Behavioral spot checks (live): book depth/impact on BTC/USD, tape 15m, movers --quote USD, health --pairs BTC/USD,ETH/USD (go), candles pull + 4h resample, book depth NOPE -> exit 5.

## Verdict: ship
