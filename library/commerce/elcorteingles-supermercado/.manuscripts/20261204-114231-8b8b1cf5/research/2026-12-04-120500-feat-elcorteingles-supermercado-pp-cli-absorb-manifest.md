# El Corte Inglés Supermercado CLI - Absorb Manifest

Sources surveyed: mcp-picnic (ivo-toby), MCP-Picnic (Perl), rohlik-mcp, kroger-mcp, rami-levy-mcp, REWE/EDEKA/Instacart printing-press CLIs, continente-pp-cli. No ECI shopper tooling exists. The AnythingMCP ECI connector serves the seller marketplace only and is not relevant.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Search products by text | mcp-picnic search_products, rohlik-mcp | elcorteingles-supermercado-pp-cli products search | Price per unit, promo and stock columns, --json, snapshots stored locally |
| 2 | Typeahead suggestions | MCP-Picnic get_suggestions | (generated endpoint) products suggest | Agent-native JSON |
| 3 | Browse categories | MCP-Picnic get_categories | elcorteingles-supermercado-pp-cli products browse | SSR extraction, paging |
| 4 | Stock per delivery center | continente-pp-cli | (generated endpoint) products stock | Used by cart check |
| 5 | View cart | picnic_get_cart, kroger-mcp | (generated endpoint) cart show | Totals, --select |
| 6 | Add to cart | picnic_add_to_cart, rohlik add_to_cart | elcorteingles-supermercado-pp-cli cart add | Accepts product id or free text, --dry-run, ledger |
| 7 | Set quantity | rami-levy, REWE pp | elcorteingles-supermercado-pp-cli cart set | Respects min/increment qty for weight items |
| 8 | Remove from cart | MCP-Picnic remove_from_cart | (generated endpoint) cart remove | --dry-run |
| 9 | Clear cart | MCP-Picnic clear_cart | elcorteingles-supermercado-pp-cli cart clear | Confirmation-gated, loops over delete |
| 10 | Lists: list/show/create/delete | ECI web app | (generated endpoint) lists list / lists get / lists create / lists delete | Agent JSON |
| 11 | Rename list | ECI web app | elcorteingles-supermercado-pp-cli lists rename | Fetches the full list, then PUT update-list |
| 12 | Add/remove product on list | ECI web app | elcorteingles-supermercado-pp-cli lists add / lists remove | Product id or text |
| 13 | Move list into cart | ECI add-to-cart-list | elcorteingles-supermercado-pp-cli lists to-cart | Preview, then loop add-to-cart |
| 14 | Order history | picnic, instacart pp | (generated endpoint) orders list / orders get | Synced locally |
| 15 | Earliest delivery slot | MCP-Picnic get_delivery_slots, REWE/EDEKA pp | (generated endpoint) delivery | Included in cart check |
| 16 | Basket by free text | EDEKA pp, Instacart pp | elcorteingles-supermercado-pp-cli cart add-list | Per-line matched/ambiguous/unmatched report, --dry-run |
| 17 | Auth from logged-in Chrome | REWE / e-redes pp | elcorteingles-supermercado-pp-cli auth login --chrome | Reads Chrome cookie store via Keychain and re-reads on 403 |
| 18 | MCP server | all peers | (generated endpoint) elcorteingles-supermercado-pp-mcp binary (Cobra-tree MCP mirror) | Writes gated |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | Deterministic product resolver (9/10) | products match | hand-code | Combines SSR search, the local purchase ledger, pum parsing and preparation qty rules into ranked candidates with reasons | Use this command to preview which product a free-text item resolves to, without changing anything. Do NOT use this command to put items in the cart; use 'cart add-list' instead. Do NOT use it to save items to a favourite list; use 'lists add-text' instead. |
| 2 | Text to favourite list (9/10) | lists add-text | hand-code | Resolver plus add-product loop: the literal "add this to the shopping list" | Use this command to save free-text items onto an ECI favourite list for later. Do NOT use it to put items directly in the cart; use 'cart add-list' instead. |
| 3 | The usual (8/10) | usual | hand-code | The local ledger of every CLI cart/list write plus orders; the server-side habituais is empty | Use this command to see or re-add items you buy most often, ranked by your own history. Do NOT use it to push a specific named favourite list into the cart; use 'lists to-cart' instead. |
| 4 | Cart preflight (8/10) | cart check | hand-code | Joins get-cart, status_flow stock, qty rules and the earliest slot into one verdict | Use this command for a pre-checkout readiness report (stock, minimum order, quantity validity, slot). Do NOT use it to just list cart lines and totals; use 'cart show' instead. |
| 5 | Out-of-stock / cheaper swap (6/10) | cart swap | hand-code | Search plus stock plus pum ranking, with own brand preferred, then delete+add | none |
| 6 | My deals (6/10) | deals | hand-code | Local price snapshots vs live salePrice for your own items | none |
