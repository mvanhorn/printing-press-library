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
