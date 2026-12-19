# Rijksmuseum CLI Brief

## API Identity
- Domain: Rijksmuseum (Amsterdam) collection data services, the new keyless Linked Open Data API at data.rijksmuseum.nl (not the legacy keyed www.rijksmuseum.nl/api).
- Users: agents and researchers, art-history students, developers building art apps, frame-TV / wallpaper hobbyists, digital humanities people.
- Data profile: ~800k+ collection objects. Search returns Linked Art Search OrderedCollectionPage of PIDs (100 per page, pageToken cursor). Each PID resolves to a Linked Art JSON-LD record (HumanMadeObject, VisualItem, Person, Group, Place, Type, Set) at https://data.rijksmuseum.nl/<id>. Images are IIIF (iiif.micr.io) URLs reachable via HumanMadeObject.shows -> VisualItem and via subject_of[].digitally_carried_by[].access_point. Makers are produced_by.part[].carried_out_by[] Person PIDs with notation names and VIAF/ULAN/Wikidata/RKD equivalents.
- Homepage: https://www.rijksmuseum.nl (docs at https://data.rijksmuseum.nl/docs/)
- Data sources: none (single-service CLI)

## Reachability Risk
- None. Live probes 2026-12-05: GET /search/collection?objectNumber=SK-C-5 -> 200 (1 item, 200107928); GET /200107928 -> 200 application/ld+json; GET /2103429 (Rembrandt) -> 200. No key, no auth. Note: title search is keyword match on actual titles: title=nightwatch returns 0, title=Nachtwacht returns 415. The CLI should surface this (hint to try Dutch / spaced terms).
- Probe-safe endpoint used: GET /search/collection?objectNumber=SK-C-5

## Top Workflows
1. Find objects by maker / type / material / date / title and get readable rows (object number, title, maker, date, image URL), not bare PIDs.
2. Resolve an object (by PID or object number like SK-C-5) into a flat summary: titles (en/nl), makers, dates, dimensions, materials, description, image IIIF URL, rights, web URL.
3. Get the image for an object: IIIF full URL, sized variants (IIIF Image API size param), optional download to disk.
4. Resolve a maker (Person) record: names, birth/death dates and places, external authority IDs (ULAN, VIAF, Wikidata, RKD), and list their works via creator search.
5. Paginate a full result set (pageToken) and cache it locally for offline search / export.

## Table Stakes
- Search with every documented filter (aboutActor, creator, creationDate with wildcards, description, imageAvailable, material, memberOfSetId, objectNumber wildcards, technique, title, type, pageToken).
- Resolve any PID (raw Linked Art JSON passthrough, _profile=la-framed option).
- Image URL extraction (competitors r-huijts/rijksmuseum-mcp and kintopp/rijksmuseum-mcp-plus offer image/artwork detail tools; most npm wrappers target the legacy keyed API).
- JSON output for agents, table output for humans.

## Data Layer
- Primary entities: objects (PID, object number, title, makers, date, type, image URL), makers (PID, name, dates, authority IDs).
- Sync cursor: search pageToken per saved query.
- FTS/search: local FTS over resolved object titles/descriptions/makers.

## Product Thesis
- Name: rijksmuseum-pp-cli
- Why it should exist: The new API is keyless but hostile to casual use: search returns only opaque PIDs and records are deeply nested Linked Art JSON-LD. Every existing community tool either targets the dead legacy keyed API or is an MCP server without a terminal surface. This CLI turns search + resolve into one hop with flat, readable rows, extracts images and makers, and caches records locally.

## Build Priorities
1. search (all filters) with --resolve to hydrate PIDs into flat summaries.
2. object get (PID or object number) -> flat summary + --raw passthrough.
3. image (IIIF URL, size variants, download).
4. maker get + maker works.
5. Local cache/sync + offline search.

## Reachability Gate
- Decision: PASS
- Evidence: GET https://data.rijksmuseum.nl/search/collection?objectNumber=SK-C-5 -> 200 (2026-12-05T08:49:41Z)

## Hosts used by the CLI
- data.rijksmuseum.nl (search + resolver API), id.rijksmuseum.nl (canonical PIDs and set IDs such as https://id.rijksmuseum.nl/260251), iiif.micr.io (IIIF Image API: info.json and sized images), www.rijksmuseum.nl (object web pages).
- Authority links read from Person records: vocab.getty.edu (ULAN), viaf.org (VIAF), www.wikidata.org (Wikidata), rkd.nl (RKD artists). Rights URLs: creativecommons.org.
