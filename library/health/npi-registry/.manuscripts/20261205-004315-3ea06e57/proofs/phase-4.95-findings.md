# Phase 4.95 local code review: npi-registry-pp-cli

Review path: direct subagent dispatch (read-only reviewer over hand-written code in internal/cli, internal/npi, internal/client).
Decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

Verified correct by the reviewer: Luhn check digit math, Errors-envelope handling (never cached, re-checked on cache read), parameterized SQL in listSnapshots, nil-safe db.Close.

| # | Severity | Finding | Fix | Verified |
|---|---|---|---|---|
| 1 | high | --cache-ttl 0 served cache forever (roster, summary, flatten) | lookupNPIs: cache only when ttl > 0 and fresh | roster --cache-ttl 0 twice: live, live |
| 2 | high | skip > 1000 clamped by registry, pages repeated | registryMaxSkip cap, dedupe, stop on page with no new NPIs, honest note | match --max-scan-pages 13: 1100 scanned, cap note |
| 3 | high | roster --max ignored failed live lookups | count Attempted, not Source==live | code + go test |
| 4 | medium | summary exit codes (all invalid=5, all missing=0) | 2 / 3 / classified API error | exit 2 and 3 observed |
| 5 | medium | stale cache past --max shown as current | skipped-max with snapshot age | code |
| 6 | medium | flatten/licenses fetched before rejecting invalid NPI | requireValidNPIs before any request | licenses exit 2, no request |
| 7 | low | --name overwrote --first | only fill first when empty | query.first=Jon |
| 8 | low | uncached reported as not found | "is not in the local cache" | code |
| 9 | low | roster line numbers were record indexes | csv FieldPos | TestParseRosterLinesAndHeaders |
| 10 | low | "NPI Number" header read as data | header aliases, error on header without npi column | TestParseRosterLinesAndHeaders |
| 11 | low | blank criteria scored as matches | skip empty normalized criteria | TestScoreIgnoresBlankCriteria |
| 12 | low | diff/summary rate limits exit 5 not 7 | classifyAPIErrorOnly | code |

Also fixed from the doc audit: providers licenses --cached now reports meta.source "local".

go vet, gofmt, go test ./internal/... all pass after fixes.

## PR review round 1 (Greptile, 7 findings, all fixed)

| # | Sev | Finding | Fix |
|---|---|---|---|
| 1 | P1 | roster --cache-ttl 0 past --max reported old snapshots as current | stale check treats ttl 0 as "needs fresh"; rows become skipped-max |
| 2 | P1 | --data-source local still called the registry (roster, diff) | roster local mode is cache-only, no requests; diff rejects local with exit 2 |
| 3 | P1 | NPI_REGISTRY_NO_LOCAL_DATA=1 still saved snapshots | no store is created and saveSnapshot writes nothing; nil-safe close |
| 4 | P2 | fresh lookups could reuse the 5-minute HTTP cache | fetchNPI uses GetNoCache; the no-cache path also checks the Errors envelope |
| 5 | P2 | suite / ZIP+4 changes hidden in diff | practice_address compares Address2 and full postal code (TestDiffSeesSuiteChange) |
| 6 | P2 | --last dropped the first name from --name | first and last fill independently |
| 7 | P2 | registry alias matches scored 0 | records returned by a first-name search score 10 as registry alias matches (TestScoreRegistryAlias) |

Verified: go vet, go test ./... pass; live checks of each path; publish live gate re-minted (118 passed, 0 failed).
