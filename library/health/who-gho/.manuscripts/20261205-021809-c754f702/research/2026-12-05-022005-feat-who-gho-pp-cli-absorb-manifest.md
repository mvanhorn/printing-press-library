# WHO GHO CLI Absorb Manifest

Source tools: cyanheads/who-gho-mcp-server (TypeScript MCP, 6 tools), fccoelho/ghoclient (Python), rgho (CRAN R), tamnd/whogho-cli (Go CLI, 0 stars), uh-joan/who-mcp-server (npm MCP).

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List/browse all indicators | cyanheads who_list_indicators, rgho | (generated endpoint) indicators list | OData $filter/$orderby/$top/$skip passthrough, --json/--csv, synced to SQLite |
| 2 | Search indicators by keyword | cyanheads who_search_indicators, ghoclient search_indicators | who-gho-pp-cli search | Offline FTS over synced indicators |
| 3 | List dimensions | cyanheads who_list_dimensions, rgho | (generated endpoint) dimensions list | Agent-shaped output, synced |
| 4 | List dimension values (with parent filter) | cyanheads who_list_dimension_values, rgho get_gho_values | (generated endpoint) dimensions values | Positional dimension code, --filter "ParentCode eq 'EUR'" |
| 5 | Raw indicator data with OData options | rgho get_gho_data, ghoclient get_data | (generated endpoint) data get | $filter/$orderby/$select/$top/$skip |
| 6 | Query indicator data with country/region/income/year/sex/dim filters | cyanheads who_query_indicator_data | who-gho-pp-cli facts | Friendly --country (ISO3, comma list) --region --spatial-type --year --from --to --sex --dim1/--dim2/--dim3 compiled to OData; trimmed rows |
| 7 | Indicator metadata (dimension types) | cyanheads who_get_indicator_metadata | (behavior in who-gho-pp-cli describe) dimension types and values summarized from live rows | Shows actual dim values, year range and coverage, not just type names |
| 8 | CSV / DataFrame export | rgho, ghoclient | (behavior in who-gho-pp-cli facts) --csv | Any command exports CSV |
| 9 | Region and income-group code lists | docs Example 8, cyanheads | (generated endpoint) dimensions values | REGION / WORLDBANKINCOMEGROUP via positional code |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Latest-value country ranking | rank | 10/10 | hand-code | Reduces each country to its latest year and filters by WHO region in one command; no competitor ranks | Use this command to order many countries by their latest value on one indicator. Do NOT use this command for a few named countries over time; use 'compare' instead. Do NOT use it for change between two years; use 'movers' instead. |
| 2 | Multi-country side-by-side | compare | 9/10 | hand-code | Pivots year-by-country with change over the window; competitors return long rows only | Use this command to put named countries side by side on one indicator across years. Do NOT use this command for one country across many indicators; use 'country' instead. Do NOT use it to rank all countries; use 'rank' instead. |
| 3 | Country health profile | country | 8/10 | hand-code | Joins N indicator tables for one country with indicator names from the local store | Use this command for one country across several indicators. Do NOT use this command to compare several countries; use 'compare' instead. |
| 4 | Region, income-group and global benchmark | benchmark | 7/10 | hand-code | Pulls the country, its WHO region, income group and GLOBAL rows for the same year and reports deltas | Use this command to place one country against its WHO region, income group and global figures. Do NOT use this command to order all countries; use 'rank' instead. |
| 5 | Indicator shape and coverage | describe | 7/10 | hand-code | Summarizes real dimension values, year range, Low/High presence and last update from one projected call; $metadata is 12 MB | none |
| 6 | Male/female gap | sex-gap | 6/10 | hand-code | Pairs SEX_MLE/SEX_FMLE rows per country at the latest shared year | none |
| 7 | Biggest movers between years | movers | 6/10 | hand-code | Two-year diff with nearest-year fallback per country | Use this command for change between two years. Do NOT use this command for the current level; use 'rank' instead. |

Stubs: none. Dropped: nothing required paid plans or keys (API is keyless and read-only).

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended scope: 9 absorbed + 7 transcendence, all read-only, 8 hand-code commands (facts + 7 novel).

Note: 'profile' renamed to 'country' because generate reported it shadows the framework 'profile' command.
