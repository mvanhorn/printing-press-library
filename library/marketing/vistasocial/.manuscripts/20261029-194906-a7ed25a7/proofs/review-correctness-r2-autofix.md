# Correctness/reliability — R2 writable DSN autofix

1 finding autofixed in-place in round 2. Only these owned files changed:

- `internal/store/store.go`: OpenWithContext uses the escaped writable DSN helper.
- `internal/store/vista_readonly.go`: one shared absolute file-URI constructor for read/write paths, with fixed write mode/lock/pragmas added through URL query values. Busy-timeout pragma stays before journal-mode conversion.
- `internal/store/vista_readonly_test.go`: write/read round trips using absolute and relative filenames containing literal `?`, `#`, and `%`, including query-like text. Checks the exact requested file, rejects a truncated sibling file, and verifies 0600 on the actual DB and sidecars where Unix modes apply.

Final checks passed with `GOTOOLCHAIN=go1.26.10`:

- `go test -race ./internal/store` (12.971s)
- `go build ./cmd/...`

Source frozen for consolidated round 3 review. No account HTTP/writes, confirmation flags, publication or git actions. Other R2 findings remain with their assigned owners. Generator provenance of the raw DSN concatenation is recorded in the R2 review artifact.
