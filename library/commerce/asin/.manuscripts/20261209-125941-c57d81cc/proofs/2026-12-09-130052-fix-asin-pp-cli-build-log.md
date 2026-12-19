Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# asin-pp-cli build log

## Built
- Generated surface (spec): account, amazon (/search, renamed via x-pp-resource), history, offers get|fetch, products list|get|track|update|delete|check product.
- Hand-written core `internal/cli/asin_core.go`: marketplace normalisation, ASIN / Amazon link / short-link parsing, local tables (`internal/store/extras.go`: as_price_points, as_offer_snapshots), a recording RoundTripper that files history, offers and product answers from every command, credit math (checksPerMonth), error-code hints (asinErrorHint) and shared output helpers.
- Transcendence rows (all 6): `verdict` (live, free history), `drops` (local), `watch add` (live, preview by default, --apply), `budget` (live account + local watchlist), `watch set` (live, preview by default, --apply), `offers diff` (live free GET, --fetch opts into 1 credit).
- Absorbed rows hand-written: `request` (row 12, GET/POST/PATCH/DELETE), `wait` (row 14, polls GET /products/{id}).
- Tests: `internal/cli/asin_test.go` (ref parsing, quantile/percentile, verdict rule, target rules, watch add/set planning, where filters, offer diff, budget, an httptest end-to-end over verdict, watch add, products list, watch set, drops). go vet clean, 1491 tests pass.

## Decisions
- watch add and watch set only preview unless --apply, so the live matrix never adds or patches products (pp:preview-happy-path).
- The live runner does not pass --allow-destructive: products delete never hits the account's real products.
- `helpers.go` carries one hand edit at the top of classifyAPIErrorOnly (`asinErrorHint`); a regenerate would drop it.

## Deferred
- None of the approved rows. No skipped body fields: every documented POST/PATCH field has a flag.

## Generator limitations seen
- `/search` collides with the reserved `search` command; needed `x-pp-resource: amazon`.
- request and wait were not emitted for this spec and were written by hand.

## Changes after shipcheck (phases 14-17)
- Marketplace table keyed by Amazon store domain; `research/documented-urls.txt` documents the store and short-link hosts parsed offline.
- `store.ReplaceProduct` (extras.go): product answers replace the stored copy, so nulls (cleared target, fixed last_error) land locally.
- watch set: full requested change sent to every selected product on --apply (local copy can be stale); unknown ids no longer silently skipped; links never match another marketplace's product.
- watch add / watch set: `--dry-run` prints the offline plan; bulk loops stop on context cancel, 429, 402 and quota codes, including during target-rule history reads.
- Recording transport returns body read errors and passes bodies over 16 MB through untouched.
- drops: filters always listed (`[]` when none); `--since` strict parsing, capped at 3650 days.
- offers diff keeps each seller's cheapest offer on both sides.
- products_get.go: removed the spec-example id from pp:happy-args (generated file, hand edit).

## After live run 1 (148/150)
- `offers fetch` example/happy path: B09DFCB66S -> B0D3J85SX4 (Beats Solo Buds, from the live amazon.com search); Amazon has no B09DFCB66S product on .com for POST /offers (product_not_found, refunded). Other commands keep B09DFCB66S, which answers for history, offers get/diff and verdict.
- Live runs 2-4: amazon.com POST /offers answers product_not_found for real products (asin.dev bug); amazon.de works. offers fetch example -> B0CQTJ59FR on de.
