## Customer model

Persona 1: Dana, discretionary crypto spot trader
- Today: Keeps the Coinbase web UI and TradingView open all day. She checks BTC-USD, ETH-USD and SOL-USD several times an hour and taps through tickers one by one to compare them. Before sizing a trade she eyeballs the order book.
- Weekly ritual: Each morning she scans what moved overnight in the USD and USDC books. A few times a week, before a larger order, she checks how much size sits near the mid. She also watches the tape for aggressive buying or selling when a pair breaks a level.
- Frustration: The UI shows one pair at a time and never ranks the whole exchange by real traded notional. The book view gives no numbers for depth within 1% or slippage on a $50k market order, and buy/sell pressure has to be guessed from colored trade rows (brief Top Workflows 1, 3, 4).

Persona 2: Priya, quant and data analyst
- Today: Writes Python against ccxt or the deprecated cbpro to pull OHLCV. She converts candle arrays `[time,low,high,open,close,volume]` by hand and loops over the 300-row limit herself. She keeps CSVs on disk that go stale.
- Weekly ritual: Refreshes hourly and daily history for 10-30 pairs. Then she recomputes returns, realized volatility, drawdown and correlation to BTC for a weekly research note.
- Frustration: Every refresh re-downloads everything because nothing remembers what she already has. Pagination across the 300-row cap is boilerplate she rewrites, and missing candles from no-trade intervals silently skew her stats. "None is a CLI with local history" (brief Table Stakes, Build Priority 3).

Persona 3: Agent or bot builder
- Today: Points an LLM agent or a small bot at public endpoints to answer "what is BTC doing" or "which pairs moved most". Each question costs several raw calls, and the agent has to parse string-typed numbers and merge `/products/stats` with `/products` itself.
- Weekly ritual: Runs scheduled checks such as top movers, quote snapshots for a watchlist, and alerts when liquidity thins. These runs must stay under the ~10 req/s public limit.
- Frustration: Naive loops over 850 products hit 429s. Agents pick the wrong endpoint, and there is no compact, pre-joined JSON answer for the common questions (brief Product Thesis: "respects the public rate limit").

Persona 4: Marcus, operations or treasury lead at a crypto fintech
- Today: Uses `/products` and `/currencies` reference data to decide which pairs and assets the company's product can route through. He checks trading status (trading_disabled, cancel_only, post_only) and network details by hand.
- Weekly ritual: Weekly check of what changed: new listings, pairs moved to cancel-only or delisted, and changed minimums. Findings go into internal routing config.
- Frustration: Coinbase announces changes in blog posts and status pages, not in a diffable feed. He diffs JSON dumps manually (brief Top Workflow 5).

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Long Description | Inline kill/keep check |
|---|------|---------|-------------|---------|--------|------------------|------------------------|
| C1 | Market movers | `movers --quote USD --by change\|volume --limit 20 --min-volume 1000000` | Ranks every product by 24h % change or 24h quote-notional volume. Built from three calls: /products/stats, /products/volume-summary and /products for status/quote filtering. | Dana, Agent | (b) service-specific | Use this command to rank or filter all pairs by move or traded notional. Do NOT use this command for raw per-product stats; use 'products stats-all' instead. | Pass: no LLM, keyless, 3 calls, ~120 LoC. The API has no ranking endpoint, so local sorting is not reimplementation. |
| C2 | Multi-pair quote | `quote BTC-USD ETH-USD SOL-USD` | One table of last, bid, ask, spread bps, 24h % change and 24h volume for N pairs. Uses one /products/stats call plus throttled /ticker per pair. | Dana, Agent | (a) persona | Use this command for a compact quote on one or many pairs. Do NOT use this command for the full raw ticker payload of one pair; use 'products ticker' instead. | Pass: throttled to under 10 req/s, ~90 LoC. |
| C3 | Book depth and slippage | `depth BTC-USD --pct 0.1,0.5,1,2 --notional 50000` | From the level-2 book: mid, spread bps, cumulative bid/ask base and notional within each % band, imbalance ratio, and a walked-book average fill price and slippage bps for a hypothetical market order of `--notional`. | Dana, Agent | (b) service-specific | Use this command for depth, imbalance and slippage numbers. Do NOT use this command to dump raw book levels; use 'products book' instead. | Pass: one call, pure arithmetic over API data, ~130 LoC. Read-only estimate, no order placed. |
| C4 | Candle backfill | `backfill BTC-USD ETH-USD --granularity 3600 --since 365d` | Pages candles in 300-row windows (300 x granularity seconds) into the local candles table keyed (product, granularity, time). Resumes from the max stored time, upserts idempotently and reports rows added plus gap count (intervals with no trades). | Priya | (c) cross-entity local | Use this command to load or extend candle history in the local store. Do NOT use this command for products or currencies; use 'sync' instead. | Pass: keyless, rate-limited loop, ~140 LoC. The framework sync cannot do time-windowed candle paging. |
| C5 | Pair performance compare | `compare BTC-USD ETH-USD SOL-USD --granularity 86400 --window 90d` | From local candles: total return, annualized realized volatility, max drawdown, and correlation of log returns to the first pair. `// pp:data-source local` | Priya, Agent | (c) cross-entity local | none | Pass: SQLite read plus math, ~120 LoC. Errors with a `backfill` hint when coverage is short. |
| C6 | Correlation matrix | `correlate BTC-USD ETH-USD SOL-USD --window 90d` | Full NxN correlation matrix from local candles. | Priya | (c) | none | Overlaps C5 heavily. |
| C7 | Trade flow | `flow BTC-USD --window 15m` | Pages /trades via cb-after until the window is covered (capped by `--max-pages`). Reports taker-buy vs taker-sell volume (the API's `side` is the maker side, so it is inverted), net flow, VWAP, trade count and the largest N prints. | Dana, Agent | (b) service-specific | Use this command for aggregated buy/sell pressure over a time window. Do NOT use this command to list raw trades; use 'products trades' instead. | Pass: rate-limited paging, ~130 LoC. Window bounded by `--max-pages`. |
| C8 | Listing and status diff | `listings --since-last` | Diffs live /products against the last stored products snapshot: new pairs, removed pairs, and status or flag changes (status, trading_disabled, cancel_only, post_only, limit_only, min_market_funds). Then saves the new snapshot. `// pp:data-source auto` | Marcus, Agent | (c) cross-entity local | none | Pass: one call plus local snapshot table, ~110 LoC. |
| C9 | Candle gaps | `gaps BTC-USD --granularity 3600` | Lists missing intervals in local candles. | Priya | (c) | none | Thin. Better as a backfill output field. |
| C10 | Network lookup | `networks --chain solana` | Which currencies are withdrawable on a given network, with min withdrawal and confirmations, from supported_networks in /currencies. | Marcus | (b) | none | Mostly a reshape of `currencies list` plus a filter. Low weekly use. |
| C11 | Conversion route | `route SOL EUR` | Finds direct or one-hop paths between two assets over the /products graph, with the quote for each leg. | Marcus, Agent | (c) | none | Speculative demand. Implies trading intent outside the read-only scope. |
| C12 | Candle VWAP | `vwap BTC-USD --from ... --to ...` | Approximate VWAP from candle typical price x volume. | Priya | (a) | none | Overlaps C7 (exact VWAP from trades) and C5. |
| C13 | Watch mode | `quote --watch 5s` | Re-polls quotes on an interval. | Dana | (a) | none | Scope-creep check: a persistent loop. Descope fails because the one-shot `quote` already exists. |
| C14 | Order sizer | `size BTC-USD --notional 500` | Rounds a notional to base_increment and checks min/max sizes. | Dana | (a) | none | Trading-adjacent. Trading is out of scope for this keyless CLI. |
| C15 | Stablecoin peg | `peg` | Deviation from parity for USDT-USD, USDC-EUR, DAI-USD and similar pairs. | Dana, Marcus | (b) | none | A preset filter of `quote` or `movers`. |
| C16 | Price at time | `price-at BTC-USD 2024-01-01T00:00Z` | Close of the 1m candle at a timestamp, for cost basis. | Priya | (a) | none | Not grounded in the brief. `products candles --start --end` already answers it. |

## Survivors and kills

Pass 3 answers per survivor:

- C1 movers
  - Weekly use: daily for Dana and agents.
  - Wrapper or leverage: leverage. It joins 3 endpoints and ranks about 850 products by computed notional and % change.
  - Transcendence proof: no single endpoint ranks pairs or computes quote-currency notional.
  - Sibling kill: absorbs C15.
  - Buildability: hand-code.
  - Long Description: valid; `products stats-all` is an absorbed endpoint command.
- C2 quote
  - Weekly use: many times daily.
  - Wrapper or leverage: thin leverage. It adds multi-pair output, spread bps and % change, which ticker alone lacks.
  - Transcendence proof: workflow 1 explicitly asks for "one or many pairs" plus spread.
  - Sibling kill: absorbs C13 (use shell `watch`).
  - Buildability: hand-code.
  - Long Description: valid; `products ticker` exists.
- C3 depth
  - Weekly use: before every sizable order, and in agent liquidity checks.
  - Wrapper or leverage: leverage. It walks the book.
  - Transcendence proof: workflow 4 "depth within X% of mid". The raw book gives only levels.
  - Sibling kill: none.
  - Buildability: hand-code.
  - Long Description: valid; `products book` exists.
- C4 backfill
  - Weekly use: weekly or daily refresh.
  - Wrapper or leverage: leverage. It does stateful, resumable paging past the 300-row cap into SQLite.
  - Transcendence proof: Build Priority 3, and "None is a CLI with local history".
  - Sibling kill: absorbs C9 (gap count in output).
  - Buildability: hand-code.
  - Long Description: valid; `sync` is a framework command.
- C5 compare
  - Weekly use: Priya's weekly note, and agent research questions.
  - Wrapper or leverage: pure local leverage.
  - Transcendence proof: these metrics need history that no endpoint returns in one call.
  - Sibling kill: absorbs C6 (correlation-to-first column) and C12.
  - Buildability: hand-code.
  - Long Description: none.
- C7 flow
  - Weekly use: during every breakout Dana watches.
  - Wrapper or leverage: leverage. It pages, inverts maker side to taker side and aggregates.
  - Transcendence proof: the raw trades endpoint gives 1000 rows with no aggregation, and the maker-side semantics trip up most users.
  - Sibling kill: absorbs C12 (exact VWAP).
  - Buildability: hand-code.
  - Long Description: valid; `products trades` exists.
- C8 listings
  - Weekly use: Marcus weekly, and agents on a schedule.
  - Wrapper or leverage: leverage. It diffs over time, which the API cannot do.
  - Transcendence proof: workflow 5 trading status. Nothing upstream publishes a diffable change feed.
  - Sibling kill: absorbs the useful part of C10's use case for Marcus's weekly check.
  - Buildability: hand-code.
  - Long Description: none.

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description | Persona |
|---|---------|---------|-------|--------------|--------------|----------|------------------|---------|
| 1 | Market movers | `movers --quote USD --by change\|volume --limit 20 --min-volume 1000000` | 9/10 (D3 P3 F2 R1) | hand-code | Uses /products/stats (24h open/last/volume for all pairs), /products/volume-summary and /products (quote currency, status) in 3 calls. It computes % change and quote notional, then filters and ranks, with no external dependencies. `// pp:data-source live` | Brief Top Workflow 3 ("rank all products by 24h volume / % change"), Build Priority 2. CoinGecko CLIs are aggregated, not exchange-native (brief competitors). | Use this command to rank or filter all pairs by move or traded notional. Do NOT use this command for raw per-product stats; use 'products stats-all' instead. | Dana, Agent |
| 2 | Book depth and slippage | `depth BTC-USD --pct 0.1,0.5,1,2 --notional 50000` | 9/10 (D3 P3 F2 R1) | hand-code | Uses /products/{id}/book?level=2 to compute mid, spread bps, cumulative bid/ask size and notional per % band, imbalance, and walked-book average fill and slippage for `--notional`, with no external dependencies. `// pp:data-source live` | Brief Top Workflow 4 ("order book depth at level 1/2, depth within X% of mid"), Build Priority 3 ("spread/depth helpers"). | Use this command for depth, imbalance and slippage numbers. Do NOT use this command to dump raw book levels; use 'products book' instead. | Dana, Agent |
| 3 | Candle backfill | `backfill BTC-USD ETH-USD --granularity 3600 --since 365d` | 10/10 (D3 P3 F2 R2) | hand-code | Uses /products/{id}/candles in windows of 300 x granularity seconds, throttled under 10 req/s. Converts array rows to objects and upserts into a local candles table keyed (product_id, granularity, time). Resumes from the max stored time and reports rows added and no-trade gaps, with no external dependencies. `// pp:data-source live` (writes local) | Brief Build Priority 3 ("candle history backfill across the 300-candle limit into the local store"), Top Workflow 2. Competitors: "None is a CLI with local history". | Use this command to load or extend candle history in the local store. Do NOT use this command for products or currencies; use 'sync' instead. | Priya |
| 4 | Multi-pair quote | `quote BTC-USD ETH-USD SOL-USD` | 8/10 (D3 P2 F2 R1) | hand-code | Uses one /products/stats call for 24h open/last/volume plus throttled /products/{id}/ticker per pair for bid/ask. Prints last, bid, ask, spread bps, 24h % and volume per pair, with no external dependencies. `// pp:data-source live` | Brief Top Workflow 1 ("ticker / stats for one or many pairs, spread from level-1 book"). | Use this command for a compact quote on one or many pairs. Do NOT use this command for the full raw ticker payload of one pair; use 'products ticker' instead. | Dana, Agent |
| 5 | Trade flow | `flow BTC-USD --window 15m --top 5` | 8/10 (D3 P2 F2 R1) | hand-code | Uses /products/{id}/trades with cb-after cursor paging (limit 1000, bounded by `--max-pages`) until the window start. Inverts the maker `side` to taker side and computes taker-buy vs taker-sell volume, net flow, VWAP, trade count and the largest prints, with no external dependencies. `// pp:data-source live` | Brief Table Stakes (trades with cb-after pagination) and the Top Workflows liquidity focus. ccxt fetchTrades returns raw rows only. | Use this command for aggregated buy/sell pressure over a time window. Do NOT use this command to list raw trades; use 'products trades' instead. | Dana, Agent |
| 6 | Pair performance compare | `compare BTC-USD ETH-USD SOL-USD --granularity 86400 --window 90d` | 7/10 (D2 P2 F2 R1) | hand-code | Uses local candles written by `backfill` to compute total return, annualized realized volatility (stdev of log returns x sqrt(periods/yr)), max drawdown, and correlation of log returns to the first pair, with no external dependencies. It exits with a `backfill` hint when coverage is short. `// pp:data-source local` | Brief Product Thesis ("keeps candle history locally for offline analysis"), Data Layer (candles keyed product+granularity+time). | none | Priya, Agent |
| 7 | Listing and status diff | `listings --since-last` | 6/10 (D2 P2 F1 R1) | hand-code | Uses live /products against a local products_snapshot table. It reports added pairs, removed pairs, and changed fields (status, trading_disabled, cancel_only, post_only, limit_only, min_market_funds), then stores the new snapshot unless `--dry-run`, with no external dependencies. `// pp:data-source auto` | Brief Top Workflow 5 ("product increments/min sizes, trading status"). Data profile: about 850 products whose status changes over time. | none | Marcus, Agent |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| C6 Correlation matrix (`correlate`) | Duplicates `compare`; correlation to the first pair covers the weekly need without a second command. | `compare` |
| C9 Candle gaps (`gaps`) | Too thin for its own command; the gap count is folded into `backfill` output. | `backfill` |
| C10 Network lookup (`networks`) | Mostly a reshape of `currencies list` with a filter; low weekly use, no evidence of demand beyond reference lookup. | `listings` |
| C11 Conversion route (`route`) | Speculative demand. Path-finding implies trading intent outside the read-only, keyless scope. | `quote` |
| C12 Candle VWAP (`vwap`) | Approximate VWAP is inferior to the exact VWAP in `flow`; the range use case is covered by `compare`. | `flow` |
| C13 Watch mode (`quote --watch`) | Scope creep (persistent polling loop); shell `watch` around `quote` does the same. | `quote` |
| C14 Order sizer (`size`) | Trading-adjacent. Order construction is out of scope for a keyless market-data CLI. | `depth` |
| C15 Stablecoin peg (`peg`) | A preset filter of existing output with no new leverage. | `movers` |
| C16 Price at time (`price-at`) | Not grounded in the brief (score 5, research 0); `products candles --start --end` already answers it. | `backfill` |