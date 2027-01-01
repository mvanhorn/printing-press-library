# openbrewerydb-pp-cli build log

## Slice 1 (single session)
- Generated from hand-authored internal YAML spec (5 endpoints: breweries list/get/random/search/meta), auth none, cache enabled 168h, learn seeds for brewery types.
- Hand-built novel commands: near, crawl, pick (pp:data-source auto, live by_dist/meta paging with local fallback); changes, gaps, hotspots (pp:data-source local).
- Shared helper internal/cli/brewery_common.go (haversine, distance parsing, radius live/local, local store loader).
- Store extension: brewery_baseline table in internal/store/extras.go for `changes`.
- Tests: internal/cli/brewery_logic_test.go (haversine, distance parsing, crawl ordering, diff, gap reasons, grid cells). go test ./... green (1382 tests).
- Live acceptance: near Portland 1mi = 17 rows live and local, max distance 1.56 km <= 1.61 km; crawl Denver 4 stops with increasing cumulative distance; pick Asheville micro returns Asheville micro rows; full sync 12,753 rows; gaps/hotspots/changes verified against synced store including a simulated close/remove diff.
- Decision: `changes` uses a saved baseline (`--save-baseline`) instead of an implicit previous-sync snapshot, so sync stays generator-owned. research.json description updated to match.
- Completion gate: all 6 transcendence commands resolve as leaf commands; dogfood novel_features_check found == planned.
