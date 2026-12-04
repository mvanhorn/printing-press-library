Manifest transcendence rows: 6 planned, 6 built.

## Built
- Spec overlay (spec/make_overlay.py): 37 v1 endpoints, readable flags for one-letter wire keys (x-url-name), 2 endpoints and 2 eventstv params the official spec lacked, rate limit 0.5/s, learn seeds for 10 leagues.
- Key handling (generator fix-ups): env var THESPORTSDB_API_KEY (THESPORTSDB_APIKEY kept as fallback); premium key masked in dry-run, logs and errors (it sits in the URL path); env key never written to config.toml.
- internal/sportsdb: event/team parsing, Classify (final, no_score_yet, postponed, cancelled, abandoned, in_play, not_started), ResultFor, DiffEvents, Normalize, MatchTeams (no fuzzy matching). Table tests for every exported function.
- Novel commands: resolve, fixtures, settle, day, moved, tv-next. Fetched events and teams are saved to the local store (resources table) so later local reads see them.

## Verified live (free key)
- fixtures --team/--league, resolve (exact, local reuse, typo gives no match), settle --ids incl. unknown ID reported in fetch_failures, settle --data-source local, day, moved (faked kickoff change reported once), tv-next.

## Deferred / limits
- Generic `sync` picks odd source endpoints for some resources (events -> eventstv.php, players -> lookupcontracts.php); the novel commands save their own data instead.
- Generated `events day` etc. warn "no extractable ID field" so their rows are not cached; live output unaffected.
- moved does not report games that left the feed: free key lists only 1 upcoming league game.
- v2 premium endpoints (livescores) not included.
