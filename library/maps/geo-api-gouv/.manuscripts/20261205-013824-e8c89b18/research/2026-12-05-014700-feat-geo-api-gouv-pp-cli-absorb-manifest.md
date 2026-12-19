# geo-api-gouv-pp-cli Absorb Manifest

## Absorb Manifest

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

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Exact-first name resolution with ambiguity flag (10/10) | resolve | hand-code | Re-ranks boost=population results by normalized exact-name match, flags ambiguity, adds EPCI/dept/region breadcrumb; batch via --stdin | Use this command to turn a free-text commune name into its INSEE code and hierarchy. Do NOT use it to check whether a postal code and city pair match; use 'postcode-check' instead. Do NOT use it for INSEE codes you already have; use 'audit-codes' instead. |
| 2 | Ranking within a territory (9/10) | rank | hand-code | Local SQL ORDER BY population/density/surface scoped by dept/region/EPCI; API has no sort or density | Use this command to list individual communes ordered by population, density or surface within a territory. Do NOT use it for totals and aggregates of a territory; use 'rollup' instead. |
| 3 | Postal code and commune validation (8/10) | postcode-check | hand-code | Per-CP cached lookup plus normalized name compare; ok / mismatch with candidates / unknown_cp | Use this command to check whether a postal code and city name belong together. Do NOT use it to look up a commune from a name alone; use 'resolve' instead. |
| 4 | Merged and obsolete INSEE code audit (8/10) | audit-codes | hand-code | Local join of communes with communes associées/déléguées via chefLieu; --dept lists missing current communes | Use this command to check a list of INSEE codes for merged, obsolete or missing communes. Do NOT use it for free-text names; use 'resolve' instead. |
| 5 | Radius and nearest communes (7/10) | near | hand-code | Haversine over synced commune centres with --radius, --min-pop, k-nearest fallback | none |
| 6 | Territory rollup (7/10) | rollup | hand-code | Local aggregates (count, population, surface, density, median, max/min) with EPCI population cross-check | Use this command for aggregate totals of a département, région or EPCI. Do NOT use it to list or order individual communes; use 'rank' instead. |

### Stubs
None.

### Gate decision
Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2: accepted recommended shipping scope (8 absorbed + 6 novel, all read-only, keyless, no stubs). Hand-code count 6: resolve, rank, postcode-check, audit-codes, near, rollup.
