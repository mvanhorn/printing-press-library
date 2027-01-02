# TheMealDB CLI Absorb Manifest

Accepted: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Read-only scope; premium endpoints dropped (not stubbed). No stubs.

Sources: d-c2211/mealserver (Python MCP), Traves-Theberge/mealdb-mcp (TS MCP), brachaleah1/mcp_server_mealdb (Python MCP), official OpenAPI v1.

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search meals by name | mealserver search_meals / official v1 search.php?s | (generated endpoint) meals search | --json/--select, typed exit on no match |
| 2 | List meals by first letter | mealdb-mcp / v1 search.php?f | (generated endpoint) meals search (f flag) | same endpoint, letter flag |
| 3 | Lookup full meal by id | all three MCPs / v1 lookup.php | (generated endpoint) meals lookup | agent-shaped output |
| 4 | Random meal | all three MCPs / v1 random.php | (generated endpoint) meals random | |
| 5 | List detailed categories | mealserver / v1 categories.php | (generated endpoint) categories list | |
| 6 | List category/area/ingredient names | mealdb-mcp / v1 list.php | (generated endpoint) lists | |
| 7 | Filter by ingredient | all three MCPs / v1 filter.php?i | (generated endpoint) meals filter (i flag) | |
| 8 | Filter by category | mealdb-mcp / v1 filter.php?c | (generated endpoint) meals filter (c flag) | |
| 9 | Filter by area | mealdb-mcp / v1 filter.php?a | (generated endpoint) meals filter (a flag) | |
| 10 | Offline full-text search | none (framework) | themealdb-pp-cli search | FTS over synced meals |
| 11 | Local mirror | none (framework) | themealdb-pp-cli sync | whole DB offline |
Dropped (premium/paid, per lane policy): randomselection.php, latest.php, multi-ingredient filter (v2).

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Pantry match (10/10) | pantry --have chicken,garlic,rice --max-missing 2 | hand-code | Multi-ingredient match is premium online; local mirror ranks all meals by coverage and lists missing items | Use this command when you start from ingredients you already have. Do NOT use this command to find meals like a known meal; use 'similar' instead. Do NOT use it for a random suggestion; use 'pick' instead. |
| 2 | Recipe card (9/10) | recipe 52772 | hand-code | Zips 20 ingredient/measure slots, drops blanks, numbers steps, adds links; name fallback | Use this command to read one full recipe with paired ingredients and steps. Do NOT use this command to combine ingredients across several meals; use 'shopping-list' instead. |
| 3 | Shopping list (9/10) | shopping-list 52772 52959 --have salt,pepper | hand-code | Aggregates ingredients across meals with unit-aware summing | Use this command to combine ingredients for several meals. Do NOT use this command to view one recipe; use 'recipe' instead. |
| 4 | Constrained pick (8/10) | pick --area Thai --category Chicken --count 3 | hand-code | Premium randomselection replaced by local filtered sampling; area matches strArea or strCountry | Use this command for random suggestions with filters. Do NOT use this command to rank meals by ingredients you have; use 'pantry' instead. |
| 5 | Cuisine profile (7/10) | cuisine Moroccan | hand-code | Category mix and top ingredients per area need the full local store | Use this command for an overview of one cuisine. Do NOT use this command for random meals from that cuisine; use 'pick --area' instead. |
| 6 | Similar meals (6/10) | similar 52772 --limit 10 | hand-code | Jaccard ingredient overlap across every synced meal | Use this command when you start from a meal you like. Do NOT use this command when you start from ingredients; use 'pantry' instead. |
| 7 | Data quality report (6/10) | quality | hand-code | Whole-store checks for null area, slot gaps, missing measures/media, area-name mismatches | none |

Stubs: none.
