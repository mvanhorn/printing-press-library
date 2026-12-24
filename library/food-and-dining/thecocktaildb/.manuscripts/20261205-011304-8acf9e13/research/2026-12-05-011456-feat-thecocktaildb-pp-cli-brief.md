# TheCocktailDB CLI Brief

## API Identity
- Domain: Crowd-sourced cocktail, drink, and ingredient database (thecocktaildb.com).
- Users: Home bartenders, recipe/food app developers, agents answering "what can I make" or "how do I make X".
- Data profile: Read-only JSON over GET. ~600+ drinks, ~490 ingredients, 11 categories, ~30 glasses, 3 alcoholic classes. Drink records carry up to 15 ingredient/measure pairs, instructions in 6 languages, tags, IBA classification, glass, thumbnail.
- Homepage: https://www.thecocktaildb.com (official docs at https://www.thecocktaildb.com/api.php)
- Data sources: none (single-service CLI)

## Reachability Risk
- Low. All V1 endpoints with the documented developer test key "1" return HTTP 200 JSON behind Cloudflare (probed 2026-12-05). No rate-limit headers observed.
- Test-key limits observed live: `filter.php?i=<ingredient>` returns only 1 result; `search.php?f=<letter>` caps at 25 results; `filter.php?c=` and `list.php?i=list` cap at 100. Multi-ingredient filter, popular, latest, randomselection are documented Premium-only and are dropped per lane policy.
- No-match shapes: `{"drinks":null}` for search/lookup, `{"drinks":"no data found"}` for filter (legacy string). The CLI must normalize both to an empty list.
- Probe-safe endpoint used: GET /list.php?a=list

## Top Workflows
1. "How do I make a <drink>?" -> search by name, print ingredients + measures + instructions + glass.
2. "What can I make with what I have?" -> local bar inventory matched against the synced catalog (the online multi-ingredient filter is Premium-only, so the local store is the only free path).
3. Browse by category / glass / alcoholic / non-alcoholic (mocktail) filters.
4. Ingredient lookup: description, type, ABV, whether alcoholic.
5. Random drink suggestion, optionally constrained (non-alcoholic, category) from the local store.

## Table Stakes
- Search by name, first letter, ingredient name; lookup drink by ID; lookup ingredient by ID; random; filter by ingredient/category/glass/alcoholic; list categories/glasses/ingredients/alcoholic values (all present in thecocktaildb npm/PyPI wrappers such as `thecocktaildb`, `cocktaildb-api`, and existing MCP cocktail servers).

## Data Layer
- Primary entities: drinks (full records with normalized ingredient rows), ingredients.
- Sync cursor: full refresh via first-letter sweep a-z, 0-9 (test key returns up to 25 per letter, ~440 drinks).
- FTS/search: drink name, tags, ingredients, instructions.

## Product Thesis
- Name: thecocktaildb-pp-cli
- Why it should exist: wrappers just mirror endpoints. This CLI normalizes the 15 flat ingredient/measure columns into a real ingredients list, hides the null/"no data found" quirks, and adds a local catalog so agents can answer "what can I make", "what am I one ingredient away from", and offline full-text search that the free API cannot.

## Build Priorities
1. Endpoint-mirror commands for all free V1 endpoints with normalized output.
2. `sync` into SQLite + offline `search`.
3. `makeable` / `missing-one` against a local bar inventory; `shopping-list` for a set of drinks.
4. `recipe` pretty view with ingredient+measure pairs and optional servings scaling.

## Reachability Gate
- Decision: PASS
- Probe: GET /list.php?a=list -> HTTP 200
