## Customer model

These personas are inferred from the brief's competitor features and user briefing, not from interviews.

**The household cook (plans and shops)**
- **Today (without this CLI):** Keeps the web app's meal planner, recipe pages and shopping list open. Picks dinners from memory and can't easily ask what the household hasn't had in a while.
- **Weekly ritual:** Plan the week, build the shopping list, shop and check items off.
- **Frustration:** Deciding what to cook without repeating the same few recipes.

**The nightly cook (cooks from the recipe page)**
- **Today (without this CLI):** Checks today's plan, opens the recipe, reads ingredients and steps, and adjusts servings on the page. Afterwards they may or may not record that they made it.
- **Weekly ritual:** "What are we cooking tonight?", then cook it, several times a week.
- **Frustration:** Getting from the plan to a scaled, usable recipe takes several screens. An agent or script can't scale at all, because the API has no scaling endpoint.

**The library keeper**
- **Today (without this CLI):** Pastes URLs into the importer, then opens each recipe to parse ingredients and tag it. Scrolls food and unit admin pages looking for near-duplicates.
- **Weekly ritual:** Import recipes found online, tidy them, merge duplicates.
- **Frustration:** Each import needs a multi-step cleanup, and the mess it leaves is hard to see across the library.

**The self-hoster**
- **Today (without this CLI):** Uses the admin page to create and download backups, or scripts several API calls with curl.
- **Weekly ritual:** Back up the instance and copy the file off the server.
- **Frustration:** Creating, fetching and pruning backups are separate steps.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description | Inline verdict |
|---|------|---------|-------------|---------|--------|------------------|----------------|
| 1 | Import pipeline | `import <url>` | Skip if the source URL is already in the library; otherwise import, parse ingredients and apply tags or categories | Library keeper | a, e | none | Keep. Tag writes must avoid the issue 8589 PATCH failure |
| 2 | Tonight card | `tonight` | Today's planned recipes with ingredients and steps, optionally scaled | Nightly cook | a | none | Keep |
| 3 | Recipe scaling | `scale <recipe> --servings N` | Scaled ingredient quantities | Nightly cook | b, e | none | Keep: deterministic arithmetic, no API equivalent |
| 4 | Cooked it | `made <recipe>` | Set last-made and add a timeline entry, with an optional note | Nightly cook | b, e | none | Keep |
| 5 | Rediscover | `rediscover` | Recipes not planned or made in N weeks, ranked by rating | Household cook | c | none | Keep |
| 6 | Duplicate finder | `dupes` | Colliding foods, units, organizers and recipe source URLs, with usage counts and suggested merges | Library keeper | a, c | Use to find likely duplicate records. Do NOT use it to find ingredients that lack a food or unit; use `unparsed`. | Keep: mechanical normalization only |
| 7 | Unparsed queue | `unparsed` | Recipes with ingredient lines not linked to a food, with line counts | Library keeper | c | Use to find recipes needing ingredient parsing. Do NOT use it for duplicate records; use `dupes`. | Keep |
| 8 | Backup now | `backup --output <dir> --keep N` | Create a backup, download it and prune old local copies | Self-hoster | a | none | Keep; needs an admin token and a write-flag annotation |
| 9 | Plan fill | `plan fill --days 7` | Fill empty dinner slots, avoiding recent repeats | Household cook | c | none | Borderline: overlaps server rules and random |
| 10 | Ingredient overlap | `plan overlap` | Suggest recipes sharing foods with the planned week | Household cook | c | none | Borderline: speculative |
| 11 | On-hand cooking | `cook --on-hand` | Suggestions from foods marked on hand | Household cook | b | none | Weak: variant of absorbed `cook` |
| 12 | Pantry toggle | `pantry add\|remove <food>` | Mark foods as on hand by name | Household cook | b | none | Weak: single record update |
| 13 | Where used | `where-used <food>` | Recipes containing a food | Library keeper | c | none | Weak: recipe list already filters by food |
| 14 | Aisle view | `shop by-label` | Shopping list grouped by label | Household cook | b | none | Weak: formatting of one response |
| 15 | Kitchen digest | `digest` | Week plan, open list items and new recipes together | Household cook | c | none | Weak: bundles existing views |

## Survivors and kills

### Survivors

All eight need hand-written code. Scores are my judgment; research backing is thin, since most evidence comes from the brief and the spec rather than from user complaints.

| # | Feature | Command | Persona served | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|----------------|-------|--------------|--------------|----------|------------------|
| 1 | Import and tidy | `import <url>` | Library keeper | 9/10 | hand-code | This uses synced `orgURL`, `POST /api/recipes/create/url`, `/api/parser/ingredients` and recipe update to produce one deduplicated, parsed recipe with no external dependencies. | Brief: Top Workflow 1; Build Priority 2 ("import pipeline") | none |
| 2 | Tonight card | `tonight` | Nightly cook | 8/10 | hand-code | This uses `GET /api/households/mealplans/today` and recipe detail to produce tonight's ingredients and steps with no external dependencies. | Brief: "nightly what are we cooking" ritual; Home Assistant `aiomealie` exposes today's plan | none |
| 3 | Recipe scaling | `scale <recipe> --servings N` | Nightly cook | 7/10 | hand-code | This uses recipe detail (`recipeServings`, ingredient `quantity`) to compute scaled quantities with no external dependencies. | Spec summary: no scaling endpoint and the web app scales client-side; User Vision: anything doable in the web app | none |
| 4 | Cooked it | `made <recipe>` | Nightly cook | 7/10 | hand-code | This uses `PATCH /api/recipes/{slug}/last-made` and `POST /api/recipes/timeline/events` to record a cooked meal by name with no external dependencies. | User Vision: web-app parity; both endpoints are in the spec | none |
| 5 | Rediscover | `rediscover --weeks N` | Household cook | 7/10 | hand-code | This joins synced recipes and ratings with meal plan history and timeline events in SQLite to rank neglected recipes with no external dependencies. | Brief: Product Thesis ("cross-recipe answers from a local store"); weekly planning ritual | none |
| 6 | Duplicate finder | `dupes` | Library keeper | 8/10 | hand-code | This compares normalized names, plurals, aliases and `orgURL` across synced records to list merge candidates with no external dependencies. | Brief: Top Workflow 5 (merge duplicates); test instance already holds 584 foods | Use to find likely duplicate records. Do NOT use it to find ingredients that lack a food or unit; use `unparsed`. |
| 7 | Unparsed queue | `unparsed` | Library keeper | 6/10 | hand-code | This scans synced recipe ingredients for lines without a linked food to produce a cleanup queue with no external dependencies. | Brief: Top Workflow 1 (parse ingredients); absorbed parse works one recipe at a time | Use to find recipes needing ingredient parsing. Do NOT use it for duplicate records; use `dupes`. |
| 8 | Backup and fetch | `backup --output <dir> --keep N` | Self-hoster | 6/10 | hand-code | This uses `POST` and `GET /api/admin/backups` plus the backup download to save a verified local copy and prune older ones with no external dependencies. | Brief: self-hoster persona; Top Workflow 5 (back up) | none |

Notes for implementation:
- **Sibling kills, by survivor:**
  - `import`: `where-used`, which the list filter already covers.
  - `tonight`: `digest`, which bundles existing views.
  - `scale`: `shop by-label`, which is only formatting.
  - `made`: `pantry add|remove`, a single record update.
  - `rediscover`: `plan fill`, which overlaps server-side selection.
  - `dupes` and `unparsed`: `where-used`.
  - `backup`: `digest`.
- **Weekly use:** all eight pass on the inferred rituals. `unparsed`, `dupes` and `backup` are the least certain.
- **Scaling:** lines with no quantity or unparsed text must be passed through and flagged, not guessed.
- **Destructive steps:** `dupes` should only suggest merges. `backup --keep` should prune local files only.

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| `plan fill` | Server meal plan rules and random already choose meals, and history-aware picks can come from `rediscover`. | `rediscover` |
| `plan overlap` | No research shows demand, and usefulness of shared-ingredient ranking is hard to verify. | `rediscover` |
| `cook --on-hand` | It is a flag on the absorbed `cook` command rather than a separate feature. | `rediscover` |
| `pantry add\|remove` | It is a thin update of one food record. | `made` |
| `where-used` | It renames a filtered recipe list call. | `dupes` |
| `shop by-label` | It only reformats one shopping list response. | `tonight` |
| `digest` | It bundles views that already exist and resolves no specific frustration. | `tonight` |