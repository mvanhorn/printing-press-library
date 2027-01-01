# TheCocktailDB CLI Absorb Manifest

Accepted scope: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Read-only against the third-party API; Premium-only endpoints dropped, not stubbed.

Sources surveyed: cocktaildb (npm), the-cocktail-db (npm), cocktail-wrapper (PyPI), tamnd/cocktaildb-cli (Go), Cocktails MCP (Glama), Pipeworx cocktails MCP, Vinkius TheCocktailDB MCP, Apify cocktaildb scrapers.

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
| 12 | Offline catalog + full-text search | Apify cocktaildb scrapers (bulk dump) | thecocktaildb-pp-cli catalog refresh (letter sweep; framework search --type drinks reads it) | Local SQLite, FTS over name/tags/ingredients |

Dropped (Premium-only / paid key, per lane policy): multi-ingredient filter, popular, latest, randomselection, full >100 list.

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Data source | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------------|-------|------------------------|------------------|
| 1 | Bar inventory | thecocktaildb-pp-cli bar add/remove/list | hand-code | local | 9/10 | Free API has no user state; inventory is the input the Premium multi-filter would replace | none |
| 2 | What can I make | thecocktaildb-pp-cli makeable | hand-code | local | 9/10 | Local join of synced drink ingredients vs bar; filter.php?i returns 1 result on the free key and multi-filter is Premium | none |
| 3 | Best next bottle | thecocktaildb-pp-cli unlock | hand-code | local | 8/10 | Aggregates near-miss drinks across the whole synced catalog | none |
| 4 | Party shopping list | thecocktaildb-pp-cli shopping-list | hand-code | live | 7/10 | Combines several recipes, scales and sums parseable measures, subtracts the local bar | none |
| 5 | Scaled recipe card | thecocktaildb-pp-cli recipe | hand-code | live | 7/10 | Normalized ingredient/measure pairs, servings scaling, instruction language choice | Use this command to read or scale a drink's recipe for making it. Do NOT use this command for the raw API record or ID lookup fields; use 'drinks get' instead. |
| 6 | Constrained random pick | thecocktaildb-pp-cli pick | hand-code | local | 7/10 | random.php takes no filters; local store does | Use this command for a random drink matching filters or your bar. Do NOT use this command for an unconstrained live random drink; use 'drinks random' instead. |

Killed: missing-one (folded into makeable --missing), mocktails (drinks filter), iba, translate (recipe --lang), glassware, pairs, similar, tags, substitute, abv.
