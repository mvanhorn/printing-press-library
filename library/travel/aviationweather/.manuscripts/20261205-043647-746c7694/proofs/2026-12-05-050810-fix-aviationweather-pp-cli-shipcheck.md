# aviationweather-pp-cli shipcheck

## Result
- Loop 1: 7/7 legs PASS, scorecard 89/100 (A), verify 100%. Live sample probe 4/6: brief and categories timed out at the probe's 10s cap.
- Fix: brief now fetches TAF/PIREP/SIGMET/G-AIRMET/CWA concurrently after the METAR call (limiter still paces at 1.5 req/s). Wall time 25.7s -> 9.2s.
- Loop 2: 7/7 legs PASS, scorecard 89/100 (A), verify 100% (49/49, 0 critical), workflow-verify workflow-pass, verify-skill PASS, validate-narrative PASS.

## Remaining probe note
- The sample probe's 10s cap is below AWC's origin latency for uncached queries: curl timings show uncached /taf and /pirep at ~9.4-9.8s each while cached products return in 0.1-0.4s. The commands are correct (manual runs: categories @WA 0.3s, brief 9.2s); this is upstream latency, not a CLI defect. Live dogfood (30s per-command cap) is the acceptance gate.
- verify EXEC column shows FAIL for the six novel commands against the mock server (mock bodies lack METAR/airport fields, so the commands return typed not-found exits); verify overall stays 100% with 0 critical.

## Recommendation
ship
