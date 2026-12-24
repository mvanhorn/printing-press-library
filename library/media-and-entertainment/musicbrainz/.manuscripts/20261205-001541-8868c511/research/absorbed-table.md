### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Search artists | zas/mcp-musicbrainz search_artist; musicbrainzngs search_artists | (generated endpoint) artist search | Lucene query, limit/offset, --select, rate-limited |
| 2 | Search releases | musicbrainzngs search_releases; cyanheads search_releases | (generated endpoint) release search | same |
| 3 | Search release groups | musicbrainzngs search_release_groups | (generated endpoint) release-group search | same |
| 4 | Search recordings | musicbrainzngs search_recordings | (generated endpoint) recording search | same |
| 5 | Search labels | zas/mcp-musicbrainz search_label | (generated endpoint) label search | same |
| 6 | Search works | cyanheads search_works | (generated endpoint) work search | same |
| 7 | Search areas/events/places/instruments/series | musicbrainzngs search_* | (generated endpoint) area search, event search, place search, instrument search, series search | same |
| 8 | Lookup any entity by MBID with inc= | musicbrainzngs get_*_by_id; musicbrainz-api lookup | (generated endpoint) artist get, release get, release-group get, recording get, label get, work get, area get, event get, place get, instrument get, series get, url get, genre get | --inc passthrough incl. *-rels |
| 9 | Browse linked entities with paging | musicbrainzngs browse_*; musicbrainz-api browse | (generated endpoint) artist list, release list, release-group list, recording list, label list, work list, event list, place list | --artist/--label/--release filters, --type/--status, limit<=100 |
| 10 | ISRC lookup | cyanheads resolve ISRC; musicbrainzngs get_recordings_by_isrc | (generated endpoint) isrc get | returns recordings list |
| 11 | ISWC lookup | cyanheads resolve ISWC; musicbrainzngs get_works_by_iswc | (generated endpoint) iswc get | returns works list |
| 12 | Disc ID / TOC lookup | musicbrainzngs get_releases_by_discid | (generated endpoint) discid get | fuzzy TOC, cdstubs |
| 13 | URL by resource lookup | musicbrainz-api lookupUrl | (generated endpoint) url lookup | map Spotify/Discogs/Wikidata URL to MB entity |
| 14 | Genre list | musicbrainz-api; ws/2 genre/all | (generated endpoint) genre all | full genre vocabulary |
| 15 | Rate-limit + UA compliance | musicbrainz-api throttling; musicbrainzngs set_useragent | (behavior in musicbrainz-pp-cli doctor) client-side 1 req/s limiter, 503 retry, descriptive User-Agent | agents cannot accidentally get IP-blocked |
| 16 | Cover art lookup | cyanheads fetch cover art; musicbrainzngs Cover Art Archive | musicbrainz-pp-cli cover | Cover Art Archive JSON image list for a release/release-group |
