Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.
- generator bug: Swagger 2.0 array query param with collectionFormat csv and array default is emitted in sync.go as a JSON array string (fields=["nom","code"]); API ignores it. Workaround: x-sync-params with csv strings on every list op.

## Built
- P0: generated store + sync for communes, departements, regions, epcis, communes-associees-deleguees (38,917 rows in ~45s live). Spec overlay adds limit param, fixes /regions/{code}/departements fields, x-pp-pagination none, x-sync-params fields per list op, x-cache 720h, x-learn region seeds.
- P1: all 13 endpoints as generated commands (communes, communes-associees-deleguees, epcis, departements, regions + child lists). Review gate: help/dry-run/json pass.
- P2 (hand-code, internal/cli): resolve (live, exact-first + ambiguity + St/Ste expansion), postcode-check (live, cached per CP), rank, rollup, near, audit-codes (local). Shared helpers in geo_common.go; table tests in geo_logic_test.go.
- near takes --lat/--lon or "lat,lon" because a bare negative longitude positional is parsed as a flag by cobra.

## Deferred
- None. No stubs.

## Generator limitations found
- Swagger 2.0 array query param (collectionFormat csv) with array default: sync.go emitted fields as a JSON array string, so the API ignored it and synced only nom,code. Workaround: x-sync-params csv string per list op.
- Swagger limitParam default 0 would make the API return [] (limit=0 means zero rows); removed default in overlay.

## Phase 4.8/4.9 review fixes
- Errors fixed: Saint-Denis recipe claim, --select example (generator global help + README/SKILL used non-default fields anciensCodes,associees,bbox), README config path (generator wrote geo-pp-cli), nonexistent `<resource> search` paths in auto_refresh.go freshness map and README/SKILL (generator bug).
- Warnings fixed: audit-codes description now says "with --dept"; 300+ rows; trigger phrase "communes within 20 km of a point"; "not offered by the API itself"; troubleshoot sync list includes departements,regions.
- Warnings left (generator boilerplate, accurate but generic): credential wording in README/AGENTS, placeholder literals in generic `which`/AGENTS sections, unaccented "Manage communes associees deleguees" resource description.
