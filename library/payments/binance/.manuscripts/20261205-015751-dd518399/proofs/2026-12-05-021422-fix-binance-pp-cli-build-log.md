Manifest transcendence rows: 5 planned, 5 built. Phase 3 will not pass until all 5 ship.

# binance-pp-cli build log

Built:
- Generated: all 14 keyless /api/v3 market endpoints (ping, time, exchange-info, depth, trades, agg-trades, klines, ui-klines, avg-price, ticker price/book/rolling/ticker24hr/trading-day) against https://data-api.binance.vision.
- Hand-written (internal/cli/binance_market.go shared helpers + tests): movers, book, rules (with --price/--qty order check), candles (SQLite kline cache table binance_klines with gap fill and --gaps report), pulse.

Spec edits (pre-generate): trimmed official binance-api-swagger spot_api.yaml to keyless market endpoints; dropped historicalTrades (needs X-MBX-APIKEY, 404 on data-api), all signed/sapi endpoints, securitySchemes; set clean operationIds/summaries with request weights; x-learn symbol seeds.

Generator limitations found:
- classifyGlobalParams drops an optional query param present on >80% of endpoints (here optional `symbol` on the 6 ticker/exchangeInfo endpoints). Workaround: schema default "" on optionalSymbol so isGlobalFilterCandidate skips it.
- Endpoint descriptions starting with a markdown table rendered as Short "| Limit | Weight(IP)"; fixed by authoring summaries.

Deferred: none. Skipped body fields: none (GET only).
