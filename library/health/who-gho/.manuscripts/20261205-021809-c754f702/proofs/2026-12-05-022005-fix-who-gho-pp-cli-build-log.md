Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

# who-gho-pp-cli build log

## Built
- Shared helpers: internal/cli/gho_facts.go (OData filter builders with quote escaping, indicator-code validation, country name resolution via COUNTRY dimension, series selection preferring SEX_BTSX and the widest-coverage disaggregation, latest-per-country reducer, nearest-year lookup, paged fact reads at the API's 1000-row $top cap, 12-year default lookback).
- Absorbed: facts (friendly filters, registered via registerNovelCommand hook). Generated: indicators (promoted), dimensions list/values, data (promoted), sync/search framework.
- Transcendence: rank, compare, country (renamed from profile: framework collision), benchmark, describe, sex-gap, movers. All live data source, read-only.
- Tests: internal/cli/gho_facts_test.go (odata helpers, validation, sex normalization, series selection, ranking, comparison, movers with fallback, sex gaps, country matching, describe summary).

## Decisions
- GHO rejects $top > 1000 with HTTP 400; facts --limit is capped at 1000, describe pages with $skip.
- Full country tables can take 80s (MDG_0000000007); rank and sex-gap default to the last 12 years (--since, -1 for all).
- benchmark lists every World Bank income group because the API does not map countries to income groups.

## Deferred
- None. No skipped body fields (read-only GET API).

## Generator notes
- Novel feature named "profile" collides with the framework profile command; generate warned and skipped the stub, renamed to "country".
- Single-endpoint resource "indicators" is promoted to `indicators` (no `indicators list` subcommand), so manifest prose using `indicators list` had to be corrected.
