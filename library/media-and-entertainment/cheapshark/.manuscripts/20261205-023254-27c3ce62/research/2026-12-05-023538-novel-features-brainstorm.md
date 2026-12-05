# Novel features brainstorm (subagent output, 2026-12-05)

## Customer model
- Dana, sale-season PC gamer: checks 2-3 games weekly across Steam/GOG/Fanatical/GMG tabs; frustration: no all-time-low context, numeric store IDs.
- Raj, wishlist waiter: 10-25 games with personal target prices; used CheapShark email alerts (dropped here); frustration: 25 lookups, nothing remembers targets or last price.
- Agent answering price questions: chains /games?title -> /games?id -> store lookup; frustration: 3 calls per answer, numeric store IDs, dealID double-encoding returns empty.
- Mo, weekly deal-roundup curator: browses /deals by Deal Rating with rating floors on trusted stores; frustration: remembering store IDs, checking historical lows by hand.

## Candidates (pre-cut)
C1 price (keep), C2 compare (keep), C3 watch add/list/rm/check (keep), C4 verdict (keep), C5 --store name resolution (keep), C6 trend (weak), C7 at-low (kill: bulk), C8 cart (niche), C9 fresh preset (wrapper), C10 under preset (wrapper), C11 stores changed (low use), C12 roundup (format wrapper), C13 Steam wishlist import (external service), C14 watch import file (too small).

## Survivors and kills
### Survivors
| # | Feature | Command | Score | Buildability | Persona | Long Description |
|---|---|---|---|---|---|---|
| 1 | One-shot price answer | price <title or steamAppID> | 9/10 | hand-code | Dana, Agent | Use this command to find where ONE game is cheapest, by title or Steam app ID. Do NOT use it for several games at once; use 'compare' instead. |
| 2 | Wishlist batch compare | compare <title or gameID>... | 8/10 | hand-code | Raj, Agent | Use this command for a one-off comparison of up to 25 games. Do NOT use it for games you track over time with target prices; use 'watch check' instead. |
| 3 | Local watchlist with target prices | watch add/list/rm/check | 8/10 | hand-code | Raj | Use 'watch check' for games saved with target prices. Do NOT use it for an ad hoc list of games; use 'compare' instead. |
| 4 | Deal verdict | verdict <dealID or redirect URL> | 8/10 | hand-code | Dana, Mo, Agent | Use this command to judge one specific deal by its dealID or CheapShark redirect link. Do NOT use it to look up a game by title; use 'price' instead. |
| 5 | Store-name resolution | deals list --store steam,gog (also price, compare) | 7/10 | hand-code | Mo, Dana, Agent | none |

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| trend | sparse data; folded into watch check deltas | watch check |
| at-low | needs one /deals?id per catalog deal: bulk scraping the API terms forbid | verdict, watch check |
| cart | niche; folded into compare --by-store | compare |
| fresh | thin wrapper over deals list flags | deals list --store |
| under | thin wrapper | deals list --store |
| stores changed | low weekly use; lastChange used internally | --store resolution |
| roundup | formatting wrapper | deals list --store |
| Steam wishlist import | external service not in spec | watch add |
| watch import file | too small; becomes watch add --from-file | watch add |
