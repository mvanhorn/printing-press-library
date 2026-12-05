# U.S. Treasury Fiscal Data CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted the recommended shipping scope with lane limits: read-only commands only; nothing needing paid plans, credentials, or keys (none exist for this API, so nothing was dropped). No stubs.

Sources: jsconiers/treasury-fiscaldata-mcp (Python FastMCP, 10 tools), QuantGeekDev/fiscal-data-mcp (TS demo MCP), lzinga/us-gov-open-data-mcp (multi-source MCP), fiscaldata-treasury-api and fiscaldataapi (PyPI).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Generic query of any endpoint (fields/filter/sort/pagination) | jsconiers query_dataset; fiscaldata-treasury-api | (generated endpoint) one typed command per table (186 tables across 54 dataset resources) | Named commands, typed flags, --all page walking, --select/--csv/--agent |
| 2 | API status | jsconiers fiscaldata_status | us-treasury-fiscaldata-pp-cli doctor | Health + cache report |
| 3 | List datasets | jsconiers list_datasets | (generated endpoint) catalog | Full metadata incl. date coverage, row counts, field definitions |
| 4 | Current debt | jsconiers current_debt | (generated endpoint) debt-to-the-penny | --sort=-record_date --page-size 1 |
| 5 | Debt over a range | jsconiers debt_to_penny | (generated endpoint) debt-to-the-penny | --filter record_date:gte:..., syncable |
| 6 | Average interest rates | jsconiers avg_interest_rates | (generated endpoint) average-interest-rates-treasury-securities | syncable, offline search |
| 7 | Interest expense | jsconiers interest_expense | (generated endpoint) interest-expense-debt-outstanding | |
| 8 | MTS table 1 | jsconiers monthly_treasury_statement | (generated endpoint) monthly-treasury-statement mts-table-1 | all 18 MTS tables |
| 9 | Exchange rates | jsconiers exchange_rates | (generated endpoint) treasury-reporting-rates-exchange rates-of-exchange | syncable |
| 10 | Auction results | jsconiers treasury_auctions | (generated endpoint) treasury-securities-auctions-data auctions-query | plus upcoming auctions, buybacks |
| 11 | DataFrame/tabular export | fiscaldataapi | (behavior in us-treasury-fiscaldata-pp-cli debt-to-the-penny) --csv / --json | |
| 12 | Offline search over synced data | framework | us-treasury-fiscaldata-pp-cli search | FTS over synced tables |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Debt change between dates | debt change --from <date> [--to <date>] | 10/10 | hand-code | Two date-snapped debt_to_penny reads (latest record_date <= date) with parsed amounts and absolute/percent delta | Use this command for total public debt outstanding on or between dates. Do NOT use it for the statutory limit or headroom; use 'debt limit' instead. |
| 2 | FX rate as-of date | fx rate <country-currency> --as-of <date> [--amount N] | 10/10 | hand-code | Encodes the quarterly as-of rule plus currency label matching and conversion | none |
| 3 | TGA cash balance | cash balance [--on <date>] [--days N] | 8/10 | hand-code | Hides the DTS account_type label and computes day-over-day change | Use this command for Treasury General Account cash. Do NOT use it for debt-limit headroom; use 'debt limit' instead. |
| 4 | Debt-limit headroom | debt limit [--on <date>] | 7/10 | hand-code | Headroom is not an API field; computed from DTS debt_subject_to_limit rows | Use this command for the statutory debt limit and remaining headroom. Do NOT use it for total public debt outstanding; use 'debt change' instead. |
| 5 | Fiscal YTD deficit vs prior year | deficit ytd [--fy <year>] | 8/10 | hand-code | October fiscal-year alignment, same-span prior-year sum from MTS table 1 sections | none |
| 6 | Table field dictionary | catalog fields <table> | 10/10 | hand-code | Field names, labels, types and definitions from the metadata catalog, resolving table path or command name, prevents the bare 404 on bad filter fields | none |

Hand-code commitment: 6 of 6 novel features are hand-code; 0 spec-emits.
