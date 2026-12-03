# PinClicks CLI Brief

## API Identity
- Domain: Pinterest SEO research (keyword volume, top-ranking pins, Pin Score, interest annotations, account explorer, rank tracking).
- Users: Pinterest bloggers / niche-site creators / Pinterest marketers. 2,000+ customers. Plans: Pin Pro $29/mo, Pin Plus $49/mo.
- Data profile: keywords (20M+ with Pinterest search volume, 11M+ interests, categories), top 25 pins per keyword with stats (saves, Pin Score, annotations), accounts (pins, boards, keyword rankings), tracked keyword rankings, tracked search-suggestion changes, saved pins / custom lists, flagged-pin alerts.
- Homepage: https://www.pinclicks.com/ (fetched 200); app https://app.pinclicks.com/ (redirects to /login, 200).

## Reachability Risk
- High. No official/public API, no SDKs on npm/PyPI/GitHub, no MCP server (web search 2026-12-02: only unrelated Apify Pinterest actors).
- app.pinclicks.com is Laravel + Livewire (`/livewire/livewire.min.js`, csrf-token meta, Vite `build/assets/app-*.js`). Livewire UIs exchange component snapshots via POST `/livewire/update` with server-rendered HTML; there may be no clean JSON surface. Auth = Laravel session cookie + XSRF-TOKEN.
- Mitigations to check in browser sniff: (1) Pin Trends Chrome extension and the "see search volume in Pinterest Trends" extension likely call JSON endpoints on app.pinclicks.com (best candidate replayable surface); (2) CSV exports (Keyword Explorer / Account Explorer exports, Pin Plus); (3) Livewire update replay as a last resort.
- Auth context: the operator is logged in on the operator's main machine; session syncs via a cookie-sync tool to agent Chrome on the automation host (a local CDP endpoint).

## Top Workflows
1. Keyword research: seed keyword -> related keywords + search volume + interests -> shortlist for pin titles/descriptions/boards.
2. Top Pins: keyword -> top 25 ranking pins with saves, Pin Score, and the most frequent annotations -> copy the winning annotations into new pins.
3. Account Explorer: competitor account -> its top pins, boards, ranking keywords.
4. Rank tracking: tracked keywords -> current positions for our pins over time (Site A / Example Account / Site C accounts).
5. Pin Stats / annotations in bulk for a list of pin URLs.

## Table Stakes
- Keyword search with volume, interests, category browse; Top Pins per keyword with stats and annotations; account lookup; tracked keyword rankings list; saved pins and lists; exports (CSV/JSON).

## Data Layer
- Primary entities: keyword (term, volume, category, interest flag), pin (id, url, saves, pin_score, annotations, account), account, ranking snapshot (keyword, pin, position, captured_at).
- Sync cursor: captured_at per snapshot (PinClicks has no change feed; history comes from our own repeated captures).
- FTS/search: keywords + annotations + pin titles/descriptions.

## User Vision
- the operator is logged into app.pinclicks.com on the operator's main machine; use that browser session (cookie-synced to the automation host) for discovery and live testing. No API key exists.

## Product Thesis
- Name: pinclicks-pp-cli
- Why it should exist: PinClicks is UI-only. A CLI gives agents (pinterest-content-agent, pinterest-board-creation, ad-campaigns) scriptable keyword volume, top-pin annotations, and rank history as JSON, plus a local snapshot store that turns one-off lookups into trend history and cross-keyword joins (e.g., annotation frequency across a whole board's keywords) the web UI can't do.

## Build Priorities
1. Auth via browser session cookie import (a cookie-sync tool/Chrome) + `doctor` that proves the session.
2. keywords search/related (volume, interests) and top-pins <keyword> (stats + annotations).
3. accounts <username> and rankings (tracked keywords).
4. Local SQLite snapshots + `annotations top` across keywords, `rank history`, exports.

## Reachability Gate
- Decision: PASS
- Evidence: GET /keyword-explorer anon=302 (302 to /login, auth required); GET /rankings with imported session cookie=200; probe-reachability standard_http.

## Hosts referenced
- User-owned domains whose pins are checked in top results: site-a.example, example-site.com, site-c.example.
- Pin Stats input is Pinterest pin URLs, e.g. https://www.pinterest.com/pin/191051209189753405/ (www.pinterest.com).
- User site URLs: https://example-site.com/ , https://site-a.example/ , https://site-c.example/
