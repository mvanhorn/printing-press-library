# geo-api-gouv-pp-cli shipcheck

## Runs
- Loop 1: 6/7 legs PASS; verify-skill FAIL (README troubleshoot line put `--boost` next to `resolve`). Scorecard 95/100 A. Dogfood WARN: 2 dead generator helpers (hasChangedLocalFlags, requiredInputWaived), generator-emitted.
- Fix: reworded troubleshoot in research.json and README to `communes list --nom Paris --boost population`.
- Loop 2: verify leg killed during `go build` (signal: killed, host memory pressure from parallel lanes). Not a code failure; reran.
- Final: 7/7 legs PASS. verify PASS, validate-narrative PASS, dogfood PASS (6/6 novel features), workflow-verify workflow-pass, verify-skill PASS, scorecard 95/100 Grade A, live sample probe 6/6.

## Behavioral samples (live/local, 2026-12-05)
- resolve Paris -> 75056 (not Parisot); resolve Saint-Denis -> ambiguous=true, 97411 + 93066; resolve "St Etienne" -> 42218.
- postcode-check 69003 Lyon -> ok; 13001 Lyon -> mismatch with Marseille 13055; 00000 -> unknown_cp; bad CP -> exit 2.
- rank --dept 69 --by density -> Villeurbanne, Lyon, Oullins-Pierre-Bénite.
- rollup --dept 35 -> 332 communes, pop 1,120,666, largest Rennes; --epci 200046977 population equals EPCI-reported 1,436,354.
- near --lat 48.11 --lon -1.68 --radius 10 --min-pop 5000 -> Rennes 0.91 km first.
- audit-codes 01120 75056 99999 -> merged (into 01262 Montluel), current, unknown.

## Verdict
ship
