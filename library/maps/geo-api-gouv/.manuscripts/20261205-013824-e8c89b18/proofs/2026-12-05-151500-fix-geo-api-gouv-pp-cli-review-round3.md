# geo-api-gouv review round 3 (Greptile 4/5)

Fixed:
- Local list reads now reject `nom` (fuzzy API name search) with the existing "use --data-source live" error instead of returning exact-equality matches or an empty success.
- `rank --by density` sorts on the unrounded density; the output field is still rounded to 0.1.
- `readStdinLines` reads one byte past the 8 MiB cap and returns a usage error instead of truncating `audit-codes`, `resolve` and `postcode-check` batches.
- `near` rejects NaN/Inf latitude, longitude and radius before opening the mirror.

Tests: `internal/cli/geo_review_round2_test.go` (one behavior test per fix). gofmt, go vet, go build, go test pass. Live dogfood `--level full`: 126/126 pass, acceptance marker refreshed.
