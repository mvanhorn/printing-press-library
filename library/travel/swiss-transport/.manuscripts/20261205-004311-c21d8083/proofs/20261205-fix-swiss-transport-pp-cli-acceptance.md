# Phase 5 acceptance: swiss-transport-pp-cli

- Level: full live matrix (`dogfood --live --level full`), keyless API, auth none.
- Run 1: FAIL 135/140. trip and formation ran with no inputs (HTTP 400 exit 5); fare had no runnable example (needed stdin).
- Fixes: trip gets `pp:happy-args --number=707` and real examples; formation declares `--id=example-value` (trip ids are per-day, no portable fixture); fare gains `--from/--to` to price the next connection, alongside `--stdin`.
- Run 2: PASS 139/139, 0 failed, 109 skipped (help-only or fixture-blocked rows). Marker: phase5-acceptance.json status pass.
- Gate: PASS.
- Review round 1 (Greptile, 4 findings: last backward search, walk duration as string, coach stop fallback, special trains): fixed with unit tests; publish live gate rerun PASS 139/139.
- Review round 2 (Greptile: last completion flag on the backward path): fixed; publish live gate rerun PASS 139/139.
