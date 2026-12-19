# Veille CLI shipcheck (Phase 4)

Command: `cli-printing-press shipcheck --dir $CLI_WORK_DIR --spec research/veille-spec.json --research-dir $API_RUN_DIR --no-live-check`
(`--no-live-check`: no Veille key is available to this agent; the user runs the live matrix.)

## Run 1 -> FAIL (6/7 legs)
- validate-narrative: `signup ... --phone` "unknown flag" — the leg used the stale
  `build/stage/bin/veille-pp-cli` from generation time (scaffold signup had no --phone).
  Fix: rebuilt `build/stage/bin/veille-pp-cli` and `veille-pp-mcp` by hand. No source change.

## Run 2 -> PASS (7/7 legs)
| leg | result |
|---|---|
| verify | PASS, 38/38 (100%), 0 critical |
| validate-narrative | PASS (10 narrative commands, full examples) |
| dogfood | PASS (WARN: generated dead flag `maxAge`, generated dead helper `retainCLIQueryParams`); novel features 7/7 |
| workflow-verify | PASS |
| apify-audit | PASS |
| verify-skill | PASS |
| scorecard | 86/100, Grade A (Cache Freshness 3/10, MCP Token Efficiency 7/10, Vision 7/10, Dead Code 4/5) |

Verify pass rate: 100% before and after. Scorecard: 86 (first run also 86).

## Behavioral sample (local mock server, no Veille call)
Every novel command was run against a local mock of the 11 endpoints with an isolated HOME:
signup (block on threat 90/VPN + IP/phone country mismatch; allow + reuse on second run),
clean (7 rows -> 6 unique, 1 malformed never sent, verdict CSVs keep original columns,
second run 0 credits by reuse; --max-credits refusal), kyb (semicolon CSV, VIES name
match/mismatch, invalid VAT fail, 400 answer -> review + fetch_failures), batch (dedupe,
malformed skipped, --out JSONL resume skips all on rerun), asn (roll-up, --emit ips/asns,
--from), recheck (--dry-run plan, diff run, empty store exit 0), spend (per endpoint/kind,
credits saved, run-out date), preflight (dedupe/invalid/reuse pricing, quota, rate limit),
wait (job result filed as a check), request (--param, --params -), typed commands feed
the ledger, --is-async and veille-jobs run uncached. `go test ./...` passes.

## Verdict: ship
All ship-threshold conditions hold. Remaining scorecard gaps are polish items.

## Run 3 (after phases 14-17 fixes, /simplify and polish), 2026-12-07

Command: cli-printing-press shipcheck --dir $CLI_WORK_DIR --spec $SPEC --research-dir $API_RUN_DIR --no-live-check (stage binaries rebuilt by hand first).

```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         19.413s
  validate-narrative  PASS    0         686ms
  dogfood           PASS    0         1.45s
  workflow-verify   PASS    0         13ms
  apify-audit       PASS    0         25ms
  verify-skill      PASS    0         3.719s
  scorecard         PASS    0         546ms

Verdict: PASS (7/7 legs passed)
```

verify 38/38 (100%, mock), scorecard 87/100 Grade A (Dead Code 5/5), dogfood PASS (no dead flags or helpers), verify-skill and validate-narrative PASS. Live check off: the live matrix is the user's run (phase 18).

## Run 4 (after fixes for live matrix 2026-12-07-101302: 131/144), 2026-12-07

```
Shipcheck Summary
=================
  LEG               RESULT  EXIT      ELAPSED
  verify            PASS    0         20.378s
  validate-narrative  PASS    0         785ms
  dogfood           PASS    0         1.421s
  workflow-verify   PASS    0         13ms
  apify-audit       PASS    0         25ms
  verify-skill      PASS    0         3.762s
  scorecard         PASS    0         549ms

Verdict: PASS (7/7 legs passed)
```

Fixes: batch/clean/kyb/preflight first examples are file-free and their caps cover the calls; recheck dry run states its plan (action, would) when nothing is due; two bounded retries under the dogfood matrix for 429/5xx; vat vat and kyb/batch happy paths use IE6388047V because Veille returns HTTP 500 for FR40303265045 (API side). verify 38/38, scorecard 87/100.
