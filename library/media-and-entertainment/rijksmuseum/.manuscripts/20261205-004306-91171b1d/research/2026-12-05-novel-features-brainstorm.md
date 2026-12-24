## Customer model

Persona 1: Femke, an art-history master's student writing a thesis on Dutch Golden Age printmaking

Today (without this CLI): She uses the Rijksmuseum website's search UI, opens each object page in a tab and copies the object number, title, maker, date and dimensions into a spreadsheet by hand. She has tried data.rijksmuseum.nl, but search returns a page of bare PIDs, and each record is deeply nested Linked Art JSON-LD that she cannot read quickly. She cannot easily say how many prints Rembrandt made per decade in the collection, or list every work by one maker as one table.

Weekly ritual: She queries a maker or technique (etching, engraving) for a date range, picks 20 to 60 objects, records their details and image links, and writes footnote citations for her chapter draft.

Frustration: Turning a search result into readable rows with maker, title, date and object number. Every PID needs a separate click or request, and then she copies the fields by hand.

Persona 2: Dev, a backend developer building an "art of the day" feature for a museum-themed app and for agents

Today (without this CLI): He found the old keyed npm wrappers dead (legacy API) and the community MCP servers usable only inside an agent host. To get a usable row he has to write the search-then-resolve fan-out himself and parse Linked Art paths (produced_by.part[].carried_out_by, shows -> VisualItem, subject_of -> access_point).

Weekly ritual: He pulls batches of objects by type or set with imageAvailable=true, flattens them to JSON, checks the image URLs and rights, and loads them into his app's fixtures or an agent's context.

Frustration: Search returns only PIDs, so every useful query needs N extra resolver calls plus JSON-LD flattening before he has data he can use.

Persona 3: Ingrid, a frame-TV and wallpaper hobbyist

Today (without this CLI): She browses the website for landscapes and still lifes, downloads images one at a time, and only then finds out that many are too small or portrait-oriented for her 3840x2160 landscape frame TV.

Weekly ritual: Every weekend she refreshes her frame's rotation with 10 to 30 new public-domain paintings that match a theme (a painter, seascapes, flowers).

Frustration: She cannot filter by real pixel size or orientation before downloading. She does that by trial and error, one image at a time.

Persona 4: Joris, a digital-humanities researcher who works with collection statistics

Today (without this CLI): He wants rough distributions, such as works by type or by decade for a maker or material. The API has no facets or aggregation endpoint, so he would have to page and resolve thousands of records.

Weekly ritual: He checks how a slice of the collection is spread across time or type before choosing a corpus, then pulls the hydrated rows for the slice he picks.

Frustration: Getting counts without downloading everything. partOf.totalItems exists on every search page, but nothing gathers it across buckets.

## Candidates (pre-cut)

1. Hydrated result rows
   - Command: `rijksmuseum-pp-cli collection rows --creator "Rembrandt van Rijn" --type print --limit 50 --concurrency 8`
   - Description: Runs collection search with every documented filter, then resolves each PID with bounded concurrency into a flat row (PID, object number, title, makers, date, type, image URL, rights, web URL). Follows pageToken until --limit. Upserts the rows into the local store.
   - Persona: Femke, Dev
   - Source: (a) Persona-driven, (b) Service-specific content patterns (search returns PIDs only)
   - Long Description: "Use this command to get readable rows for a filtered search across many objects. Do NOT use this command for all works by one maker resolved from a maker PID; use 'maker works' instead."
   - Inline checks: no LLM, no external service, read-only, keyless. About 120 LoC. Verifiable: SK-C-5 resolves to The Night Watch.

2. Maker works
   - Command: `rijksmuseum-pp-cli maker works 2103429 --sort date --limit 100`
   - Description: Resolves a maker (Person PID, or a name), takes the preferred name, runs a creator search, hydrates the results into rows sorted by production date, and prints a header with birth and death years.
   - Persona: Femke, Joris
   - Source: (a) Persona-driven (brief Top Workflow 4), (c) Cross-entity local queries (Person + HumanMadeObject)
   - Long Description: "Use this command to list every work by one maker given a maker PID or name. Do NOT use this command for multi-filter searches that are not anchored on a maker; use 'collection rows' instead."
   - Inline checks: pass. About 90 LoC on top of the rows hydrator.

3. Date or type histogram from totalItems
   - Command: `rijksmuseum-pp-cli collection histogram --creator "Rembrandt van Rijn" --by decade --from 1620 --to 1670`
   - Description: For each bucket, issues one search with a creationDate wildcard (for example 163*) or a --values list for type, material or technique. Reads partOf.totalItems and prints counts plus an ASCII bar. Never resolves PIDs.
   - Persona: Joris, Femke
   - Source: (b) Service-specific content patterns (wildcard creationDate, totalItems on every page)
   - Long Description: none
   - Inline checks: real API calls only, not a reimplementation (the API has no aggregation endpoint). About 100 LoC. Verifiable: bucket sums can be checked against an unbucketed totalItems.

4. Wallpaper picker with IIIF size and orientation filters
   - Command: `rijksmuseum-pp-cli collection wallpapers --creator "Jacob van Ruisdael" --type painting --min-width 3840 --orientation landscape --public-domain --limit 20 --out ./frame`
   - Description: Runs a search with imageAvailable=true and hydrates the results. Fetches each IIIF info.json (iiif.micr.io, keyless, already the image host in the brief) to get real pixel dimensions, then filters by minimum width, orientation and rights. Downloads the survivors at the requested size.
   - Persona: Ingrid, Dev
   - Source: (a) Persona-driven (brief Users: frame-TV and wallpaper hobbyists)
   - Long Description: "Use this command to find and download many images filtered by real pixel size, orientation, or rights. Do NOT use this command for the image of one known object; use 'object image' instead."
   - Inline checks: the IIIF host is free, public and in the brief. Writes only to a local --out directory, nothing remote. About 140 LoC.

5. Citation formatter
   - Command: `rijksmuseum-pp-cli object cite SK-C-5 --style chicago`
   - Description: Resolves an object and prints a formatted citation (maker, title, date, medium, dimensions, Rijksmuseum, object number, permalink) in chicago, mla or bibtex. Accepts several IDs or stdin.
   - Persona: Femke
   - Source: (a) Persona-driven (brief Users: art-history students)
   - Long Description: none
   - Inline checks: mechanical string templating, no LLM. About 80 LoC.

6. Related objects
   - Command: `rijksmuseum-pp-cli object related SK-C-5 --by maker,set --limit 20`
   - Description: Resolves an object, takes its maker PIDs and member_of set IDs, runs creator and memberOfSetId searches, removes the source object, hydrates the results, and tags each row with why it matched.
   - Persona: Femke, Dev
   - Source: (c) Cross-entity local queries
   - Long Description: "Use this command to find objects connected to one known object through a shared maker or set. Do NOT use this command to list a maker's full body of work; use 'maker works' instead."
   - Inline checks: pass. About 110 LoC.

7. Zero-hit probe
   - Command: `rijksmuseum-pp-cli collection probe "night watch"`
   - Description: When a title search returns 0, retries with each token, with description=, and with spaced or joined variants, then reports which filter and variant has hits.
   - Persona: Dev, Femke
   - Source: (b) Service-specific content patterns (brief: title=nightwatch returns 0, Nachtwacht returns 415)
   - Long Description: none
   - Inline checks: translating English to Dutch would need a dictionary or an LLM, so it is cut to mechanical variants only. Weak without translation.

8. Maker collaborators
   - Command: `rijksmuseum-pp-cli maker collaborators 2103429 --limit 200`
   - Description: Hydrates a maker's works and tallies the other Person PIDs in produced_by.part (engravers, publishers, "after" attributions), ranked by co-occurrence.
   - Persona: Femke, Joris
   - Source: (c) Cross-entity local queries
   - Long Description: none
   - Inline checks: heavy fan-out for prolific makers (thousands of prints). Hard to verify without domain expertise.

9. Batch object resolve from stdin
   - Command: `cat ids.txt | rijksmuseum-pp-cli object batch`
   - Description: Resolves many PIDs or object numbers into flat rows.
   - Persona: Dev
   - Source: (a) Persona-driven
   - Long Description: none
   - Inline checks: overlaps object get (absorbed) and collection rows.

10. Rights audit
    - Command: `rijksmuseum-pp-cli collection rights --type painting --limit 500`
    - Description: Hydrates a result set and tallies the rights statements.
    - Persona: Dev
    - Source: (b) Service-specific content patterns
    - Long Description: none
    - Inline checks: rarely needed on its own. Better as a filter.

11. Saved-query diff
    - Command: `rijksmuseum-pp-cli collection diff --name ruisdael`
    - Description: Compares a saved query's current PID set against the last local snapshot and lists objects added or removed.
    - Persona: Joris
    - Source: (c) Cross-entity local queries
    - Long Description: none
    - Inline checks: the collection changes slowly, so weekly use is speculative. Needs saved-query state.

12. Object compare
    - Command: `rijksmuseum-pp-cli object compare SK-C-5 SK-A-2344`
    - Description: Shows dates, dimensions, materials and makers of 2 to 4 objects side by side.
    - Persona: Femke
    - Source: (a) Persona-driven
    - Long Description: none
    - Inline checks: pass, but low pain.

13. Random art of the day
    - Command: `rijksmuseum-pp-cli collection random --type painting --image-available`
    - Description: Picks a random object by searching a random objectNumber wildcard prefix (pageTokens are opaque, so random page jumps are impossible).
    - Persona: Ingrid, Dev
    - Source: (b) Service-specific content patterns
    - Long Description: none
    - Inline checks: sampling is biased (the objectNumber prefix distribution is uneven). Unclear how to verify it.

14. IIIF presentation manifest builder
    - Command: `rijksmuseum-pp-cli object manifest SK-C-5`
    - Description: Emits a IIIF Presentation 3 manifest for an object from its resolved fields.
    - Persona: Dev
    - Source: (b) Service-specific content patterns
    - Long Description: none
    - Inline checks: niche. Sits close to synthesizing a document the API does not provide.

## Survivors and kills

Pass 3 answers per survivor:

collection rows
1. Weekly use: yes. Femke and Dev run filtered searches every week.
2. Wrapper or leverage: leverage. One command replaces 1 search plus N resolver calls plus JSON-LD flattening.
3. Transcendence: no existing tool returns hydrated rows from the keyless API in a terminal. r-huijts targets the legacy keyed API, and kintopp is MCP-first.
4. Sibling kill: absorbs object batch (#9) and rights audit (#10) as a --rights filter.
5. Buildability: hand-code.
6. Long description: valid. References maker works, which survives.

maker works
1. Weekly use: yes. A maker-centered thesis means maker lookups every week.
2. Wrapper or leverage: leverage. It joins Person resolve, creator search and hydration.
3. Transcendence: r-huijts get_artist_timeline needed an API key and returned no hydrated works.
4. Sibling kill: absorbs object compare (#12). Users compare within a maker's list.
5. Buildability: hand-code.
6. Long description: valid. References collection rows.

collection histogram
1. Weekly use: yes, for Joris's corpus scoping and Femke's period framing.
2. Wrapper or leverage: leverage. It fans out N count queries and needs zero resolves.
3. Transcendence: the API has no facets. No competitor gives counts by decade or type.
4. Sibling kill: absorbs the maker timeline idea (--creator plus --by decade).
5. Buildability: hand-code.
6. Long description: none needed.

collection wallpapers
1. Weekly use: yes, for Ingrid's weekend rotation refresh.
2. Wrapper or leverage: leverage. It joins search, resolve, IIIF info.json, filtering and download.
3. Transcendence: nothing in existing tools filters on real pixel size or orientation.
4. Sibling kill: absorbs random art of the day (#13). Shuffled output from wallpapers covers "something new" without biased sampling.
5. Buildability: hand-code.
6. Long description: valid. References object image (absorbed, exists).

object cite
1. Weekly use: yes, for Femke while drafting chapters.
2. Wrapper or leverage: moderate leverage. It needs a resolve plus maker-name resolution plus formatting, not just an endpoint rename.
3. Transcendence: no competitor produces citations.
4. Sibling kill: absorbs the IIIF manifest builder (#14) as the only other "format an object for an outside system" idea. The manifest is cut.
5. Buildability: hand-code.
6. Long description: none needed.

object related
1. Weekly use: plausible. Femke uses it when expanding from a seed object.
2. Wrapper or leverage: leverage. It chains resolve, multi-filter search, dedupe and hydration.
3. Transcendence: no tool walks from an object to its makers and sets and back.
4. Sibling kill: absorbs maker collaborators (#8) in its cheap form (shared maker).
5. Buildability: hand-code.
6. Long description: valid. References maker works.

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Hydrated result rows | `collection rows --creator "Rembrandt van Rijn" --type print --limit 50 --concurrency 8` | 10/10 (Fit 3, Pain 3, Build 2, Research 2) | hand-code | Uses GET /search/collection (all filters, pageToken) plus bounded GET /{id} fan-out to compute flat rows (PID, object number, title, makers, date, type, IIIF URL, rights, web URL) with no external dependencies. `// pp:data-source live`, and it upserts rows into the local store. | Brief Product Thesis ("search returns only opaque PIDs"), Build Priority 1 (--resolve), Top Workflow 1. r-huijts and kintopp offer only per-object detail tools. | Use this command to get readable rows for a filtered search across many objects. Do NOT use this command for all works by one maker resolved from a maker PID; use 'maker works' instead. |
| 2 | Maker works | `maker works 2103429 --sort date --limit 100` | 9/10 (Fit 3, Pain 3, Build 2, Research 1) | hand-code | Uses GET /{personId} for the preferred name and birth/death, then GET /search/collection?creator=<name> plus the shared hydrator, to compute a date-sorted works list with no external dependencies. `// pp:data-source live` | Brief Top Workflow 4 ("list their works via creator search"), Build Priority 4 (maker works). r-huijts get_artist_timeline (legacy keyed). | Use this command to list every work by one maker given a maker PID or name. Do NOT use this command for multi-filter searches that are not anchored on a maker; use 'collection rows' instead. |
| 3 | Bucketed counts | `collection histogram --creator "Rembrandt van Rijn" --by decade --from 1620 --to 1670` | 7/10 (Fit 2, Pain 2, Build 2, Research 1) | hand-code | Uses one GET /search/collection per bucket (creationDate wildcards like 163*, or --values for type, material or technique) and reads partOf.totalItems to compute counts and ASCII bars with no PID resolution and no external dependencies. `// pp:data-source live` | Brief API Identity (search response carries partOf.totalItems, creationDate supports * and ? wildcards). The API has no facet or aggregation endpoint. | none |
| 4 | Wallpaper picker | `collection wallpapers --creator "Jacob van Ruisdael" --type painting --min-width 3840 --orientation landscape --public-domain --limit 20 --out ./frame` | 8/10 (Fit 2, Pain 2, Build 2, Research 2) | hand-code | Uses GET /search/collection?imageAvailable=true, the shared hydrator, and IIIF info.json at iiif.micr.io (keyless image host named in the brief) to filter by real width, height and rights, then downloads IIIF size variants with no other dependencies. `// pp:data-source live` | Brief Users ("frame-TV / wallpaper hobbyists"), Top Workflow 3 (sized variants, download). r-huijts get_artwork_image and open_image_in_browser cover one image at a time only. | Use this command to find and download many images filtered by real pixel size, orientation, or rights. Do NOT use this command for the image of one known object; use 'object image' instead. |
| 5 | Citation formatter | `object cite SK-C-5 --style chicago` | 6/10 (Fit 2, Pain 2, Build 2, Research 0) | hand-code | Uses GET /search/collection?objectNumber= to find the PID, GET /{id} for the object, and GET /{makerId} for maker names to compute chicago, mla or bibtex strings with the permalink, with no external dependencies. Accepts multiple IDs or stdin. `// pp:data-source live` | Brief Users ("art-history students", "digital humanities people"). Top Workflow 2 lists the exact fields a citation needs (titles, makers, dates, dimensions, materials, web URL). | none |
| 6 | Related objects | `object related SK-C-5 --by maker,set --limit 20` | 6/10 (Fit 2, Pain 1, Build 2, Research 1) | hand-code | Uses GET /{id} to read produced_by makers and member_of sets, then GET /search/collection with creator= and memberOfSetId=, dedupe, and the shared hydrator to compute rows tagged with match reason, with no external dependencies. `// pp:data-source live` | Brief API Identity (member_of sets, produced_by makers on HumanMadeObject). r-huijts get_user_sets shows demand for set-based browsing. | Use this command to find objects connected to one known object through a shared maker or set. Do NOT use this command to list a maker's full body of work; use 'maker works' instead. |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| Zero-hit probe (`collection probe`) | The real fix (English to Dutch title translation) needs a dictionary or an LLM. The mechanical token and description retries are thin and work better as a stderr hint on zero results. | collection rows |
| Maker collaborators (`maker collaborators`) | Fan-out over thousands of prints for prolific makers is expensive, and the output is hard to verify without domain expertise. The cheap shared-maker form is covered. | object related |
| Batch object resolve (`object batch`) | Duplicates absorbed object get plus the collection rows hydrator. Stdin multi-ID input becomes a flag on object get rather than a new command. | collection rows |
| Rights audit (`collection rights`) | Rarely a standalone task. It is more useful as a --rights or --public-domain filter. | collection wallpapers |
| Saved-query diff (`collection diff`) | The collection changes slowly, so weekly use is speculative. Needs saved-query snapshot state. Fails the weekly-use test. | collection rows |
| Object compare (`object compare`) | Low pain, no research evidence. Side-by-side rows from a maker or search listing already cover it. | maker works |
| Random art of the day (`collection random`) | pageTokens are opaque, so objectNumber-prefix sampling is biased and cannot be verified. | collection wallpapers |
| IIIF manifest builder (`object manifest`) | Niche. It synthesizes a document the API does not serve, close to a reimplementation. | object cite |