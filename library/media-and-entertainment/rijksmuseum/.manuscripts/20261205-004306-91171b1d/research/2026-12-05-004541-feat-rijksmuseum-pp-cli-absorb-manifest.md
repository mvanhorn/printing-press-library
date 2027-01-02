# Rijksmuseum CLI Absorb Manifest

Gate decision: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Accepted recommended scope, read-only commands only, nothing needs keys/paid plans so nothing dropped. No stubs.

Sources: r-huijts/rijksmuseum-mcp (legacy keyed API, 6 tools), kintopp/rijksmuseum-mcp-plus (MCP + rijks-mcp CLI), Rijksmuseum data services docs (search, resolver, IIIF).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search collection by title/creator/type/material/technique/date/description/aboutActor/set/objectNumber/imageAvailable | r-huijts/rijksmuseum-mcp search_artwork; Rijksmuseum Search API docs | (generated endpoint) collection search | Keyless new API, every documented filter, pageToken pagination, --json/--select |
| 2 | Artwork details | r-huijts get_artwork_details | rijksmuseum-pp-cli object get | Flattens Linked Art JSON-LD into titles/makers/dates/dimensions/materials/description/image/rights; accepts PID or object number |
| 3 | High-resolution image | r-huijts get_artwork_image | rijksmuseum-pp-cli object image | IIIF URL with size variants and optional download to disk |
| 4 | Open image in browser | r-huijts open_image_in_browser | (behavior in rijksmuseum-pp-cli object image) --open flag | Prints URL by default, opens only on request |
| 5 | Artist info / timeline | r-huijts get_artist_timeline | rijksmuseum-pp-cli maker get | Birth/death dates and places, ULAN/VIAF/Wikidata/RKD IDs from the Person record |
| 6 | Resolve any Linked Data PID raw | Rijksmuseum Linked Data Resolver docs | (generated endpoint) entity get | Raw JSON-LD passthrough with _profile option |
| 7 | Sets (curated collections) membership search | r-huijts get_user_sets (legacy); docs memberOfSetId | (behavior in rijksmuseum-pp-cli collection search) --member-of-set-id | Works without API key on the new API |
| 8 | Terminal JSONL output for piping | kintopp rijks-mcp CLI | (behavior in rijksmuseum-pp-cli collection search) --json/--agent/--select | Agent-native output on every command |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Hydrated result rows (10/10) | collection rows | hand-code | Search returns only PIDs; bounded resolver fan-out + Linked Art flattening produces readable rows no tool offers on the keyless API | Use this command to get readable rows for a filtered search across many objects. Do NOT use this command for all works by one maker resolved from a maker PID; use 'maker works' instead. |
| 2 | Maker works (9/10) | maker works | hand-code | Joins Person resolve + creator search + hydration, date-sorted | Use this command to list every work by one maker given a maker PID or name. Do NOT use this command for multi-filter searches that are not anchored on a maker; use 'collection rows' instead. |
| 3 | Wallpaper picker (8/10) | collection wallpapers | hand-code | Joins search + resolve + IIIF info.json pixel dims + rights filter + download | Use this command to find and download many images filtered by real pixel size, orientation, or rights. Do NOT use this command for the image of one known object; use 'object image' instead. |
| 4 | Bucketed counts (7/10) | collection histogram | hand-code | API has no facets; fans out count-only searches using creationDate wildcards and partOf.totalItems | none |
| 5 | Citation formatter (6/10) | object cite | hand-code | Resolve object + makers and format chicago/mla/bibtex with permalink | none |
| 6 | Related objects (6/10) | object related | hand-code | Walks object -> makers/sets -> searches -> dedupe -> hydrated rows tagged by reason | Use this command to find objects connected to one known object through a shared maker or set. Do NOT use this command to list a maker's full body of work; use 'maker works' instead. |

Hand-code count: 6 novel + 3 absorbed hand-built (object get, object image, maker get). Spec-emits: collection search, entity get.
Stubs: none.
