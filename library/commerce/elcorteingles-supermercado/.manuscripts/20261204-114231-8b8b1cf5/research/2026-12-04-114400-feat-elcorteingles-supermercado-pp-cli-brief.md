# El Corte Inglés Supermercado (PT) CLI Brief

## API Identity
- Domain: Online grocery (supermercado) of El Corte Inglés Portugal - home delivery / click&collect from Lisboa and Gaia stores.
- Users: PT households doing weekly grocery orders; agent users wanting "add X to cart" from Claude/ChatGPT/Hermes.
- Data profile: product catalog (EAN/reference, price, price per unit, promos, brand, category tree), cart (lines, qty, totals), delivery slots, past orders, user shopping lists/favourites.
- Homepage: https://www.elcorteingles.pt/supermercado/ (user-supplied URL; returns 403 to plain curl - bot protection, likely Akamai like the .es sibling).
- Data sources: none (single-service CLI).

## Reachability Risk
- High-ish. Plain curl gets HTTP 403 on the landing page. No official API, no docs. Community scrapers for the .es sibling (vgvr0/el-corte-ingles-supermarket-scraper, last push 2024) use Selenium, implying bot protection. Commercial scrapers (Bright Data, Apify) exist, i.e. it is scrapable with clearance. Runtime will likely need browser-session cookies (Akamai _abck/bm_sz) imported from user's Chrome; must verify in Phase 1.7/1.9 whether replay works with cookies.

## Top Workflows
1. "Add this to the cart": natural-language item -> search -> pick best match (brand/size preference, past purchases) -> add qty to cart. Core agent MCP flow.
2. Add a whole shopping list (text, multi-line) to cart in one go, reporting ambiguous/unmatched lines.
3. View/edit cart: list lines, change qty, remove, totals, minimum order check.
4. Reorder from past order / favourites ("buy the usual").
5. Delivery slot lookup (earliest slot) - read only; checkout stays manual/confirmation-gated.

## Table Stakes
- Product search with price, unit price, promo, availability.
- Product detail by id/EAN.
- Category browse.
- Cart get/add/update/remove.
- Login session (cookie import from browser), `auth status`.
- JSON output for agents, MCP server.
- Peers: REWE/EDEKA library CLIs (basket by text, earliest slot, checkout confirmation gate), Instacart CLI (NL add to cart), mcp-picnic, Continente Rust CLI (read-only search/prices).

## Data Layer
- Primary entities: products, cart lines, orders (history), shopping lists.
- Sync cursor: orders by date; products cached on search.
- FTS/search: local FTS over seen products + order history to resolve "the usual milk" offline and rank matches by purchase frequency.

## User Vision
- Verbatim: "I want to be able to use this for adding stuff to the cart and manage my online supermerket shopping via an MCP. I want to tell claude or hermes or chatgpt 'add this to the shopping list'"
- Implication: MCP surface is primary; cart writes are the headline, must be safe (preview/confirm semantics for state change), resolution of fuzzy names to concrete products is the key value.

## Product Thesis
- Name: elcorteingles-supermercado-pp-cli (ECI Supermercado)
- Why it should exist: no agent/CLI tooling exists for ECI PT grocery at all. An MCP that turns "add milk and 2 kg of oranges" into correct cart lines, learning from purchase history, saves the weekly manual clicking.

## Build Priorities
1. Auth via browser cookie import + session health check.
2. search / product get.
3. cart get / add / set-qty / remove.
4. `add-list` NL shopping-list -> cart with match report, history-ranked matching.
5. orders history sync + `usual`/reorder; delivery slots read.

## Reachability Gate
- Decision: PASS
- Evidence: probe-reachability https://www.elcorteingles.pt/supermercado/ -> standard_http (stdlib 200, surf-chrome 200). API endpoints need session + Akamai cookies (403 without, 200 with, validated Phase 1.7).
