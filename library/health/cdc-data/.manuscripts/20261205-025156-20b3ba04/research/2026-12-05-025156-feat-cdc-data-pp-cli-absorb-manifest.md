# cdc-data absorb manifest

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2: accepted the recommended shipping scope, read-only, keyless. No stubs.

Tools surveyed: sodapy (Python, archived; github.com/xmunoz/sodapy), RSocrata (R; github.com/Chicago/RSocrata), soda-js (npm; github.com/socrata/soda-js), Socrata Discovery API docs. No CDC-specific MCP server or CLI found.

## Absorb Manifest
### Absorbed
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Catalog search by text/category/tag | sodapy datasets(), RSocrata ls.socrata | cdc-data-pp-cli datasets | Scoped to data.cdc.gov by default, paged, --json/--select |
| 2 | List domain categories | Discovery API | cdc-data-pp-cli categories | Counts per category |
| 3 | List domain tags | Discovery API | cdc-data-pp-cli tags | Counts per tag |
| 4 | Dataset metadata + columns | sodapy get_metadata | cdc-data-pp-cli views | Agent-shaped, --select columns |
| 5 | Query rows with SoQL | sodapy get, RSocrata read.socrata | cdc-data-pp-cli rows | Named flags for each SoQL clause, CSV/table output |
| 6 | Full-text row search ($q) | sodapy get(q=) | (behavior in cdc-data-pp-cli rows) --text flag | |
| 7 | Paging all rows | sodapy get_all | (behavior in cdc-data-pp-cli rows) --limit/--offset/--all | |
| 8 | Offline catalog search | none | cdc-data-pp-cli sync then search | FTS5 over synced catalog |

### Transcendence
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Overdose trend and state ranking (9/10) | overdose | hand-code | VSRR xkb8-kh2a indicator semantics, 12-month-ending series, YoY math and state ranking from 2 SoQL calls | Use this command for drug overdose death counts and trends by state. Do NOT use this command for COVID-19 mortality; use 'covid' instead. Do NOT use it for county health risk measures; use 'places' instead. |
| 2 | NNDSS weekly disease signal (9/10) | nndss | hand-code | Relabels m1-m4 of x9gk-5huc, finds latest MMWR week, flags current week above 52-week max and YTD change | none |
| 3 | Dataset value profile (8/10) | values | hand-code | Joins views metadata with SoQL group/min/max aggregates to show valid filter values | Use this command to discover a dataset's actual values and ranges before writing a filter. Do NOT use this command just for column names or descriptions; use 'views' instead. |
| 4 | PLACES county health card (8/10) | places | hand-code | Pivots long-format swc5-untb rows into a county card and ranks the county within its state per measure | Use this command for county-level health risk and outcome measures such as obesity, diabetes and smoking. Do NOT use this command for death counts; use 'overdose' or 'covid' instead. |
| 5 | Catalog freshness (7/10) | fresh | hand-code | Orders the catalog by data update, windows it, separates data refreshes from metadata edits | Use this command to see which CDC datasets changed data recently. Do NOT use this command to find datasets by topic; use 'datasets' instead. |
| 6 | COVID weekly deaths by state (7/10) | covid | hand-code | r8kw-7aab weekly grain, last N weeks, 4-week-over-4-week change in excess-death percentage | Use this command for weekly COVID-19 death counts and excess-death percentage by state. Do NOT use this command for overdose deaths; use 'overdose' instead. |
| 7 | Find datasets by column (6/10) | datasets with-column | hand-code | Local SQLite over synced catalog column arrays; the API cannot filter on columns | Use this command to find datasets by schema (column name or type). Do NOT use this command to find datasets by topic words; use 'datasets' instead. |

Killed: leading-causes (frozen 2017 data), weekly-deaths (frozen archive), covid-demo (frozen, thin), revisions (unverifiable), cite (thin), --check validator (flag), compare (wrapper), ask (LLM), stale-datasets (unreliable metadata). Curated dataset IDs verified live 2026-12-05: xkb8-kh2a, x9gk-5huc, swc5-untb, r8kw-7aab (plus 9bhg-hcku, bi63-dtpu, muzy-jte6 verified but not shipped as shortcuts).
