# PinClicks browser-sniff report

## 1. User Goal Flow
- Goal: research a Pinterest keyword (volume, related keywords, top-ranking pins with stats and annotations).
- Steps completed: (1) Keyword Explorer search "self care" -> related keywords + volume; (2) keyword detail page -> related/ancestor interests, metrics, top pins; (3) Top Pins `/pins?search=` -> 20+ pins with pin_score, saves, annotations; (4) Pin Stats for a pin URL (Livewire update); (5) Account Explorer search + account detail; (6) Rank Tracker, Search Tracker, Link Explorer, Saved Keywords, Saved Pins.
- Steps skipped: write actions (Save, Track Rankings, Follow, Export) - read-only sniff by agreement.
- Coverage: 6/6 planned read flows.

## 2. Pages & Interactions
- /keyword-explorer (landing, top categories) -> filled search "self care", then confirmed `?search=` URL binding.
- /keyword/self-care/902295127269, /pins?search=self+care (lazy refreshPinData x2), /accounts, /accounts?search=example_account, /accounts/example_account, /rankings, /searches, /link-explorer?search=example-site.com, /saved-keywords, /saved, /stats (pasted pin URL, clicked Submit Pin Search).

## 3. Browser-Sniff Configuration
- Backend: stock playwright-cli attached via CDP to the persistent agent Chrome (a local CDP endpoint, cookie-synced session), own tab, session `claude-pinclicks-ui`. (House rule for this machine replaces browser-use.)
- Capture artifact: HAR rebuilt from direct HTTP replays (urllib + imported session cookie) of every mapped surface, 1s pacing. Cookie/CSRF values redacted; verified 0 cookie values present.
- Proxy pattern: Livewire 3 single endpoint `POST /livewire/update` with component envelope `{_token, components:[{snapshot, updates, calls}]}`. Not a service-routing proxy; component name is in `snapshot.memo.name`.

## 4. Endpoints Discovered
| Method | Path | Status | Content-Type | Auth | Livewire component / data |
|---|---|---|---|---|---|
| GET | /keyword-explorer?search={q} | 200 | text/html | auth-required | keyword-explorer: search, metrics{search_volume,follower_count,interest_id}, topCategories; table rows (keyword, volume, interest id) |
| GET | /keyword/{slug}/{interest_id} | 200 | text/html | auth-required | keyword-detail: label, related[{name,id}], ancestors, metrics, pins{...} |
| GET | /pins?search={q} | 200 | text/html | auth-required | top-pins: pins{position,title,total_saves,pin_score,pin_grade,visual_annotation,board,pinner,domain,reaction}, metrics |
| GET | /accounts?search={username} | 200 | text/html | auth-required | account-explorer: table rows (followers, monthly views, pins, ...) |
| GET | /accounts/{username} | 200 | text/html | auth-required | account-rankings: account, user, performance{keywords,first,top,ranking,newTop25,lostTop25,improved,declined} |
| GET | /rankings | 200 | text/html | auth-required | rank-tracker: Filament table rows (keyword, position, volume, updated) |
| GET | /searches | 200 | text/html | auth-required | search-tracker: table rows (keyword, changes, volume, updated) |
| GET | /link-explorer?search={domain} | 200 | text/html | auth-required | link-explorer: table rows of pins linking to a domain |
| GET | /saved-keywords, /saved | 200 | text/html | auth-required | saved keywords / saved pins |
| GET | /stats | 200 | text/html | auth-required | pin-stats (empty until update) |
| POST | /livewire/update | 200 | application/json | auth-required + CSRF | pin-stats `updates.search=<pin urls newline-separated>` -> pins{saves,repins,pin_score,annotations,alt_text,category,...}; top-pins `calls refreshPinData` -> resolved pins |

## 5. Traffic Analysis
- Protocols: rest_json 0.75 (livewire/update), html_scrape 0.55 (page GETs). Sniffer emitted 1 endpoint (livewire/update) and dropped HTML GETs; spec must be hand-authored.
- Auth signals (names only): cookies `pinclicks_session`, `XSRF-TOKEN`, `remember_web_<hash>`, `cf_clearance`; CSRF via `<meta name="csrf-token">` -> `_token` body field + `X-CSRF-TOKEN` header; `X-Livewire: true`.
- Parameter evidence: `search` is URL-bound on keyword-explorer, pins, accounts, link-explorer; Pin Stats textarea "Paste in one or more Pin URLs ... (one per line)".
- Protection: Cloudflare (`/cdn-cgi/challenge-platform` oneshot JS, `cf_clearance`), but `probe-reachability https://app.pinclicks.com/login` => mode standard_http; authenticated curl GETs returned 200.
- Generation hints: data lives in `wire:snapshot` attribute JSON (Livewire dehydrated format: `[value, {"s":"arr"|"clctn"|"cbn"}]` tuples must be unwrapped). Page HTML 70KB-2.5MB.

## 6. Coverage Analysis
- Covered: keywords, interests/categories, top pins, pin stats, accounts, rank tracking, search-suggestion tracking, link explorer, saved items.
- Not exercised: exports (CSV), follow/track/save writes, notifications/flag alerts, keyword "Load more" pagination, top-categories pagination (`topCategoriesPage`).

## 7. Response Samples
- top-pins pin record keys: id, identity_key, image_signature, numeric_pin_id, title, description, created_at(unix), image{url,width,height}, dominant_color, pinner_username, board_name, board_url, total_saves, total_comments, pin_score, pin_grade, is_promoted, visual_annotation[], reaction{love,...}, total_reactions, position, domain, resolve_status.
- pin-stats record keys add: canonical_id, saves, total_repins, category, hashtags, link, method, alt_text, is_video, is_product, is_repin, seo_no_index_reason, is_expired.
- metrics: {interest_id, search_volume, follower_count, updated_at}.

## 8. Rate Limiting Events
- None. 13 replay requests at ~0.5 req/s (1s pacing + large page latency). No 429.

## 9. Authentication Context
- Authenticated session: the main machine Chrome login synced by a cookie-sync tool to agent Chrome on the automation host; cookies read via CDP into a 0700 session dir outside $DISCOVERY_DIR, never printed.
- Cookie auth validated (Step 2d): GET /keyword-explorer?search=self+care with cookies -> 200 (828,977 B, data present); without -> 302 to /login. Livewire POST replay with cookie + CSRF from page meta -> 200 with full pin record.
- Every endpoint requires auth. Runtime: plain HTTP + imported browser cookie (`auth login --chrome`), no resident browser.

### Auth subset test (post-capture)
- GET /keyword-explorer?search=self+care => 200 with data for: {pinclicks_session, XSRF-TOKEN, remember_web_*} (Chrome UA), {pinclicks_session} only, {remember_web_*} only, and the full set with UA `Go-http-client/1.1`.
- `cf_clearance` NOT required; no UA dependence. `remember_web_<hash>` (Laravel remember-me) is the durable credential; import it plus pinclicks_session/XSRF-TOKEN. Runtime = standard HTTP + cookie.
- Artifacts scrubbed: CSRF token copies (meta + `data-csrf`) and email addresses redacted from HAR/spec samples; 0 remaining.

## Hosts in the PinClicks data surface
- Pin Stats input and Top Pins records reference Pinterest pin pages at https://www.pinterest.com/pin/<id>/ (pinterest.com, www.pinterest.com); verified in the captured /livewire/update request for pin 191051209189753405.
