Manifest transcendence rows: 6 planned, 6 built. Phase 3 will not pass until all 6 ship.

# Build log: us-treasury-fiscaldata-pp-cli

Built:
- Generated: 186 table commands across 54 dataset resources (single-table datasets promoted to the dataset command), plus `catalog` (metadata catalog). Shared flags --fields --filter --sort --page --page-size --all; page[number]/page[size] pagination.
- Hand-code (internal/cli): debt change, debt limit, cash balance, fx rate, deficit ytd, catalog fields; shared parsing in fiscal_helpers.go with unit tests (fiscal_helpers_test.go).
- Live-verified 2026-12-05: debt change (2025-12-31 -> 2026-12-03, +5.96%), debt limit (headroom 499,327M = 41,103,996 - 40,604,669, hand-checked), cash balance (TGA 888,126M), fx rate canada (1.418, 2500 CAD = 1763.05 USD), deficit ytd (FY2027 Oct vs FY2026 Oct), catalog fields debt_to_penny.

Deferred: none. Skipped body fields: none (all endpoints are GET).
Generator notes: generate --validate failed once on shared GOCACHE (~/.cache/printing-press/go-build) corruption from concurrent lanes; rerun with a private GOCACHE passed every gate.
