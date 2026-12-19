# TheMealDB CLI Brief

## API Identity
- Domain: open, crowd-sourced meal and recipe database (meals, ingredients with measures, categories, areas/cuisines, images).
- Users: (1) a home cook deciding dinner from what is in the fridge on weeknights; (2) a meal-planning AI assistant that must return exact measures and instructions without inventing them; (3) an app developer prototyping a recipe app against the free dev key and needing clean fixtures; (4) a cooking teacher assembling cuisine-themed lesson sets by area or category.
- Data profile: small and slow-moving. Live count 2026-12-05: 790 meals across a-z first-letter search (x has 0), 14 categories, 195 areas, 992 ingredients. Read-only JSON over GET.
- Homepage: https://www.themealdb.com/ (official docs https://www.themealdb.com/api.php, AGENTS.md, official OpenAPI 3.1 at /api/spec/openapi-v1.yaml)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. All v1 endpoints return 200 with the public development key "1" in the path (probed 2026-12-05). No rate-limit headers; Cloudflare DYNAMIC cache.
- Tier/permission hints from body: randomselection.php and latest.php return `{"meals":{"1":"Only For Patreon supporters sorry..."}}` with key 1. Multi-ingredient filter is premium. These are dropped (paid).
- Probe-safe endpoint used: GET /1/categories.php
- Quirks: no-match returns `{"meals":null}` (not 404). filter.php returns summaries only (idMeal, strMeal, strMealThumb, strArea, strCountry); some newer meals have strArea null and strCountry set; filter a=Belgian returns 0 while a=Belgium returns 7 (area filter accepts country names too). Ingredients are 20 numbered slot pairs strIngredientN/strMeasureN.

## Top Workflows
1. Find a recipe by name, then print the full recipe with paired ingredient/measure list and instructions.
2. "What can I cook with chicken, garlic and rice?" Multi-ingredient match is premium online; a local synced store answers it for free.
3. Browse by category or cuisine (area), then drill into a meal.
4. Random dinner idea, optionally constrained by category/area (local store).
5. Build a combined shopping list for several meals.

## Table Stakes (from the MCP servers: d-c2211/mealserver, Traves-Theberge/mealdb-mcp, brachaleah1/mcp_server_mealdb)
- search by name, search by first letter, lookup by id, random meal
- list categories (detailed), list areas, list ingredients
- filter by ingredient, category, area

## Data Layer
- Primary entities: meals (full records), ingredients, categories, areas.
- Sync cursor: none needed; full refresh via 26 first-letter searches (~790 meals) plus the three list endpoints and categories.php. dateModified per meal.
- FTS/search: meal name, instructions, tags, ingredients.

## Product Thesis
- Name: themealdb-pp-cli
- Why it should exist: no TheMealDB CLI exists; the MCP servers are thin endpoint mirrors. A local mirror of the whole (small) database unlocks the premium-only capabilities (multi-ingredient match, larger random selections) offline and free, plus pantry matching, shopping lists and clean recipe rendering for agents.

## Build Priorities
1. Spec-driven endpoint commands from the official OpenAPI v1 (minus premium endpoints), key defaulting to "1".
2. `sync` full local mirror + `recipe` pretty render with paired ingredients.
3. `pantry` / cook-with: rank local meals by ingredients you have and list what is missing.
4. `shopping-list` across meal IDs; `random` with local category/area filters; local FTS `search`.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://www.themealdb.com/api/json/v1/1/categories.php -> 200 (2026-12-05)
