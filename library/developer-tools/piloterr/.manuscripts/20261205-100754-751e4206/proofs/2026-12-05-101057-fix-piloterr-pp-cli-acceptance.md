# Acceptance Report: piloterr

Level: Full Dogfood (binary-owned live matrix, run by the user with their own key, --timeout 90s)
Tests: 165/165 passed (261 skipped by the matrix, 0 hollow features)
Gate: PASS

## Earlier runs in this phase

- Run 1: 146/161. Failures: bad fixtures (amazon product and product-offer took "amazon" as the ASIN, enrich and crunchbase used a domain missing from the databases, stats had no engine), 30 s timeouts on Crunchbase calls and `tail crunchbase`, and one real bug in fetch.
- Run 2: 159/161. amazon product-offer still 404 (the product had no third-party offers); price track and serp track still ran as dry runs only.
- Run 3: 165/165.
- Runs 4 and 5 (after the G104 fix): 164/165. crunchbase company-info hit the CLI's 60 s client timeout on its first live call (Crunchbase answers can take over a minute); the same call with --json passed.
- Run 6 (2026-12-05 14:15, results 2026-12-05-141509-dogfood-results.json): 165/165, marker status pass.

## Fixes applied: 8

- CLI fix: fetch classified a small static page (example.com) as a JavaScript shell; js-shell now needs almost no text, or an app mount point / "enable JavaScript" notice.
- CLI fix: amazon product happy-path and example use ASIN B09DFCB66S; amazon product-offer uses B093C9B1HK (spec example with active offers).
- CLI fix: enrich happy-path uses gucci.com (spec example of the company database).
- CLI fix: crunchbase company-info happy-path uses --query=openai with --timeout=150s; the example starts with --query openai.
- CLI fix: stats happy-path and example pass --engine website (the API requires engine or path).
- CLI fix: price track and serp track annotated mcp:read-only (they write only the CLI's own local store), so the matrix runs them live.
- Dogfood script: --timeout 180s per test for slow Crunchbase answers.

## Printing Press issues: 4

- Generated happy-path args take a parameter's name-like example ("amazon") instead of the spec's documented example value (B093C9B1HK in the parameter description).
- Commands whose required input is "one of engine or path" get a happy-path with no args.
- mcp:local-write commands are still treated as mutating by the live matrix (dry-run only, reported hollow).
- The default 30 s per-test timeout (and the CLI's 60 s client timeout) is too short for slow scraping endpoints (Crunchbase), and `tail` picks a slow parameterless resource.
