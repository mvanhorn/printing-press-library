# cheapshark-pp-cli Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: read-only commands only; anything needing paid plans, credentials, or keys dropped. Agent decision, not a human review.

Sources surveyed: official CheapShark Postman collection (apidocs.cheapshark.com), cheapshark-ts (npm, NathanPip/cheapshark-ts), cheapshark Ruby gem, pipeworx-io hosted CheapShark MCP (2 tools: search deals, game lookup), tamnd/cheapshark-cli (Go scaffold, page-fetch only).

## Absorb Manifest
### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | List/filter deals | CheapShark docs, cheapshark-ts getDeals, pipeworx MCP search deals | (generated endpoint) deals list | every filter as a typed flag, --json/--select, typed exit codes |
| 2 | Deal lookup | docs, cheapshark-ts | (generated endpoint) deals get | dealID accepted encoded or decoded |
| 3 | Search games | docs, cheapshark-ts, pipeworx MCP game lookup | (generated endpoint) games list | agent JSON |
| 4 | Game lookup | docs, cheapshark-ts | (generated endpoint) games get | agent JSON |
| 5 | Multiple game lookup | docs, cheapshark-ts | (generated endpoint) games multi | up to 25 ids |
| 6 | List stores | docs, cheapshark-ts | (generated endpoint) stores list | local store cache |
| 7 | Store last-change map | docs | (generated endpoint) stores last-change | |

Dropped: alerts set/delete/manage/get (writes to a third-party email list / needs emailed key).

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|------------------------|------------------|
| 1 | One-shot price answer (9/10) | price | hand-code | joins game search + game lookup + store names + all-time low in one command | Use this command to find where ONE game is cheapest, by title or Steam app ID. Do NOT use it for several games at once; use 'compare' instead. |
| 2 | Wishlist batch compare (8/10) | compare | hand-code | resolves titles to IDs, one batched ids call, computed percent-above-low per game | Use this command for a one-off comparison of up to 25 games. Do NOT use it for games you track over time with target prices; use 'watch check' instead. |
| 3 | Local watchlist with target prices (8/10) | watch | hand-code | local SQLite targets and snapshots replace the dropped email alerts without a third-party write | Use 'watch check' for games saved with target prices. Do NOT use it for an ad hoc list of games; use 'compare' instead. |
| 4 | Deal verdict (8/10) | verdict | hand-code | unescapes dealIDs and labels a deal against its all-time low and cheaper stores | Use this command to judge one specific deal by its dealID or CheapShark redirect link. Do NOT use it to look up a game by title; use 'price' instead. |
| 5 | Store-name resolution (7/10) | (behavior in cheapshark-pp-cli deals list) --store steam,gog | hand-code | cached store table maps names to IDs | none |
