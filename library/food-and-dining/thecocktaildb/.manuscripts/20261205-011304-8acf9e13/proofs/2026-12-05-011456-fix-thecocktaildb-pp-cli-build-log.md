Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# Build log: thecocktaildb-pp-cli

Built:
- P0: internal/store/thecocktaildb_bar.go (bar_items table, ListResourceData); catalog stored as resource_type drinks in the generic resources table so framework search/sql see it.
- P0: internal/cli/thecocktaildb_catalog.go: client transport hook normalizing {"drinks":null} and {"drinks":"no data found"} to []; `catalog refresh` letter sweep (a-z, 0-9, 441 drinks on the free key); loadCatalog auto-refreshes when empty.
- P1: generated endpoint mirrors drinks search/get/random/filter, ingredients search/get, lists categories/glasses/ingredients/alcoholic, with semantic flag names (--name, --first-letter, --id, --ingredient, --alcoholic, --category, --glass).
- P2: bar (add/remove/list), makeable, unlock, pick, recipe, shopping-list. Pure logic in internal/cocktail with table tests.

Deferred / dropped: Premium-only endpoints (popular, latest, randomselection, multi-ingredient filter) dropped per lane policy, not stubbed.

Generator limitations found:
- Framework `sync` has no way to sweep a letter-indexed search endpoint; defaultSyncResources is empty for this spec, so `sync` is a no-op and the sync hint command names resources that cannot sync. Worked around with `catalog refresh`.
- generate --validate govulncheck gate failed under concurrent lanes: "wiping oversized build cache: unlinkat ~/.cache/printing-press/go-build/8c: directory not empty". The shared isolated GOCACHE wipe is guarded only by an in-process mutex, so parallel generator processes race. Workaround: export GOCACHE explicitly.
