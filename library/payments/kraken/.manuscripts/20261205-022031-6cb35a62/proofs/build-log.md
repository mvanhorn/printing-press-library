# kraken-pp-cli build log (Phase 3)
- Generated from the official Kraken OpenAPI filtered to 13 GET /public/* endpoints (13 typed commands under `public`).
- Hand-authored client fix: internal/client/kraken_envelope.go unwraps {"error":[],"result":...} and maps non-empty Kraken error arrays (HTTP 200) to typed APIErrors (400/403/429/503) so commands exit non-zero. Test: kraken_envelope_test.go.
- Novel commands (all hand-code, manifest transcendence rows 1-6): book depth, book impact, tape, movers, health, candles (+ candles pull). Shared helpers in kraken_market.go; unit tests in kraken_novel_test.go.
- Manifest corrections (agent decision under overnight batch authorization 2026-12-05): absorbed row 14 moved from framework tail (no pollable resources) to movers --pairs; row 15 moved from framework sync (not emitted) to candles pull local store.
- Phase 3 gate: all approved command paths resolve; dogfood novel_features_check planned 6 / found 6.
