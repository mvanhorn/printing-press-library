module github.com/mvanhorn/printing-press-library/library/productivity/concur

go 1.26.6

require (
	github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4
	github.com/pelletier/go-toml/v2 v2.2.4
	github.com/spf13/cobra v1.9.1
	github.com/spf13/pflag v1.0.6
)

require modernc.org/sqlite v1.37.0

require (
	github.com/mark3labs/mcp-go v0.57.0
	github.com/refraction-networking/utls v1.8.3-0.20260301010127-aa6edf4b11af
	golang.org/x/net v0.62.0
)

// x/sys is a DIRECT dependency for token-bearing bundles: the read-time
// credentials-perms guard's Windows surface (internal/cliutil/creds_perms_windows.go)
// imports golang.org/x/sys/windows. Emitted as a direct require (no // indirect)
// so a freshly generated bundle's go.mod is correct out of the box, WITHOUT a
// manual `go mod tidy`. The version matches the transitive floor below so a
// single x/sys version is pinned. NOTE (go mod tidy GOOS caveat): the import is
// behind `//go:build windows`, so running `go mod tidy` under GOOS=linux/darwin
// re-marks this // indirect (that GOOS compiles no file that imports it); under
// GOOS=windows it stays direct. That is tolerated churn, NOT a bug to "fix".
require golang.org/x/sys v0.49.0

require golang.org/x/crypto v0.58.0 // indirect

require (
	github.com/andybalholm/brotli v1.2.7 // indirect
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/google/jsonschema-go v0.4.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/ncruces/go-strftime v0.1.9 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2 // indirect
	github.com/spf13/cast v1.7.1 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/exp v0.0.0-20250305212735-054e65f0b394 // indirect
	golang.org/x/text v0.43.0 // indirect
	modernc.org/libc v1.62.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.9.1 // indirect
)
