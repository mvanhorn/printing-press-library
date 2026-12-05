# BAN Adresse CLI Absorb Manifest

Spec: official Géoplateforme OpenAPI 3.1 (https://data.geopf.fr/geocodage/openapi.yaml), base URL https://data.geopf.fr/geocodage (successor of the deprecated api-adresse.data.gouv.fr host; legacy host reachable via base-URL override).

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Recommended scope accepted with read-only limits: async batch project endpoints (/async/projects*) dropped as mutating project lifecycle calls. No credentials needed. Absorbed row "offline lookup of cached results" dropped before acceptance: the API is query-only (no list/sync endpoint), so the local store adds nothing an agent can rely on; the novel commands work live.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Forward geocode one address | geopy BANFrance / BAN API /search | (generated endpoint) geocode search | JSON/--select, filters postcode/citycode/depcode/type/city, lat/lon bias |
| 2 | Reverse geocode a coordinate | geopy BANFrance reverse | (generated endpoint) reverse reverse | type/index filters, --select |
| 3 | Batch geocode a CSV file | adresse.data.gouv.fr/csv tool, addok-geocode-stream | (generated endpoint) geocode search-csv | columns + postcode/citycode column mapping |
| 4 | Batch reverse geocode a CSV | OSM talk-fr curl recipe | (generated endpoint) reverse reverse-csv | enriched CSV |
| 5 | Autocomplete partial input | BAN /search autocomplete=1 | (behavior in ban-adresse-pp-cli geocode search) --autocomplete flag | typeahead |
| 6 | Service capabilities | getCapabilities | (generated endpoint) capabilities get-capabilities | indexes, filters |
| 7 | Chunked bulk geocoding of large files | MTES-MCT bulk-geocoding-python-client, addok chunked example | ban-adresse-pp-cli batch geocode | splits large files into chunks, paces requests under 50 req/s, one merged output |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Address validation verdict | validate | 9/10 | hand-code | /search limit=2 turned into ok/ambiguous/low_score/imprecise from score, gap to second score, and match type; non-zero exit when not ok | Use this command to check one address. Do NOT use this command for a CSV file; use 'triage' instead. |
| 2 | Batch result triage | triage | 8/10 | hand-code | Splits a geocoded CSV by result_score, score gap, result_type, postcode mismatch and status into review buckets with a summary | Use this command to sort a CSV that is already geocoded. Do NOT use this command to geocode a file; use 'batch geocode' first. |
| 3 | Duplicate address finder | dedupe | 7/10 | hand-code | Geocodes a CSV via /search/csv and groups input rows resolving to the same BAN id above a score floor | Use this command to find rows that are the same place. Do NOT use this command to judge match quality; use 'triage' instead. |
| 4 | Address-vs-coordinate crosscheck | crosscheck | 6/10 | hand-code | Geocodes an address and computes haversine distance to a stored point, flagging mismatches beyond --max-m | none |

Hand-code count: 5 (batch geocode, validate, triage, dedupe, crosscheck). Spec-emits: 5 endpoint commands. Stubs: none.
