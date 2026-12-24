# MusicBrainz CLI Absorb Manifest

Accepted scope: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Read-only commands only; no credentialed features (OAuth tag/rating submission, private collections, user-tags/user-ratings dropped, not stubbed).

Sources: zas/mcp-musicbrainz, cyanheads/musicbrainz-mcp-server, Borewit/musicbrainz-api (npm), musicbrainzngs (PyPI), tamnd/musicbrainz-cli.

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

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Discography | musicbrainz-pp-cli discography | hand-code | 9/10 | Resolves name, pages all release groups, filters primary+secondary types and status website-style, sorts by first release date | Use this command to list an artist's albums, EPs and singles. Do NOT use it for the tracks or editions of one album; use 'tracklist' instead. |
| 2 | Tracklist | musicbrainz-pp-cli tracklist | hand-code | 9/10 | One fixed-include release lookup flattened to disc/track/length/ISRC rows; release-group input picks an edition | Use this command for the track listing of one album edition. Do NOT use it for an artist's catalog; use 'discography' instead. Do NOT use it for per-track personnel; use 'credits' instead. |
| 3 | Credits | musicbrainz-pp-cli credits | hand-code | 9/10 | Merges release, recording and work relationship levels into one role table | Use this command for who performed on, produced, engineered or wrote a specific recording or release. Do NOT use it for a band's lineup over time; use 'members' instead. |
| 4 | Fuzzy recording match | musicbrainz-pp-cli match | hand-code | 8/10 | Fielded Lucene query re-ranked by duration delta and official status | Use this command when you only have free-text artist and title (plus optional duration or album). Do NOT use it when you hold an ISRC, ISWC, disc ID, MBID or URL; use 'resolve' instead. |
| 5 | Universal resolve | musicbrainz-pp-cli resolve | hand-code | 8/10 | Detects identifier type, routes to isrc/iswc/discid/url/MBID endpoints, one normalized schema, rate-limited batch via --stdin | Use this command when you already hold an identifier (ISRC, ISWC, disc ID, MBID or external URL). Do NOT use it for free-text artist/title lookups; use 'match' instead. Do NOT use it to get external IDs for a known MBID; use 'xref' instead. |
| 6 | Band members | musicbrainz-pp-cli members | hand-code | 8/10 | Filters artist-rels to backward member-of-band relations with dates and instruments | Use this command for the lineup of a group over time. Do NOT use it for who played on a specific track or album; use 'credits' instead. |
| 7 | Versions of a song | musicbrainz-pp-cli versions | hand-code | 7/10 | Chains recording -> work -> browse recordings of that work with cover/live flags | Use this command to find covers and other recordings of the same song. Do NOT use it for who wrote or performed one recording; use 'credits' instead. |
| 8 | External ID crosswalk | musicbrainz-pp-cli xref | hand-code | 7/10 | Parses url-rels into typed external IDs (wikidata, discogs, spotify, allmusic, bandcamp, official) | Use this command to get external IDs and links for an entity you already identified. Do NOT use it to turn an external URL into an MBID; use 'resolve' instead. |

Hand-code count: 9 (8 transcendence + cover). Stubs: none.
