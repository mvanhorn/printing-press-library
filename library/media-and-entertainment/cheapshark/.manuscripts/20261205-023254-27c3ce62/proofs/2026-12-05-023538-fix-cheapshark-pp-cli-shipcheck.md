# cheapshark-pp-cli shipcheck

Run 1: 6/7 legs (validate-narrative FAIL: staged binary predated hand edits; --store/--target reported unknown). Scorecard 89/100 Grade A.
Run 2 (after staged-binary refresh, no source change): 7/7 legs PASS. verify PASS, validate-narrative PASS (strict, full examples), dogfood PASS (5/5 novel features), workflow-verify PASS, verify-skill PASS, scorecard 89/100 Grade A, live sample probe 4/4.

Scorecard notes: Cache Freshness 5/10 (cache.enabled intentionally off: hourly-volatile deals, API blocks bulk refresh); Dead Code 3/5 (two generator helpers: endpointPositionalArgs, retainCLIQueryParams).

Behavioral samples (live, 2026-12-05): price "portal 2" -> Portal 2 gameID 36, Steam $9.99, low $0.99; verdict on the Portal 2 Steam deal -> ABOVE_LOW; compare 36 612 hades --by-store -> 3 rows + single-store totals; deals list --store steam,gog -> storeIDs 1 and 7 only; watch add/check/list/rm round trip with target hit and change-since-last-check.

Verdict: ship
