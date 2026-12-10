# asin-pp-cli polish

Polish ran before the live gate, so the user's live run would land on the final tree (same order as the Veille and CaptureKit runs). It was not re-run after the live pass: any source edit would void phase5-acceptance.json.

phase3_transcendence_rows_planned: 6
phase3_transcendence_rows_built: 6
phase3_transcendence_rows_missing: []
prior_sub60_reprint: false
partial_transcendence_override: none

Before / after (see the shipcheck report): shipcheck FAIL 2/7 -> PASS 7/7; scorecard 96/100 (A) at each passing loop; dead code 0; verify-skill and validate-narrative pass.
Fixes: documented hosts, preview-by-default dry-run, products get happy path, offers diff read-only, drops filters, 12 code-review findings, README/SKILL corrections.
Remaining by design: Cache Freshness 5/10 (no auto-refresh on a 200-requests-a-month free plan); Path Validity 8/10 (/search exposed as `amazon`).
Live gate: 150/150 (2026-12-09 17:41 UTC, 0 credits).
Verdict: ship.
