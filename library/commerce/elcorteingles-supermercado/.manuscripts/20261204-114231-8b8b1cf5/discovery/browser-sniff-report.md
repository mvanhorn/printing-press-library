# Browser-Sniff Report: El Corte Inglés Supermercado (PT)

## 1. User Goal Flow
- Goal: "Add an item to the cart / shopping list from an agent."
- Steps completed: search (SSR page + typeahead + status_flow stock) -> add-to-cart -> qty + (update-from-cart) -> remove (delete-from-cart) -> habituais page -> lists page -> create list -> add product to list -> rename list (update-list) -> remove product from list (delete-favorite-product) -> previous orders -> first delivery slot.
- Steps skipped: checkout (out of scope, never automated); add-to-cart-list payload (list->cart) not captured, implement as loop of add-to-cart.
- Coverage: 11 of 12 planned steps.
- Side effects left on account: one list now exists, renamed "Lista de compras" (default list, cannot be deleted - API 409 "Cannot delete the default favorite list"). Empty. Cart restored to empty.

## 2. Pages & Interactions
1. /supermercado/ (home) - installed fetch/XHR interceptor
2. Search box -> "leite meio gordo" -> SPA nav to /supermercado/pesquisar?question=...&catalog=supermercado&stype=text_box
3. Clicked "+ Adicionar" on Mimosa Leite Meio Gordo 1L -> clicked + -> clicked - / trash
4. /ff-alimentacao/ff-minhas-listas/usuals/meus-habituais (empty for this account)
5. /ff-alimentacao/ff-minhas-listas/ -> "Nova lista" -> name (hyphen rejected: "O nome da lista não é válido") -> "pptest"
6. /ff-alimentacao/ff-minhas-listas/<listId>/ -> Renomear lista -> "Lista de compras"; list-toggle icon on product -> removed
7. JS bundle scan for `${apiPath}/<verb>-...` route names (29 found)

## 3. Browser-Sniff Configuration
- Backend: Claude chrome-MCP in user's logged-in Chrome (fresh tab, closed after), in-page fetch/XHR interceptor; then Go stdlib replay with cookies decrypted from Chrome's on-disk store for body capture.
- Pacing: ~1 req/s, no 429s.
- Proxy-envelope: not detected. BFF = `/api/food-firefly/*` (REST-ish JSON).

## 4. Endpoints Discovered
| Method | Path | Status | Content-Type | Auth |
|---|---|---|---|---|
| GET | /supermercado/pesquisar?question&catalog=supermercado | 200 | text/html (SSR `__MOONSHINE_STATE__`) | cookie (Akamai) |
| GET | /supermercado/<category-path>/ | 200 | text/html SSR | cookie |
| GET | /api/food-firefly/typeahead_related_terms/supermercado/?question | 200 | json | cookie |
| GET | /api/food-firefly/status_flow/?status_flow_query=<refs> | 200 | json (stock per center) | cookie |
| GET | /api/food-firefly/get-cart/ | 200 | json | auth |
| POST | /api/food-firefly/add-to-cart/ body `{product:<plp product + quantity>}` | 200 | json | auth |
| PATCH | /api/food-firefly/update-from-cart/ body `{product:<plp product + quantity + identifier=<cart line id>>, loyaltyPromotionId:""}` | 200 | json | auth |
| DELETE | /api/food-firefly/delete-from-cart/ body `{productId:<cart line id>, loyaltyPromotionId:""}` | 200 | json | auth |
| GET | /api/food-firefly/empty-cart | (bundle) | json | auth |
| GET | /api/food-firefly/get-lists/supermarketPortugal | 200 | json | auth |
| GET | /api/food-firefly/get-list/<listId>/supermarketPortugal | 200 | json | auth |
| POST | /api/food-firefly/create-list body `{list:{name,scope:"supermarketPortugal",is_default_list}}` | 200 | json `{identifier}` | auth |
| PUT | /api/food-firefly/update-list body `{list:<full get-list object, edited>}` | 200 | json | auth |
| DELETE | /api/food-firefly/delete-list/<listId> | 409 on default list | json | auth |
| POST | /api/food-firefly/add-product body `{product:<plp product>, favoritesListsIds:[listId]}` | 200 | empty | auth |
| DELETE | /api/food-firefly/delete-favorite-product body `{product:<list item identifier>, favoritesListsIds:"<listId>"}` | 200 | empty | auth |
| GET | /api/food-firefly/product-favorites-lists/supermarketPortugal | 200 | json | auth |
| GET | /api/food-firefly/get-previous-orders | 200 | json | auth |
| POST | /api/food-firefly/get-order-details `{order_id}` / get-previous-order-details `{previous_order}` | 200 (empty for 2021 order) | json | auth |
| GET | /api/food-firefly/get-first-delivery-slot/ | 200 | json | auth |
| GET | /api/food-firefly/set-delivery-cp/?deliveryType&postalCode (X-Requested-With) | bundle only | - | auth |

## 5. Traffic Analysis
- Protocols: rest_json, html_scrape (SSR embedded JSON `window.__MOONSHINE_STATE__ = {...}` -> viewData.plp.products[]).
- Auth signals: cookie session. Names only: session_id, oidc.sid, remember_me, plus Akamai _abck, ak_bmsc, bm_sz/bm_mi. No bearer/CSRF header needed.
- Protection: Akamai Bot Manager. Without cookies API returns 403 "Access Denied". With Chrome cookies, plain Go stdlib + Chrome UA passes for reads AND writes.
- Warnings: error_status_cluster (the 400 update probe) - expected.

## 6. Coverage Analysis
- Exercised: search, cart CRUD, lists CRUD, list items add/remove, orders list, delivery slot.
- Missed: order detail content (only order is from 2021, empty), habituais data (empty), checkout (intentionally out of scope), product detail page.

## 7. Response Samples
See `research/elcorteingles-supermercado-browser-sniff-spec-samples/` and `ssr-search-plp.json`. Product shape (plp): id, id_atg, description, brand{name,url}, priceSpecification{price,salePrice,measurementUnitPrice,pum_description}, sale_type, preparation{saleType,minQuantity,maxQuantity,incrementQuantity}, cart{...}, url, sales_reference, status_flow.

## 8. Rate Limiting Events
None. ~1 req/s effective.

## 9. Authentication Context
- Authenticated session: yes (user logged in to Chrome Default profile).
- Transfer: chrome-MCP for discovery; for replay, cookies decrypted from `~/Library/Application Support/Google/Chrome/Default/Cookies` via Keychain "Chrome Safe Storage" (same approach as user's e-redes-pp-cli `auth refresh`).
- Cookie auth validated: get-cart / get-lists / get-previous-orders 200 with cookies, 403 without. Writes (add/update/delete cart) replay OK.
- Session state never written to discovery/; capture file has no Cookie headers (verified grep = 0).

## 10. Bundle Extraction
Scanned 47 ECI JS bundles for `${apiPath}/<verb>-*` routes: add-gift-to-cart, add-product, add-to-cart, add-to-cart-list, check-session, create-initial-cart, create-list, delete-favorite-product, delete-from-cart, delete-gift-from-cart, delete-list, empty-cart, get-cart, get-first-delivery-slot, get-list, get-lists, get-order-details, get-previous-order-details, get-previous-orders, get-promotional-action(-and-totals), set-datalayer, set-delivery-address/anonymous/center/cp, update-from-cart, update-gift-from-cart, update-list. apiPath = `/api/food-firefly`.

## Runtime shape
Standard HTTP (Go stdlib) + browser cookie import from Chrome on-disk store (`auth login --chrome`), re-read on 403. SSR HTML extraction for search/browse.
