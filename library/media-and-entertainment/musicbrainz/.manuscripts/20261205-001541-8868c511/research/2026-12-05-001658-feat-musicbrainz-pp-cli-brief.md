# MusicBrainz CLI Brief

## API Identity
- Domain: open music metadata encyclopedia (artists, releases, release groups, recordings, works, labels, areas, events, places, series, instruments, genres, URLs) plus typed relationships between them.
- Users: music taggers (Picard/beets users), DJs and collectors, data engineers joining music catalogs, agents answering "who played on / what's the discography / which label" questions.
- Data profile: read-heavy, keyless JSON at https://musicbrainz.org/ws/2/ with `fmt=json`. Three request shapes: lookup `/<entity>/<mbid>?inc=...`, browse `/<entity>?<linked>=<mbid>&limit&offset`, search `/<entity>?query=<lucene>&limit&offset`. Non-MBID lookups: `/isrc/<isrc>`, `/iswc/<iswc>`, `/discid/<discid>`, `/url?resource=<url>`. `/genre/all`.
- Homepage: https://musicbrainz.org (docs at https://musicbrainz.org/doc/MusicBrainz_API, fetched 200).
- Data sources: none (single-service CLI).

## Reachability Risk
- Low. Live probe `GET /ws/2/artist/?query=radiohead&fmt=json&limit=2` returned 200 with a descriptive User-Agent; one earlier burst returned 503 (rate limiter). Docs (Rate_Limiting page): source IP limited to ~1 req/s average, 503 on overrun; a descriptive `User-Agent: app/version ( contact )` is mandatory. Responses carry `x-ratelimit-limit/remaining/reset` headers.
- CLI must enforce a 1 req/s client-side limiter, retry 503 with backoff, and always send a descriptive UA.

## Top Workflows
1. Search an artist by name, pick the MBID, then pull its discography (release groups filtered by type album/ep/single, website-style status filter).
2. Look up a release with recordings, media, labels and artist credits to get a full tracklist (tagging / catalog verification).
3. Resolve identifiers: ISRC -> recordings, ISWC -> works, URL (Spotify/Discogs/Wikidata link) -> MusicBrainz entity, disc ID -> releases.
4. Relationship walking: members of a band, collaborators, producers/engineers on a recording, covers of a work (artist-rels, recording-rels, work-rels).
5. Label catalog browse: all releases on a label, paged.

## Table Stakes
- Search all 12 searchable entity types with Lucene query syntax, limit/offset.
- Lookup any entity by MBID with `inc=` subqueries and relationship includes.
- Browse linked entities with paging (limit up to 100) and type/status filters.
- ISRC/ISWC/discid/url-by-resource lookups; genre list.
- (Competitors: musicbrainzngs on PyPI, musicbrainz-api on npm, beets/Picard taggers, several MusicBrainz MCP servers. None give a terminal-first, agent-native JSON CLI with rate-limit compliance built in and a local cache.)

## Data Layer
- Primary entities: artist, release-group, release, recording, label, work.
- Sync cursor: none (no change feed in ws/2); cache by MBID on lookup/browse.
- FTS/search: local FTS over cached artist/release/recording names so repeated agent questions do not re-hit a 1 req/s API.

## Product Thesis
- Name: musicbrainz-pp-cli
- Why it should exist: MusicBrainz is the canonical open music graph, but its API is three request shapes, a long `inc=` vocabulary, and a strict 1 req/s rule that naive agents violate and get IP-blocked. A CLI that bakes in the limiter, the UA, sane includes, and compound workflows (discography, tracklist, credits, identifier resolution) makes it safe and fast for agents.

## Build Priorities
1. Search + lookup + browse for all core entities, rate-limited and UA-compliant.
2. Identifier resolution: isrc, iswc, discid, url-by-resource.
3. Compound commands: discography, tracklist, credits/relationships, band members.
4. Local cache + FTS for repeated lookups.
