# Open Brewery DB CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended scope; read-only only; nothing dropped for keys/paid plans (API is keyless).

## Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List breweries with filters | breweries-cli breweries list | (generated endpoint) breweries list | client-side enum/per_page validation, --select, --csv |
| 2 | Get brewery by id | openbrewerydb-mcp brewery_detail | (generated endpoint) breweries get | clean 404 error instead of HTML |
| 3 | Random breweries | openbrewerydb-mcp random_breweries | (generated endpoint) breweries random | size validated (<=50) |
| 4 | Name search | openbrewerydb-mcp search_breweries | (generated endpoint) breweries search | paging, agent output |
| 5 | Metadata counts | breweries-cli breweries meta | (generated endpoint) breweries meta | same filters as list |
| 6 | Distance ordering | openbrewerydb-python by_dist | (behavior in openbrewerydb-pp-cli breweries list) --by-dist lat,lng | |
| 7 | By state/city/type/country tools | openbrewerydb-mcp | (behavior in openbrewerydb-pp-cli breweries list) filter flags | |
| 8 | Autocomplete | openbrewerydb-node | (behavior in openbrewerydb-pp-cli breweries search) upstream /autocomplete now redirects to /search | |
| 9 | Offline sync + search | framework | openbrewerydb-pp-cli sync / search | SQLite + FTS |

## Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Radius search with distances | near | hand-code | 10 | API by_dist has no radius or distance; we page and compute haversine | Use this command to find breweries within a fixed distance of a point, with distances shown and closed/planning hidden by default (--include-closed to show them). Do NOT use it for plain nearest-first ordering without a cutoff; use 'breweries list --by-dist' instead. For a multi-stop ordered route, use 'crawl'. |
| 2 | Brewery crawl planner | crawl | hand-code | 8 | Orders N stops by nearest neighbor with leg distances | Use this command to plan an ordered visit route of N breweries starting from a point. Distances are straight-line. Do NOT use it to list everything within a radius; use 'near' instead. |
| 3 | Constrained random pick | pick | hand-code | 7 | /random takes no filters; we sample random offsets from meta totals | Use this command to get random breweries that match filters. Open-only by default. Do NOT use it when no filters are needed; 'breweries random' is a single API call. |
| 4 | Snapshot changes | changes | hand-code | 6 | Diffs successive local syncs; dataset has no changelog | none |
| 5 | Data-quality gaps | gaps | hand-code | 6 | Field-completeness stats over the local store | none |
| 6 | Density hotspots | hotspots | hand-code | 5 | Geo-grid clustering over local coordinates | Use this command to find geographic clusters regardless of state or city boundaries. Do NOT use it for counts by state, country or type; use 'breweries meta' instead. |
