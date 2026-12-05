# ebi-ena-pp-cli polish (phase 19)

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

---POLISH-RESULT---
scorecard_before: 93
scorecard_after: 93
verify_before: 100
verify_after: 100
fixes_applied:
- enaGetRows re-fetches an empty result past the response cache (enaGetRowsFresh) so a cached transient empty body is not reported as "no records"
- audit cross-checks rows_scanned against ENA /count (5s budget, advisory), retries /search once on mismatch, emits ena_count and a note
- gofmt applied (audit.go, which.go)
ship_recommendation: ship
---END-POLISH-RESULT---

Post-polish: go build, go vet, go test ./internal/cli (262 passed). Live dogfood re-run follows (phase5-acceptance.json re-minted).
