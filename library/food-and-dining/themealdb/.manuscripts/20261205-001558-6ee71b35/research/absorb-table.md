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
