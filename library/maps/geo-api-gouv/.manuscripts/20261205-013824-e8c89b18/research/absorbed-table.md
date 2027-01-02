### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search communes by name/postal code/coords/code/siren/EPCI/dept/region | geo-api-gouv-fr (PyPI), mcp-gouv-fr geo_ tools | (generated endpoint) communes list | --limit, --fields, GeoJSON, --select, --agent |
| 2 | Get commune by INSEE code | gouv-geo-api (npm) | (generated endpoint) communes get | typed 404 exit, geometry choice |
| 3 | Communes associées/déléguées search + get | geo-api-gouv-fr | (generated endpoint) communes-associees-deleguees list/get | type filter |
| 4 | EPCI search, get, communes of EPCI | mcp-commune-france | (generated endpoint) epcis list/get/communes | population, financement fields |
| 5 | Départements search, get, communes of département | all wrappers | (generated endpoint) departements list/get/communes | zone filter (metro/drom/com) |
| 6 | Régions search, get, départements of région | all wrappers | (generated endpoint) regions list/get/departements | |
| 7 | GeoJSON export of contours/centres | PHP geoapifr | (behavior in geo-api-gouv-pp-cli communes list) --format geojson --geometry contour | pipe to files for mapping |
| 8 | Offline mirror + full-text search | none | geo-api-gouv-pp-cli sync / search | works offline, SQL composable |
