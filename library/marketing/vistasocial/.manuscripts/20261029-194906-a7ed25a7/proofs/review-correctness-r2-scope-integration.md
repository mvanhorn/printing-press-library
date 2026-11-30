# R2 — snapshot authentication scope integration

Integrated the security runtime's session pinning with capture/sync scope selection. Source frozen for consolidated R3 review.

Exact files changed:

- `internal/cli/vista_snapshot.go`: resolve authentication scope before the default DB path; validate current scope and bound-client scope before capture, before every request, and after fetching before opening/persisting the DB. Immutable REST AuthHeader credentials are hashed with the same convention as vista.ScopeKey, so client A cannot be paired with freshly loaded scope B. Errors omit credential values.
- `internal/cli/vista_sync.go`: resolve scope before DB path, then use the same capture validation for every selected operation.
- `internal/cli/vista_snapshot_test.go`: existing mocked capture fixtures now carry real synthetic local authentication scope instead of an invented scope string.
- `internal/cli/vista_snapshot_scope_test.go` (new): change synthetic local OAuth credentials before fetch or during the response; change REST config after binding client A or during a response. All mismatches must abort without creating any snapshot/mirror DB. A stable REST control still persists correctly. The custom in-memory RoundTripper performs no network or account operations.

Passed with `GOTOOLCHAIN=go1.26.10`:

- `go test -race ./internal/cli -run 'TestVistaSnapshot|TestVistaSync' -timeout 60s` (1.759s)
- `go build ./cmd/...`

No account HTTP/writes, confirmation flags, publication or git actions. The earlier test attempt used plaintext mock URLs and was rejected by the client's HTTPS credential policy before reaching its in-memory transport; tests now use HTTPS URLs with the same no-network transport.
