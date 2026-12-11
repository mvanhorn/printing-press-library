# Postcodes.io CLI

**Geocode, validate and batch-enrich UK postcodes from the terminal, plus CSV enrichment, postcode diagnosis, area rollups and distance commands.**

Every postcodes.io endpoint (postcodes, outcodes, places, terminated and Scottish postcodes) as typed commands with JSON output, plus batch workflows: enrich adds geography columns to a CSV, check explains failing postcodes, rollup counts postcodes per constituency or ward, and distance and closest do the proximity math. Keyless; works against self-hosted instances too.

## Install

The recommended path installs both the `postcodes-io-pp-cli` binary and the `pp-postcodes-io` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install postcodes-io
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install postcodes-io --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install postcodes-io --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install postcodes-io --agent claude-code
npx -y @mvanhorn/printing-press-library install postcodes-io --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/maps/postcodes-io/cmd/postcodes-io-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/postcodes-io-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install postcodes-io --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-postcodes-io --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-postcodes-io --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install postcodes-io --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/postcodes-io-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/maps/postcodes-io/cmd/postcodes-io-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "postcodes-io": {
      "command": "postcodes-io-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`postcodes-io-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `POSTCODES_IO_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `POSTCODES_IO_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export POSTCODES_IO_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
postcodes-io-pp-mcp --transport http
```

Set `POSTCODES_IO_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# confirm the CLI is installed; no key needed
postcodes-io-pp-cli doctor --dry-run

# geocode one postcode
postcodes-io-pp-cli postcodes lookup SW1A2AA

# see why an old postcode fails
postcodes-io-pp-cli check "E1W 1UU" --agent

# distance between two postcodes
postcodes-io-pp-cli distance "SW1A 2AA" "EH1 2NG"

```

## Unique Features

### Batch geography
- **`enrich`** — Add latitude, longitude, district, region or any postcode field as new columns to every row of a CSV, with a per-row status.

  _Reach for this when an agent must geocode a whole file of UK addresses instead of looping single lookups._

  ```bash
  postcodes-io-pp-cli enrich customers.csv --column postcode --fields latitude,longitude,admin_district,region
  ```
- **`rollup`** — Count a list of postcodes per constituency, ward, LSOA, ICB, region or any other area field.

  _Turns a postcode list into area counts for reporting without a spreadsheet pivot._

  ```bash
  postcodes-io-pp-cli rollup signers.txt --by parliamentary_constituency_2024
  ```

### Validation
- **`check`** — Explain why a postcode fails: malformed, unknown, or terminated (with date), plus likely valid alternatives.

  _Use it to triage rejected postcodes from forms or imports instead of four separate calls._

  ```bash
  postcodes-io-pp-cli check "E1W 1UU" "SW1A2AA" --agent
  ```

### Distance and proximity
- **`distance`** — Straight-line distance between two postcodes and which admin areas they share.

  _Answers how far apart two UK postcodes are in one call._

  ```bash
  postcodes-io-pp-cli distance "SW1A 2AA" "EH1 2NG" --unit mi
  ```
- **`closest`** — Rank your own list of depots, stores or offices by distance from a postcode, optionally within a radius.

  _Use it for dispatch and catchment questions against a fixed list of sites._

  ```bash
  postcodes-io-pp-cli closest "M1 1AE" --from depots.csv --within 30mi --limit 3
  ```
- **`locate`** — Go from a town or village name to its nearest outcodes and postcodes.

  _Use it when a user names a place rather than a postcode._

  ```bash
  postcodes-io-pp-cli locate "Ryde" --limit 5
  ```

## Recipes

### Narrow a lookup to the fields you need

```bash
postcodes-io-pp-cli postcodes lookup SW1A2AA --agent --select postcode,latitude,longitude,admin_district,parliamentary_constituency_2024
```

Postcode records carry 30+ fields; select only what the task needs.

### Enrich a CSV

```bash
postcodes-io-pp-cli enrich customers.csv --column postcode --fields latitude,longitude,region
```

Adds columns and a pp_status per row.

### Count by constituency

```bash
postcodes-io-pp-cli rollup signers.txt --by parliamentary_constituency_2024 --agent
```

Area counts plus unmatched postcodes.

### Nearest depot

```bash
postcodes-io-pp-cli closest "M1 1AE" --from depots.csv --limit 1
```

Ranks your sites by distance.

## Usage

Run `postcodes-io-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `POSTCODES_IO_CONFIG_DIR`, `POSTCODES_IO_DATA_DIR`, `POSTCODES_IO_STATE_DIR`, or `POSTCODES_IO_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `POSTCODES_IO_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export POSTCODES_IO_HOME=/srv/postcodes-io
postcodes-io-pp-cli doctor
```

Under `POSTCODES_IO_HOME=/srv/postcodes-io`, the four dirs resolve to `/srv/postcodes-io/config`, `/srv/postcodes-io/data`, `/srv/postcodes-io/state`, and `/srv/postcodes-io/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:POSTCODES_IO_HOME = "C:\srv\postcodes-io"
postcodes-io-pp-cli doctor
```

Under `$env:POSTCODES_IO_HOME = "C:\srv\postcodes-io"`, the four dirs resolve to `C:\srv\postcodes-io\config`, `C:\srv\postcodes-io\data`, `C:\srv\postcodes-io\state`, and `C:\srv\postcodes-io\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "postcodes-io": {
      "command": "postcodes-io-pp-mcp",
      "env": {
        "POSTCODES_IO_HOME": "/srv/postcodes-io"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `POSTCODES_IO_DATA_DIR` overrides an explicit `--home` for that kind. Use `POSTCODES_IO_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `POSTCODES_IO_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `postcodes-io-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `postcodes-io-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `postcodes-io-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `POSTCODES_IO_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `POSTCODES_IO_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### outcodes

Outward codes (the first half of a postcode, e.g. SW1A)

- **`postcodes-io-pp-cli outcodes get`** - Look up an outcode: centroid and the districts, wards and parishes it covers
- **`postcodes-io-pp-cli outcodes nearest`** - Find outcodes nearest to a given outcode
- **`postcodes-io-pp-cli outcodes reverse`** - Reverse geocode: nearest outcodes to a longitude/latitude

### places

OS Open Names places (cities, towns, villages, suburbs)

- **`postcodes-io-pp-cli places get`** - Look up a place by its OS Open Names code
- **`postcodes-io-pp-cli places search`** - Search places by name

### postcodes

Look up, validate, search and reverse-geocode UK postcodes

- **`postcodes-io-pp-cli postcodes autocomplete`** - Autocomplete a partial postcode
- **`postcodes-io-pp-cli postcodes bulk`** - Bulk look up up to 100 postcodes in one request
- **`postcodes-io-pp-cli postcodes bulk-reverse`** - Bulk reverse geocode up to 100 coordinate pairs
- **`postcodes-io-pp-cli postcodes lookup`** - Look up a postcode: coordinates, admin district, ward, constituency, region and ONS codes
- **`postcodes-io-pp-cli postcodes nearest`** - Find postcodes nearest to a given postcode
- **`postcodes-io-pp-cli postcodes query`** - Search postcodes by prefix query
- **`postcodes-io-pp-cli postcodes reverse`** - Reverse geocode: nearest postcodes to a longitude/latitude
- **`postcodes-io-pp-cli postcodes validate`** - Check whether a postcode exists (true/false)

### random

Random postcodes and places

- **`postcodes-io-pp-cli random place`** - Get a random OS Open Names place
- **`postcodes-io-pp-cli random postcode`** - Get a random postcode, optionally within an outcode

### scotland

Scottish Postcode Directory lookups

- **`postcodes-io-pp-cli scotland <postcode>`** - Look up a Scottish postcode: Scottish Parliament constituency and SPD data

### terminated-postcodes

Postcodes that have been retired (terminated)

- **`postcodes-io-pp-cli terminated-postcodes <postcode>`** - Look up a terminated postcode: termination year/month and last known coordinates


### check


- **`postcodes-io-pp-cli check`** - Explain why a postcode fails: malformed, unknown, or terminated (with date), plus likely valid alternatives.


### closest


- **`postcodes-io-pp-cli closest`** - Rank your own list of depots, stores or offices by distance from a postcode, optionally within a radius.


### distance


- **`postcodes-io-pp-cli distance`** - Straight-line distance between two postcodes and which admin areas they share.


### enrich


- **`postcodes-io-pp-cli enrich`** - Add latitude, longitude, district, region or any postcode field as new columns to every row of a CSV, with a per-row status.


### locate


- **`postcodes-io-pp-cli locate`** - Go from a town or village name to its nearest outcodes and postcodes.


### rollup


- **`postcodes-io-pp-cli rollup`** - Count a list of postcodes per constituency, ward, LSOA, ICB, region or any other area field.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`postcodes-io-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`postcodes-io-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`postcodes-io-pp-cli learnings list`** - Inspect taught rows
- **`postcodes-io-pp-cli learnings forget <query>`** - Undo a teach
- **`postcodes-io-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`postcodes-io-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`postcodes-io-pp-cli teach-pattern`** - Install a query/resource template up front
- **`postcodes-io-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `POSTCODES_IO_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `postcodes-io-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
postcodes-io-pp-cli outcodes get SW1A

# JSON for scripting and agents
postcodes-io-pp-cli outcodes get SW1A --json
# Filter to specific fields by name
postcodes-io-pp-cli outcodes get SW1A --json --select outcode,admin_district

# Dry run — show the request without sending
postcodes-io-pp-cli outcodes get SW1A --dry-run

# Agent mode — JSON + compact + no prompts in one flag
postcodes-io-pp-cli outcodes get SW1A --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
postcodes-io-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `postcodes-io-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/postcodes-io-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\postcodes-io-pp-cli\config.toml` on Windows; `--home`, `POSTCODES_IO_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `POSTCODES_IO_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `POSTCODES_IO_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Postcode not found (exit 3)** — Run postcodes-io-pp-cli check <postcode> to see whether it is malformed, unknown or terminated
- **Bulk request rejected** — Bulk endpoints accept 100 items per request; use enrich or rollup, which chunk automatically

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**postcodes.io (official server)**](https://github.com/ideal-postcodes/postcodes.io) — TypeScript (1421 stars)
- [**@stevegoossens/postcodes.io**](https://github.com/stevegoossens/postcodes.io) — TypeScript (1 stars)
- [**postcodesio-client-node**](https://github.com/jamescun/postcodesio-client-node) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
