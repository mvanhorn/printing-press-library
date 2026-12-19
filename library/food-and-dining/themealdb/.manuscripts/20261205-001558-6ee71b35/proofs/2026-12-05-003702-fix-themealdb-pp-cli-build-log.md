Manifest transcendence rows: 7 planned, 7 built. Phase 3 will not pass until all 7 ship.

- P0: sync mirrors all meals via search.php?f=a..z (internal/cli/sync_mirror.go, hooked in syncResource); default sync resources areas,categories,ingredients,meals; storage ID overrides idMeal/idCategory/idIngredient/strArea. Live: 790 meals, 14 categories, 992 ingredients, 192 areas.
- P1: all 9 endpoint features are generated (meals search/lookup/random/filter, categories, areas, ingredients). Framework search/sync present.
- P2 built: recipe (auto), shopping-list (auto), pantry, pick, cuisine, similar, quality (local).
- Area matching expands demonym<->country via synced area list (Belgian -> Belgium).
- Unit tests: internal/cli/meal_logic_test.go (slot pairing, steps, matching, measures, aggregation, pantry ranking, area expansion).
