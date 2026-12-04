Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# Build log: elcorteingles-supermercado-pp-cli

## Built
- Foundation: ledger tables in internal/store/extras.go (eci_products payloads, eci_price_snapshots daily, eci_events cart/list writes).
- Auth: native macOS Chrome cookie import (internal/cli/eci_chrome.go: Keychain "Chrome Safe Storage" + AES-CBC, Chrome >=130 host-hash prefix). auth login --chrome stores the full elcorteingles.pt cookie set; reads need only msh.sid, but writes 401 without the full set (verified by cookie bisect). Patch to generated auth.go is reproducible via scratchpad patch_auth.py after any regen.
- Absorbed (hand): products search/browse (SSR __MOONSHINE_STATE__ viewData.plp), cart add/set/clear/add-list, lists add/remove/rename/to-cart.
- Absorbed (generated): products suggest/stock, cart show/remove, lists list/get/create/delete, orders list/get, delivery (promoted from first-slot), MCP binary elcorteingles-supermercado-pp-mcp.
- Transcendence: products match, lists add-text, usual, cart check, cart swap, deals (6/6).
- Tests: eci_shop_test.go (parseEuro, parseItem, splitLines, stem, normalizeQty, rankProducts/classify, parseStock, buildCheck, usualScore, pickSubstitute). go test: 267 passed.

## Live verification (real account, restored after)
- lists add-text default "azeite; 6 iogurtes naturais" -> 2 written, visible in lists get; removed via lists remove.
- cart add-list "leite meio gordo; 500 g bananas" -> 2 lines (bananas 2 pieces ~250 g); cart set leite --qty 3; cart check (stock, free-shipping gap, first slot); swap --dry-run; cart clear --yes -> 0 lines.

## Findings / decisions
- Search SSR returned an Akamai bm-verify interstitial when sent with Accept: text/html and trailing-slash path; plain request shape passes. Error now names the bot check and the fix.
- Cart line ids are positional (<cart>-1-N) and renumber after delete: cart clear deletes in reverse. swap adds first, then deletes the old line.
- No minimum-order field exists in any endpoint; cart check reports the free-shipping threshold (min_amount_free_shipping) instead of inventing a minimum.
- --dry-run on hand-written writes still performs read-only resolution (client DryRun forced false; writes gated by flags.dryRun). Verify harness short-circuits before IO.
- Weight/piece handling: SALE_TYPE_PIECE produce converts kg/g requests into pieces from "Peso Aproximado ... 250 g".

## Deferred
- Automatic cookie re-read from Chrome on 401/403 (narrative adjusted: re-run auth login --chrome).
- sync has no resources (sync no-op warning): ledger is populated by CLI writes, not sync. Orders sync deferred (only order on account has no items).
- Generated dead helper retainCLIQueryParams; parent Short text "Get and remove cart" (polish).
