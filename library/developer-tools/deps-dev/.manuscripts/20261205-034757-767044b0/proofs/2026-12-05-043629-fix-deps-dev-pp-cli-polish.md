# Polish pass: deps-dev-pp-cli

Scorecard 81 -> 81, verify 100% -> 100% (41/41), tools-audit 0 pending, PII-audit 0, go vet clean, gosec on hand-written files 6 -> 0.

Fixes applied:
- identify.go: narrow #nosec annotations with reasons for MD5/SHA1 content-hash lookups and the user-supplied artifact path; explicit _ = f.Close().
- affected.go: report canonical advisory ids as cached; matching stays case-insensitive.
- audit.go: --fail-on help documents that advisories with no CVSS v3 score never trip the gate.
- which.go: gofmt whitespace alignment (generated file).

Skipped (generator retro candidates): dead flag maxAge and dead helpers in generated root.go/helpers.go; 48 gosec findings in generated files; verify mock harness cannot execute multi-endpoint novel commands (live dogfood covers them); which.go emitted without gofmt.

ship_recommendation: ship
