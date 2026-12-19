# Polish (phase 5.5): piloterr-pp-cli

Run by the printing-press-polish skill (forked), mid-pipeline, no Go file changed.

Scorecard 95 -> 95; verify 100% -> 100% (63/63); dogfood PASS; verify-skill 0; tools-audit 0 pending; PII audit 0; go vet 0.
gosec: 7 findings in hand-written code (G104, unchecked rows.Close in internal/cli/history.go:71,77,118,125 and internal/cli/piloterr_core.go:867,874,877), 61 in generated code (retro).

Fixes applied (docs only):
- README: Authentication section (dashboard, x-api-key header, PILOTERR_API_KEY, auth set-token/status/logout, free usage check).
- README: Configuration table lists every environment variable the source reads.
- SKILL Auth Setup: no longer claims `auth setup` prints a URL; points to the dashboard.

Skipped on purpose: generated auth.go has no setup URL (spec + regeneration); gofmt drift in generated which.go (retro); scorecard live check and output review (need the live API; the user's 165/165 run covers this source).

Ship recommendation: hold, only because of the 7 low G104 findings (the fix is a Go edit that voids the live marker).

## Follow-up (user chose "fix and rerun")

The 7 G104 findings are fixed: early returns use `_ = rows.Close()`, and the final close returns its error when `rows.Err()` was nil (history.go listRequests and spendByDay, piloterr_core.go spendByPath). Build, vet, tests and shipcheck (7/7) pass. gosec is not installed locally, so the fix was confirmed by searching the source; a new full live run is required for the marker.

## Final state

Full live run 165/165 on the final source (2026-12-05 14:15; the only later edit before it was the Crunchbase test timeout). Shipcheck 7/7. No open findings in hand-written code.

Ship recommendation: ship. remaining_issues: none in hand-written code (61 gosec findings in generated code are generator retro items). further_polish_recommended: no.
