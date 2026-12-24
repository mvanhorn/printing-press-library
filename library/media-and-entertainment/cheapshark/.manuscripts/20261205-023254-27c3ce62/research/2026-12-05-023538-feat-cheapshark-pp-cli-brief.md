# CheapShark CLI Brief

## API Identity
- Domain: PC game price comparison. CheapShark tracks current prices across ~35 digital stores (Steam, GOG, Fanatical, GreenManGaming, Humble, etc.).
- Users: deal hunters, PC gamers, agents answering "where is X cheapest right now", bargain-bin curators.
- Data profile: read-only, keyless, USD only, prices refreshed about hourly. Entities: deals (game x store), games (parent grouping by title), stores.
- Homepage: https://www.cheapshark.com/ (docs at https://apidocs.cheapshark.com/, a Postman documenter page; collection 530355/RWTspajP fetched to research/cheapshark-postman.json)
- Data sources: none (single-service CLI)

## Reachability Risk
- Low. Live probes 2026-12-05 returned 200 for /deals, /deals?id, /games (title, id, ids, steamAppID), /stores, /stores?lastChange.
- Requests without a User-Agent return HTTP 400. The CLI must send `cheapshark-pp-cli/<version>` (no personal contact info).
- Rate limiting: 429 with Retry-After, temporary ban. Docs warn that "excessive automated requests to build a cached catalog" lead to a permanent block. So: no bulk catalog sync, one request per user action, honor Retry-After, conservative client rate.
- dealID values arrive already URL-encoded (`%2B`, `%3D`). Sending them through a query encoder double-encodes and the API answers `[]`/404. The CLI must unescape a dealID before setting it as a query param.
- Probe-safe endpoint used: GET /stores

## Top Workflows
1. "What's on sale right now?" Browse deals filtered by store, price band, min Steam rating / Metacritic, AAA, on-sale, sorted by deal rating/savings/price.
2. "Where is <game> cheapest?" Search games by title, then look up a game's deals across every store with the cheapest-ever price.
3. "Is this deal actually good?" Deal lookup: cheaper stores right now plus the historical low.
4. Store directory: list stores with active flag, and per-store last-change timestamps.
5. Batch compare: look up up to 25 games at once (wishlist check).

## Table Stakes
- Deal list with every documented filter (storeID, pageNumber, pageSize<=60, sortBy, desc, lowerPrice, upperPrice, metacritic, steamRating, maxAge, steamAppID, title, exact, AAA, steamworks, onSale).
- Game search (title, steamAppID, limit<=60, exact), game lookup by id, multi-game lookup (ids, max 25).
- Store list, store lastChange map.
- Redirect links built as https://www.cheapshark.com/redirect?dealID=<id> (API terms: must use CheapShark links when sending users to deals).
- Competitors: game-goat (IsThereAnyDeal/RAWG based, in the library), various npm wrappers (cheapshark-api, cheapshark.js), python `cheapshark` wrappers. None offer a terminal tool with store-name resolution, agent-friendly JSON, or wishlist compare.

## Data Layer
- Primary entities: stores (small, 35 rows, cacheable), games, deals.
- Sync cursor: none. Deals are volatile (hourly) and bulk mirroring violates the API's usage note. Local store limited to stores and user-requested lookups; no long response cache for deals.
- FTS/search: not needed; the API does title search.

## Product Thesis
- Name: cheapshark-pp-cli
- Why it should exist: one command answers "cheapest store for this game right now and versus its all-time low", with store names resolved instead of numeric IDs, filters exposed as flags, and output an agent can consume.

## Build Priorities
1. Full read-only endpoint coverage (deals list/lookup, games search/lookup/multi, stores, stores last-change). Drop alerts (writes to a third-party email list).
2. Correct dealID handling (unescape before encode) and User-Agent.
3. Novel: `price <title>` (search + game lookup + store names + historical low in one), `compare <id...>` wishlist batch via ids, store-name resolution for --store flags.
