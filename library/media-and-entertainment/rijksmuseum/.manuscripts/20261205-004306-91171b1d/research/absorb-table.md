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
