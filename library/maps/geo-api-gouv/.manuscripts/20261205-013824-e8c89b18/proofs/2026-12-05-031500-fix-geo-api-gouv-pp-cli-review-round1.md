# Greptile review round 1 fixes (geo-api-gouv-pp-cli)

| # | Finding | Fix | Test | Live check |
|---|---------|-----|------|------------|
| 1 | audit-codes treated any database as a complete mirror | a code absent locally is unknown only after complete unscoped syncs of communes and communes-associees-deleguees (sync_state.last_attempt_complete); otherwise unverified with a note; --dept missing list needs a complete communes sync; rank/rollup/near warn on an incomplete mirror | TestClassifyInseeCodesIncompleteMirrorIsUnverified, TestGeoMirrorComplete | regions-only sync: 75056 unverified; full mirror: 75056 current, 01120 merged, 99999 unknown |
| 2 | array params exploded (fields=nom&fields=code) | csv on every CLI caller and MCP binding (explode=false) | TestArrayQueryParamIsCSV, TestNoExplodedFormArraysInGeneratedCallers, TestMCPArrayQueryParamIsCSV | dry-run: GET /communes?fields=nom%2Ccode |
| 3 | local reads kept the appended query in the path | splitLocalReadPath strips it, fields applied as projection on list and get, zone/type fail closed | TestSplitLocalReadPath, TestProjectLocalFields | local get 75056 --fields nom,population returns only those keys; local list --type fails with "use --data-source live" |
| 4 | near rounded before sort/limit | sort and limit on full precision, round for display only | TestNearestCommunesSortsOnFullPrecision | n/a |

Also: CHANGELOG.md trailing blank line trimmed so git diff --check passes.
go test: 1427 passed in 19 packages.
