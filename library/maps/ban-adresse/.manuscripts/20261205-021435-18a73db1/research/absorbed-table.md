### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Forward geocode one address | geopy BANFrance / BAN API /search | (generated endpoint) search search | JSON/--select, filters postcode/citycode/depcode/type/city, lat/lon bias, autocomplete toggle |
| 2 | Reverse geocode a coordinate | geopy BANFrance reverse | (generated endpoint) reverse reverse | type/index filters, --select, nearest-first |
| 3 | Batch geocode a CSV file | addok-geocode-stream csv / adresse.data.gouv.fr/csv tool | (generated endpoint) search csv | columns + postcode/citycode column mapping, result_columns selection |
| 4 | Batch reverse geocode a CSV | OSM talk-fr curl recipe | (generated endpoint) reverse csv | output CSV with result_* columns |
| 5 | Autocomplete partial input | BAN /search autocomplete=1 | (behavior in ban-adresse-pp-cli search search) --autocomplete 1 | typeahead from terminal |
| 6 | Service capabilities | Géoplateforme getCapabilities | (generated endpoint) capabilities get | list indexes, filters, limits |
| 7 | Offline geocoding from cached results | atao/BAN-Geocoder offline mode | (behavior in ban-adresse-pp-cli search) local FTS over previously stored results | no re-download of BAN dump |
| 8 | Chunked bulk geocoding of large files | MTES-MCT bulk-geocoding-python-client / addok chunked example | ban-adresse-pp-cli batch geocode | splits under the 50 MB / 50 req/s limits, resumes |

Dropped from scope: /async/projects* (create/start/abort/reset async batch projects are mutating project lifecycle calls; read-only lane policy).
