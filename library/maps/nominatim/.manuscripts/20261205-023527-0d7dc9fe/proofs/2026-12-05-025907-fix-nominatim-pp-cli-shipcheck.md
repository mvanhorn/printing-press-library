# nominatim-pp-cli shipcheck

Command: cli-printing-press shipcheck --dir <working>/nominatim-pp-cli --spec <run>/research/nominatim-spec.yaml --research-dir <run>

| Leg | Result |
|---|---|
| verify | PASS (mock mode; 23/24 commands 3/3, distance 2/3) |
| validate-narrative | PASS |
| dogfood | PASS (novel features 5/5; WARN: 1 dead generator flag maxAge, 2 dead generator helpers) |
| workflow-verify | PASS (workflow-pass) |
| apify-audit | PASS |
| verify-skill | PASS |
| scorecard | PASS, 85/100 Grade A; live sample probe 5/5 |

Verdict: PASS (7/7 legs).

## Notes
- distance EXEC fails only under verify's mock server: the generic mock returns `[{"id":1,"name":"mock-item-1",...}]` for /search with no lat/lon, so distance correctly reports it cannot read coordinates. Live calls return lat/lon on every result (verified live: Eiffel Tower to Louvre 3.2 km E).
- Dead flag maxAge and dead helpers endpointPositionalArgs/retainCLIQueryParams are generator-emitted framework code with no store-reading command to use them; left as-is.

## Before/after
- Single shipcheck loop; no fixes needed after the first run.
- verify pass rate: 23/24 full-score commands. Scorecard 85.

Final ship recommendation: ship
