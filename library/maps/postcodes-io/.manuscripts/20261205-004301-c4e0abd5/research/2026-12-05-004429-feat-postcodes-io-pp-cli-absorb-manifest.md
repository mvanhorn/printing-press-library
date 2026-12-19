# postcodes.io CLI Absorb Manifest

Accepted under: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Scope: read-only commands only; no keys/paid plans needed (API is keyless). No stubs.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Lookup a postcode | postcodesio-client lookup / postcodes-io PyPI | (generated endpoint) postcodes lookup | --json/--select, typed exit 3 on 404 |
| 2 | Bulk postcode lookup (100/request) | postcodesio-client lookup(array) | (generated endpoint) postcodes bulk | --stdin, filter |
| 3 | Reverse geocode lon/lat | postcodesio-client lookup(lat,lon) | (generated endpoint) postcodes reverse | radius/limit/widesearch flags |
| 4 | Bulk reverse geocode | @stevegoossens/postcodes.io reverseGeocode bulk | (generated endpoint) postcodes bulk-reverse | stdin JSON |
| 5 | Validate postcode | postcodesio-client validate | (generated endpoint) postcodes validate | exit code reflects validity |
| 6 | Autocomplete partial postcode | postcodesio-client autocomplete | (generated endpoint) postcodes autocomplete | limit flag |
| 7 | Query/search postcodes | postcodes-io PyPI query | (generated endpoint) postcodes query | limit |
| 8 | Nearest postcodes to postcode | postcodesio-client near | (generated endpoint) postcodes nearest | radius/limit |
| 9 | Random postcode (optionally in outcode) | postcodes-io PyPI random | (generated endpoint) random postcode | outcode filter |
| 10 | Terminated postcode lookup | @stevegoossens/postcodes.io terminated | (generated endpoint) terminated-postcodes get | |
| 11 | Scottish postcode lookup | official OpenAPI | (generated endpoint) scotland get | |
| 12 | Outcode lookup | postcodesio-client outcode | (generated endpoint) outcodes get | |
| 13 | Outcode reverse geocode | postcodes.io docs | (generated endpoint) outcodes reverse | |
| 14 | Nearest outcodes | postcodes.io docs | (generated endpoint) outcodes nearest | |
| 15 | Place search by name | postcodes.io docs /places?q | (generated endpoint) places search | |
| 16 | Place lookup by code | official OpenAPI | (generated endpoint) places get | |
| 17 | Random place | official OpenAPI | (generated endpoint) random place | |
| 18 | Self-hosted base URL | postcodes-io PyPI base_url | (behavior in postcodes-io-pp-cli doctor) base URL override via config/env | point at self-hosted instance |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | CSV geography enrichment | postcodes-io-pp-cli enrich | 10/10 | hand-code | POST /postcodes (and geolocations for --lat-col/--lon-col) auto-chunked to 100; appends selected fields + pp_status per row in original order | Brief persona (CRM analyst macro), Build Priority 2 | Use this command to add geography columns to every row of a CSV. Do NOT use it to count rows per area; use 'rollup' instead. Do NOT use it for a single ad-hoc batch printed as JSON; use 'postcodes bulk' instead. |
| 2 | Postcode diagnosis | postcodes-io-pp-cli check | 10/10 | hand-code | Local format regex + validate + terminated_postcodes + autocomplete; classifies malformed/valid/terminated/unknown with suggestions | Brief persona (forms dev), Build Priority 3 | Use this command to explain why a postcode fails and what the user probably meant. Do NOT use it for a bare true/false validity check; use 'postcodes validate' instead. |
| 3 | Distance between two postcodes | postcodes-io-pp-cli distance | 9/10 | hand-code | One bulk lookup + local haversine + shared admin areas | Build Priority 4, Top Workflow 5 | Use this command for the distance between exactly two postcodes. Do NOT use it to rank one postcode against a list of locations; use 'closest' instead. |
| 4 | Closest from your own locations | postcodes-io-pp-cli closest | 8/10 | hand-code | Bulk geocode target + user list, rank by haversine, optional --within radius | Brief persona (dispatcher) | Use this command to rank your own list of locations by distance from a postcode. Do NOT use it to find nearby postcodes in the national dataset; use 'postcodes nearest' instead. |
| 5 | Admin-area rollup | postcodes-io-pp-cli rollup | 7/10 | hand-code | Bulk geocode list, count rows per chosen result field, report unmatched | Brief persona (civic-data researcher) | Use this command to count postcodes per administrative area. Do NOT use it to add per-row columns; use 'enrich' instead. |
| 6 | Place name to postcodes | postcodes-io-pp-cli locate | 7/10 | hand-code | /places?q best match -> /outcodes?lon&lat + /postcodes?lon&lat | Top Workflow 4 | Use this command to go from a town or village name to its postcodes and outcodes. Do NOT use it to list matching place names only; use 'places search' instead. |

Stubs: none. Dropped: none (nothing needs keys/paid plans).
