### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search cocktail by name | cocktaildb (npm), cocktail-wrapper (PyPI), Cocktails MCP search tool, tamnd/cocktaildb-cli | (generated endpoint) drinks search | Normalized ingredient list, null/"no data found" -> empty, --json/--select |
| 2 | List cocktails by first letter | cocktaildb (npm), cocktail-wrapper | (behavior in thecocktaildb-pp-cli drinks search) --first-letter flag | Same normalized output |
| 3 | Search ingredient by name | cocktaildb (npm), cocktail-wrapper | (generated endpoint) ingredients search | Typed ABV/alcohol fields |
| 4 | Lookup cocktail by id | all wrappers, Cocktails MCP | (generated endpoint) drinks get | Full recipe, multi-language instructions |
| 5 | Lookup ingredient by id | cocktaildb (npm) | (generated endpoint) ingredients get | |
| 6 | Random cocktail | all wrappers, MCP | (generated endpoint) drinks random | |
| 7 | Filter by ingredient | all wrappers, MCP | (generated endpoint) drinks filter | Spaces auto-converted to underscores |
| 8 | Filter by alcoholic / non-alcoholic | cocktail-wrapper | (behavior in thecocktaildb-pp-cli drinks filter) --alcoholic | |
| 9 | Filter by category | cocktail-wrapper | (behavior in thecocktaildb-pp-cli drinks filter) --category | |
| 10 | Filter by glass | cocktail-wrapper glasses() | (behavior in thecocktaildb-pp-cli drinks filter) --glass | |
| 11 | List categories/glasses/ingredients/alcoholic values | cocktail-wrapper glasses()/ingredients() | (generated endpoint) lists get | One command, --kind flag |
| 12 | Offline catalog + full-text search | Apify cocktaildb scrapers (bulk dump) | thecocktaildb-pp-cli sync + search | Local SQLite, FTS over name/tags/ingredients |

Dropped (Premium-only / paid key, per lane policy): multi-ingredient filter, popular, latest, randomselection, full >100 list.
