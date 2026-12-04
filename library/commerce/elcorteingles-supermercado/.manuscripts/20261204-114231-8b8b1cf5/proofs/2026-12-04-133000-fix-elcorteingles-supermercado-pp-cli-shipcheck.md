# Shipcheck: elcorteingles-supermercado-pp-cli

## Result
- shipcheck umbrella: PASS (7/7 legs: verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard), 2 loops.
- Scorecard: 92/100 Grade A (loop 1: 92). Gap: Insight 4/10.
- verify: PASS. dogfood: WARN only for generated dead helper retainCLIQueryParams and sync with no resources (ledger is write-populated by design).
- validate-narrative --strict --full-examples: 8 ok, 1 unsupported (auth login --chrome, side-effectful).

## Live sample probe
- scorecard --live-check ran in an environment without the user's credentials: products match / cart check returned HTTP 403 (Akamai, no session). Same binary with real credentials returns correct output (verified by running build/stage/bin directly).
- Fix applied: 401/403 now map to exit 4 (auth) with a hint to run 'auth login --chrome' (eciErr).

## Behavioral verification (real account, state restored)
- products match: azeite -> "Azeite Virgem Extra garrafa 1 L - El Corte Inglés" (matched); "2 kg laranjas" -> Laranja ~250 g, 8 pieces; "6 iogurtes naturais" -> Iogurte Natural Pack, qty 6.
- lists add-text: 2 written, visible in lists get; lists remove x2 restored the list.
- cart add-list / cart set / cart check / cart swap --dry-run / lists to-cart --dry-run / usual / deals: correct output; cart clear --yes -> 0 lines.

## Fixes this phase
- Auth-aware error mapping for 401/403.

## Verdict
ship
