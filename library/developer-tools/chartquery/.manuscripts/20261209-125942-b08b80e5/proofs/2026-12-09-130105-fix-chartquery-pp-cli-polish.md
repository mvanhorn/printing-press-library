# ChartQuery polish (before the live gate)

Polish ran on the final tree before the user's live run, so the phase5 marker the live gate writes covers it.

| | Before | After |
|---|---|---|
| Scorecard | 84 | 87 |
| Verify | 44/44 | 44/44 |
| Dogfood | WARN (dead helpers) | PASS |
| Dead code | 2/5 | 5/5 |
| gosec (hand-written) | 4 | 0 |
| go vet | 0 | 0 |

Fixes: refill/shares/spend help and MCP copy aligned with research.json; spend `since` printed as RFC3339 seconds;
qrcode/barcode `--data` help corrected (spec.json, promoted files, tools.go, tools-manifest.json); ChartQuery casing in
auth/usage/MCP server name; qrcode Short no longer cut at "https://example."; filepath.Clean plus #nosec G304 on
user-supplied paths in batch.go/build.go; 0750 output dirs; 4 dead helpers removed; spec_checksum updated; stage rebuilt.

Left for generator retro: 61 gosec findings in generated files; dogfood writes which.go unformatted and cuts the qrcode
sentence at the URL dot; applyResponsePath/responsePathPaginatedClient still unused; renderer `--share --json` refused as
binary in 10 generated files; pp:happy-stdin accepts only JSON; no root --data-source flag without syncable resources.

Live matrix: not exercised (no key here). ship_recommendation: ship, pending the live gate.
