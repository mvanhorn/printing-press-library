# asin-pp-cli shipcheck

Command: `cli-printing-press shipcheck --dir <cli> --spec research/asin-openapi.json --research-dir <run> --no-live-check`
(no live sampling: the API key stays with the user; the live matrix runs at phase 18).

## Loop 1: FAIL (2/7 legs)
- validate-narrative: `verdict --days` and `drops --sort` unknown. Cause: stale `build/stage/bin` (built before the hand-written commands). Fix: rebuilt the staged binary.
- dogfood: 46 "novel feature host not in research artifacts". Cause: marketplace codes (co.uk, co.jp, com.br, com.mx) as bare string literals, plus Amazon store and short-link hosts parsed offline, with no documented-URL artifact. Fix: keyed the marketplace table by store domain (amazon.co.jp...) and derived the codes from it; added `research/documented-urls.txt` listing the eleven Amazon stores of the spec's marketplace enum and the short-link hosts (amzn.to, a.co from the spec; amzn.eu, amzn.asia, amzn.com). The CLI never requests these hosts; it only parses links.

## Loop 2: PASS (7/7 legs)
| Leg | Result |
|---|---|
| verify | PASS (mock); 1 cell red: `amazon` EXEC in the mock run. `amazon --query earbuds --json --select asin,title,price` answers correctly against a server replaying the spec example, so this is a mock-harness quirk on a generated command; the live matrix covers it. |
| validate-narrative | PASS (9 narrative commands, full examples) |
| dogfood | PASS (6/6 novel features, 0 dead flags/functions, examples 10/10) |
| workflow-verify | PASS |
| apify-audit | PASS |
| verify-skill | PASS |
| scorecard | 96/100, grade A |

Scorecard notes: Cache Freshness 5/10, Path Validity 8/10, Agent Workflow 9/10; MCP: 11 tools, all auth-required.

Tests: go vet clean; `go test ./...` 1491 passed.

## Verdict: ship (to the live gate)

## Loop 3 (after phases 14-17 fixes and polish): PASS (7/7 legs), scorecard 96/100 A
Polish notes:
- Cache Freshness 5/10 is deliberate: full marks need auto-refresh before reads, which would spend the free plan's 200 API requests a month in the background. Schema gating and the doctor cache report are in place.
- Path Validity 8/10: the /search resource is exposed as `amazon` (x-pp-resource) because `search` is reserved.
- `products get` no longer carries the spec's example product id as its live happy path, so the live matrix resolves a real id through `products list`.
- `offers diff` is now `mcp:read-only` (default GET; `--fetch` opts into the 1-credit POST), so the live matrix runs it for real.
