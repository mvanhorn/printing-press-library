# Is my website post-quantum? CLI

CLI Printing Press generated the Go scaffold. The source contract in `spec.yaml` describes the original check endpoint. Preserve these behaviors when regenerating.

- `check` reads from the configured service. Keep hosted cache-miss handling specific to the hosted endpoint and upstream response. The original instance handles TLS probes and scoring.
- The local instance uses the same GET route. Its cache can return an earlier observation. Keep `scannedAt` intact in JSON.
- `diff` is local-only. It accepts native reports and the CLI envelope, requires a shared domain, and distinguishes a missing field from a null value.
- Fixture reports under `testdata` are synthetic. Live proof uses the hosted endpoint and a loopback instance of the upstream scanner.

Run `go test -count=1 ./...` and `go vet ./...` after source changes. See README for local activation.

`promoted_check.go` applies the hosted-check customization tracked in `.printing-press-patches/hosted-check.json`. On regeneration, preserve the live source, CLI cache bypass, domain validation, compact projection and hosted cache-miss link. The handler delegates 403 interpretation to `reportCheckError` in `report_workflow.go`.
