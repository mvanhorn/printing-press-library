# API Géo (geo.api.gouv.fr) CLI Brief

## API Identity
- Domain: French administrative geography (communes, communes associées/déléguées, EPCI, départements, régions), run by Etalab / DINUM.
- Users: developers and agents building French address forms, data journalists, public-sector analysts, logistics and real-estate tools needing INSEE codes, postal codes, populations, boundaries.
- Data profile: ~35k communes, ~1.25k EPCI, 101 départements, 18 régions. Read-only, keyless, JSON or GeoJSON. Geometry: centre, mairie, bbox, contour.
- Homepage: https://geo.api.gouv.fr/ (official docs; Swagger 2.0 at https://geo.api.gouv.fr/definition.yml; source https://github.com/etalab/geo.api.gouv.fr)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. Live probes 2026-12-05 returned 200 for every path; 404 is plain text "Not Found" on unknown codes. No auth, no rate-limit headers observed. Official government service.

## Spec quirks (must patch)
- `limitParam` is defined but never referenced; live API honours `limit` on search endpoints. Add it.
- `/regions/{code}/departements` references `regionFieldsParam`; should be département fields.
- `boost=population` is the only documented boost value; without it `nom=Paris` returns "Parisot" first.

## Top Workflows
1. Resolve a place name to its INSEE code (with disambiguation by département/population).
2. Postal code to commune(s) and back (codes postaux are many-to-many with INSEE codes).
3. Reverse geocode lat/lon to commune + EPCI + département + région in one shot.
4. List communes of a département/EPCI/région, ranked by population, with GeoJSON export for mapping.
5. Fetch boundaries (contour/bbox) as GeoJSON for a commune/EPCI.

## Table Stakes (from community wrappers: geo-api-gouv-fr (PyPI), gouv-geo-api (npm), mcp-gouv-fr, mcp-commune-france, PHP geoapifr)
- Search communes by name/postal code/coords/code; get by code.
- Départements, régions, EPCI list/get and children.
- Fields selection, GeoJSON output.

## Data Layer
- Primary entities: communes, departements, regions, epcis.
- Sync cursor: full snapshot (small dataset); refresh on demand.
- FTS/search: accent-insensitive name search across communes offline.

## Product Thesis
- Name: geo-api-gouv-pp-cli
- Why: wrappers mirror endpoints only. This CLI adds exact-first name resolution (fixing the fuzzy "Paris → Parisot" default), one-shot hierarchy breadcrumbs, offline mirror with population ranking and density stats, and nearest-commune lookup, all agent-native JSON.

## Build Priorities
1. Full endpoint coverage with limit fixed.
2. resolve / where / postcode / breadcrumb transcendence commands.
3. sync + offline top/stats/near.

## Reachability Gate
- Decision: PASS (GET /regions 200, 2026-12-05)
