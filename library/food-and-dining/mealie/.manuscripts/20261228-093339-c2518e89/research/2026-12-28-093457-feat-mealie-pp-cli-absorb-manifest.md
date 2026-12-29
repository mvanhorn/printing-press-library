# Mealie CLI Absorb Manifest

Sources: rldiao/mealie-mcp-server, timo-reymann/mealie-mcp-server, djwmarcx/better-mealie-mcp, mdlopresti/mealie-mcp, jez500/mealie-cli, gloos/mealie-cli, joostlek/python-mealie (Home Assistant), the Mealie OpenAPI spec (v3.33.0).

Generated endpoint names below are provisional until generation.

## Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | List, search and filter recipes | rldiao get_recipes | (generated endpoint) recipes list | queryFilter, pagination, --json, --select |
| 2 | Recipe detail | all | (generated endpoint) recipes get | compact and agent output |
| 3 | Create, update, patch, delete, duplicate | all | (generated endpoint) recipes crud | --dry-run, typed exit codes |
| 4 | Import from URL, bulk URLs, HTML/JSON, zip, image (AI), test scrape | djwmarcx | (generated endpoint) recipes create | covers every import path |
| 5 | Images, assets, last-made | rldiao | (generated endpoint) recipes media | file upload |
| 6 | Exports, bulk export, cookbook and recipe PDF | djwmarcx | (generated endpoint) recipes exports | scriptable |
| 7 | Bulk tag, categorize, settings, delete | djwmarcx | (generated endpoint) recipes bulk-actions | --dry-run |
| 8 | Comments, ratings, favorites, timeline, share links | djwmarcx, aiomealie | (generated endpoint) comments, users, recipes timeline, shared | full coverage |
| 9 | Meal plan CRUD, today, random, reorder, rules, iCal | rldiao, gloos | (generated endpoint) households mealplans | full coverage |
| 10 | Shopping list and item CRUD, bulk, recipe add/remove, label settings | rldiao | (generated endpoint) households shopping | full coverage |
| 11 | Cookbooks | djwmarcx | (generated endpoint) households cookbooks | full coverage |
| 12 | Categories, tags, tools with merge and empty | timo-reymann | (generated endpoint) organizers | full coverage |
| 13 | Foods, units, labels with merge and seed | timo-reymann | (generated endpoint) foods, units, groups | full coverage |
| 14 | Ingredient parser | mdlopresti | (generated endpoint) parser | pipe friendly |
| 15 | Households, groups, members, preferences, statistics, invitations | aiomealie | (generated endpoint) households, groups | full coverage |
| 16 | Webhooks, notifications, recipe actions | djwmarcx | (generated endpoint) households | full coverage |
| 17 | Users, password, avatar, API tokens | djwmarcx | (generated endpoint) users | full coverage |
| 18 | Admin: users, households, groups, backups, maintenance, email, AI providers | djwmarcx | (generated endpoint) admin | full coverage |
| 19 | Public explore | djwmarcx | (generated endpoint) explore | full coverage |
| 20 | Migrations from other apps, reports | djwmarcx | (generated endpoint) groups | full coverage |
| 21 | Offline mirror, full-text search, SQL | jez500 | (behavior in mealie-pp-cli sync) local SQLite store with search and sql | works offline |
| 22 | Add shopping item by name or free text | gloos | mealie-pp-cli shopping add | list name instead of UUID, parsed quantity |
| 23 | Check or uncheck items by name | gloos, mdlopresti | mealie-pp-cli shopping check | no UUIDs; --undo to uncheck |
| 24 | Clear checked items | mdlopresti | mealie-pp-cli shopping clear-checked | --dry-run |
| 25 | Plan a meal by recipe name | gloos | mealie-pp-cli plan add | name resolution |
| 26 | Week view including empty days | jez500 | mealie-pp-cli plan week | ordered by day |
| 27 | Week to one shopping list | jez500, mdlopresti | mealie-pp-cli plan shopping-list | merged ingredients; --list writes to Mealie |
| 28 | Cook from ingredients on hand, by name | jez500, timo-reymann | mealie-pp-cli cook | uses Mealie's suggestions endpoint |
| 29 | Recipes missing tags, categories or image | jez500 | mealie-pp-cli recipes untagged | cleanup queue |
| 30 | Set categories, tags, tools by name | timo-reymann | mealie-pp-cli recipes organize | resolves or creates organizers; guards issue 8589 |
| 31 | Append a recipe note | rldiao | mealie-pp-cli recipes note | keeps existing notes |
| 32 | Parse and apply structured ingredients | timo-reymann, mdlopresti | mealie-pp-cli recipes parse-ingredients | preview by default |

## Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Import and tidy | recipes ingest <url> | 9/10 | hand-code | Skips known source URLs, imports, parses ingredients, applies organizers | Brief workflow 1 | none |
| 2 | Tonight card | tonight | 8/10 | hand-code | Today's plan joined with recipe ingredients and steps | Brief ritual; aiomealie today's plan | none |
| 3 | Duplicate finder | dupes | 8/10 | hand-code | Normalized names, plurals, aliases and source URLs across synced records | Brief workflow 5 | Use to find likely duplicate records. Do NOT use it to find ingredients that lack a food or unit; use 'unparsed'. |
| 4 | Recipe scaling | scale <recipe> --servings N | 7/10 | hand-code | Scales ingredient quantities; unparsed lines passed through and flagged | No scaling endpoint; web app scales client-side | none |
| 5 | Cooked it | made <recipe> | 7/10 | hand-code | Sets last-made and adds a timeline entry | User vision: web-app parity | none |
| 6 | Rediscover | rediscover --weeks N | 7/10 | hand-code | Ranks recipes not planned or made recently, from plan and timeline history | Brief product thesis | none |
| 7 | Unparsed queue | unparsed | 6/10 | hand-code | Lists ingredient lines with no linked food across the library | Brief workflow 1 | Use to find recipes needing ingredient parsing. Do NOT use it for duplicate records; use 'dupes'. |
| 8 | Backup and fetch | backup --output <dir> --keep N | 6/10 | hand-code | Creates a backup, downloads it, prunes old local copies only | Brief self-hoster persona | none |

## Risks
- Generated multipart uploads (images, assets, zip, AI import, migrations, backup upload, avatars) need checking after generation; hand-code any the generator cannot emit.
- AI import needs an AI provider configured in Mealie.
- Recipe tag/category writes may hit Mealie issue 8589 on v3.33.0.
- No stubs planned.
