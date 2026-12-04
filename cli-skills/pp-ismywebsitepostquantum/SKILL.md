---
name: pp-ismywebsitepostquantum
description: "Printing Press CLI for Ismywebsitepostquantum. Read the upstream post-quantum TLS and certificate score for a domain."
author: "bobe"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - ismywebsitepostquantum-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/monitoring/ismywebsitepostquantum/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Is my website post-quantum? CLI

Use the library installer or follow the adjacent README to build the CLI from source.

## Prerequisites: Install the CLI

This skill drives the `ismywebsitepostquantum-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install ismywebsitepostquantum --cli-only
   ```
2. Verify: `ismywebsitepostquantum-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.11 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/monitoring/ismywebsitepostquantum/cmd/ismywebsitepostquantum-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Query the upstream scoring report, run a check through a local instance, and compare two observations.

## When Not to Use This CLI

Use the web app to start scans on the public deployment. For terminal-initiated scans, use the upstream project running on loopback with `ISMYWEBSITEPOSTQUANTUM_BASE_URL` pointing at that process.

## Unique Capabilities

These capabilities aren't available in any other tool for this API.

### Saved reports
- **`diff`** — Compare changes in TLS settings and scores across two saved reports for the same domain.

  _Check changes between observations without making a network request._

  ```bash
  ismywebsitepostquantum-pp-cli diff --json testdata/before.json testdata/after.json
  ```

## Command Reference

- `ismywebsitepostquantum-pp-cli check --domain vercel.com --json` returns the upstream report under `results`. Use the web scan link when the public API returns a cache miss.
- `ismywebsitepostquantum-pp-cli diff before.json after.json --json` compares saved full reports for one domain without contacting the service. The timestamps identify both observations.

## Auth Setup

The hosted service provides cached reports without credentials. For uncached checks, use the upstream web app or an operator-run local instance.

Run `ismywebsitepostquantum-pp-cli doctor` to verify setup.

## Agent Mode

`check --json` returns the full report in `results` and records the response source in `meta`. The upstream `scannedAt` field is the time of the observation. Preserve the full response for comparison.

`diff --json` reads two local files and reports the observation times and changed values. `diff --agent` adds a provenance envelope. Inspect command help with `ismywebsitepostquantum-pp-cli check --help` or `ismywebsitepostquantum-pp-cli diff --help`.

## MCP

The local Go module can build the server from `./cmd/ismywebsitepostquantum-pp-mcp`. Its default transport is stdio. File comparison is available in the CLI.
