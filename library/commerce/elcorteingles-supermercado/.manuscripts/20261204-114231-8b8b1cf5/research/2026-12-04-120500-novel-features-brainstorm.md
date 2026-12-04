# Novel features brainstorm (subagent output, verbatim structure)

## Customer model
- **Marta, Lisbon household weekly shopper (2 adults, 2 kids).** Today: Sunday-evening ritual of typing each line from a Notes/WhatsApp list into search and clicking "+ Adicionar". Can't answer "which milk did I buy last time?", "is it out of stock at my store?" or "is the minimum order met?". Ritual: turn a 20-40 line text list into a cart, adjust weight-sold qty, check earliest slot, check out manually. Frustration: re-resolving the same fuzzy names every week, because history and habituais are empty.
- **Tomás, agent-first delegator (User Vision).** Today: no agent tooling exists for ECI PT; he context-switches to the browser to add items, so items get forgotten. Ritual: tells an agent "add this to the shopping list" during the week, then on order day pushes the list to the cart and reviews it. Frustration: an agent cannot safely resolve "azeite" to one correct product without a deterministic resolver and a preview.
- **Inês, price-per-unit shopper.** Today: compares pum (€/L, €/kg) and price vs salePrice by eye. Ritual: build the basket, then check each line for a cheaper equivalent or promo. Frustration: nothing remembers prices, and unit-price comparison is mental math.

## Candidates (pre-cut)
| # | Name | Command | Source |
|---|---|---|---|
| C1 | Deterministic product resolver | products match | (e),(b) |
| C2 | Text to favourite list | lists add-text | (e) |
| C3 | The usual (local ledger) | usual | (c) |
| C4 | Cart preflight | cart check | (a),(b) |
| C5 | Out-of-stock / cheaper swap | cart swap | (b) |
| C6 | My deals | deals | (b),(c) |
| C7 | Price history | products history | (c) |
| C8 | Unit-price comparison | products compare | (b) |
| C9 | Own-brand savings | cart savings | (b) |
| C10 | Save cart as list | cart save-as-list | (b) |
| C11 | Restock due | usual due | (c) |
| C12 | Spend analytics | orders spend | (c) |
| C13 | Slot watcher | delivery watch | (a) |
| C14 | Club del Gourmet filter | products gourmet | (b) |
| C15 | List vs cart diff | lists missing | (c) |

## Survivors and kills
### Survivors
See the transcendence table in the absorb manifest (rows 1-6, scores 9, 9, 8, 8, 6, 6).

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| C7 products history | A thin view of a snapshot table that is near-empty on day one; deals covers promo validation | deals |
| C8 products compare | Sorting by pum is a ranking signal, so it is folded into the resolver | products match |
| C9 cart savings | Duplicates swap; covered by swap --cheaper | cart swap |
| C10 cart save-as-list | Low weekly use | usual |
| C11 usual due | Needs months of ledger data, so it can't be verified now | usual |
| C12 orders spend | No order data on the account | cart check |
| C13 delivery watch | Long-running poller is scope creep | cart check |
| C14 products gourmet | Niche search-filter rename with no evidence | products match |
| C15 lists missing | Low leverage | lists add-text |
