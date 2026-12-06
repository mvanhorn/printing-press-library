# Nominatim CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted the recommended shipping scope: read-only commands only; nothing needs a paid plan or key, so nothing was dropped. No stubs.

Sources: geopy Nominatim geocoder, cyanheads/openstreetmap-mcp-server, tpp6me/osm-mcp-server, Nominatim API docs (Search, Reverse, Lookup, Details, Status), OSMF usage policy.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Free-form forward geocode | geopy geocode | nominatim-pp-cli geocode | --query, cached, 1 rps enforced, --agent/--select |
| 2 | Structured address geocode | geopy geocode(dict) | (behavior in nominatim-pp-cli geocode) --street/--city/--county/--state/--country/--postalcode/--amenity | Same flags in MCP |
| 3 | Country / viewbox / bounded / layer / featureType filters | geopy country_codes, viewbox | (behavior in nominatim-pp-cli geocode) --countrycodes --viewbox --bounded --layer --feature-type | |
| 4 | Reverse geocode with zoom | geopy reverse | nominatim-pp-cli reverse | Float lat/lon (negative-safe), --zoom, --layer |
| 5 | OSM id lookup | nominatim-js lookup | nominatim-pp-cli lookup | Up to 50 ids per call |
| 6 | Place details incl hierarchy/keywords/linked | Nominatim /details | nominatim-pp-cli details | --osmtype/--osmid or --place-id |
| 7 | Server status | Nominatim /status, OSM MCP | nominatim-pp-cli status | |
| 8 | Address/extra tags/name details/language | geopy addressdetails, language | (behavior in nominatim-pp-cli geocode) --addressdetails --extratags --namedetails --language | |
| 9 | Polygon GeoJSON | Nominatim polygon_geojson | (behavior in nominatim-pp-cli geocode) --polygon-geojson | |
| 10 | 1 rps rate limit | geopy RateLimiter | (behavior in nominatim-pp-cli geocode) client limiter capped at 1 rps on the public server | Enforced, not advisory |
| 11 | Custom server | geopy domain= | (behavior in nominatim-pp-cli doctor) NOMINATIM_BASE_URL / config base_url | Self-hosted instances |
| 12 | Response cache | OSMF policy | (behavior in nominatim-pp-cli geocode) on-disk response cache | Repeat lookups cost zero requests |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Resumable small-batch geocode | batch | hand-code | 10/10 | Cache-first serial geocoding at <=1 rps with per-row confidence (importance gap, place_rank) and a row cap on the public server; re-runs cost zero calls | Use this command to geocode a small list of addresses with resume and per-row match confidence. Do NOT use it for a single address; use 'geocode' instead. Capped on the public server; for larger files point NOMINATIM_BASE_URL at a self-hosted instance. |
| 2 | Distance between places/coords | distance | hand-code | 8/10 | Two cache-first resolutions plus haversine distance and bearing, which no endpoint offers | none |
| 3 | Caption-ready place label | where | hand-code | 8/10 | Parses signed/DMS coordinates and builds a label from the address hierarchy at a chosen level | Use this command to get a short human-readable place label for a coordinate. Do NOT use it when you need the full address object or a specific zoom/layer; use 'reverse' instead. |
| 4 | Instance freshness check | freshness | hand-code | 7/10 | Computes data age from /status and exits non-zero when stale, so cron can gate on it | Use this command to check whether a Nominatim instance's data is stale, with a script-friendly exit code. Do NOT use it for raw server status fields; use 'status' instead. |
| 5 | Cross-server diff | server-diff | hand-code | 6/10 | Compares two instances' answers by stable osm_type+osm_id with rank, importance and coordinate offsets | Use this command to compare how two Nominatim servers answer the same query. Do NOT use it for normal lookups; use 'geocode' instead. |

Hand-code count: 5. Spec-emits: 0. Stubs: none.
