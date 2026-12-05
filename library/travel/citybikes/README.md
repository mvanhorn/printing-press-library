# CityBikes CLI

**Live bike and dock availability for bike-share networks worldwide, with nearest-station ranking, trip checks, and local history.**

CityBikes tracks hundreds of bike-share systems. This CLI finds the network for a city, ranks the nearest stations with bikes or free docks with 'nearest', pairs pickup and dropoff with 'trip', and keeps local snapshots so 'history' can show when a station is usually empty. No API key.

## Install

The recommended path installs both the `citybikes-pp-cli` binary and the `pp-citybikes` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install citybikes
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install citybikes --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install citybikes --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install citybikes --agent claude-code
npx -y @mvanhorn/printing-press-library install citybikes --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/travel/citybikes/cmd/citybikes-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/citybikes-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install citybikes --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-citybikes --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-citybikes --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install citybikes --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/citybikes-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install both binaries and configure the MCP server manually. The MCP server runs `citybikes-pp-cli` for commands such as `nearest` and `trip`, so the CLI must be on your PATH (or set `CITYBIKES_CLI_PATH`).


```bash
go install github.com/mvanhorn/printing-press-library/library/travel/citybikes/cmd/citybikes-pp-cli@latest
go install github.com/mvanhorn/printing-press-library/library/travel/citybikes/cmd/citybikes-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "citybikes": {
      "command": "citybikes-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`citybikes-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `CITYBIKES_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `CITYBIKES_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export CITYBIKES_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
citybikes-pp-mcp --transport http
```

Set `CITYBIKES_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No authentication. The public API allows about 300 requests per hour per client, so sync the network catalog once with 'sync --resources networks' and the geo commands reuse it.

## Quick Start

```bash
# Confirm the CLI is installed and configured
citybikes-pp-cli doctor --dry-run

# Cache the network catalog locally to save rate-limited calls
citybikes-pp-cli sync --resources networks

# Find the network id for a city
citybikes-pp-cli networks find --city Barcelona

# Live stations with at least 3 bikes
citybikes-pp-cli stations bicing --min-bikes 3 --limit 10

# Closest stations with a bike to a point
citybikes-pp-cli nearest --lat 41.3851 --lng 2.1734 --min 1

```

## Unique Features

### Find a bike now
- **`nearest`** — Rank the closest stations with a free bike (or a free dock) to any coordinates, using the network whose centre is closest unless you pass --network.

  _Reach for this when a user asks where the closest available bike or dock is._

  ```bash
  citybikes-pp-cli nearest --lat 41.3851 --lng 2.1734 --min 2 --agent
  ```
- **`networks find`** — Find bike-share networks by city, country, operator, GBFS feed, or distance from a point.

  _Use it to learn which bike-share systems operate in a city or country before asking for stations._

  ```bash
  citybikes-pp-cli networks find --country ES --agent
  ```
- **`trip`** — Pair the closest pickup station with bikes near your origin and the closest dropoff with free docks near your destination.

  _Use it when a user wants to ride from A to B and needs a bike at A and a dock at B._

  ```bash
  citybikes-pp-cli trip --from-lat 41.3851 --from-lng 2.1734 --to-lat 41.4036 --to-lng 2.1744 --agent
  ```

### System insight
- **`summary`** — Health totals for a network: bikes, free docks, empty and full stations, e-bikes, share of docks holding a bike, and stale stations.

  _Use it to answer how busy or depleted a whole system is right now._

  ```bash
  citybikes-pp-cli summary bicing --agent
  ```
- **`history`** — See how a station's bikes and docks changed over time, or its typical availability by hour of day, from snapshots this CLI records on each live fetch.

  _Use it to answer whether a station is usually empty or full at a given time._

  ```bash
  citybikes-pp-cli history bicing --by-hour --agent
  ```

## Recipes

### Bike near me

```bash
citybikes-pp-cli nearest --lat 48.8566 --lng 2.3522 --min 2 --limit 5
```

Five closest Velib stations with at least two bikes.

### Free dock at the destination

```bash
citybikes-pp-cli nearest --lat 40.7580 --lng -73.9855 --network citi-bike-nyc --dock --min 1
```

Closest Citi Bike stations with a free dock near Times Square.

### Narrow a network payload

```bash
citybikes-pp-cli networks get divvy --agent --select id,name,stations.name,stations.free_bikes
```

Pulls only station names and bike counts from a large network response.

### Networks in a country

```bash
citybikes-pp-cli networks find --country DE --gbfs
```

German networks that publish a GBFS feed.

### System health

```bash
citybikes-pp-cli summary citi-bike-nyc
```

Totals, empty and full stations, and the share of docks holding a bike for Citi Bike.

## Usage

Run `citybikes-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CITYBIKES_CONFIG_DIR`, `CITYBIKES_DATA_DIR`, `CITYBIKES_STATE_DIR`, or `CITYBIKES_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CITYBIKES_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CITYBIKES_HOME=/srv/citybikes
citybikes-pp-cli doctor
```

Under `CITYBIKES_HOME=/srv/citybikes`, the four dirs resolve to `/srv/citybikes/config`, `/srv/citybikes/data`, `/srv/citybikes/state`, and `/srv/citybikes/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CITYBIKES_HOME = "C:\srv\citybikes"
citybikes-pp-cli doctor
```

Under `$env:CITYBIKES_HOME = "C:\srv\citybikes"`, the four dirs resolve to `C:\srv\citybikes\config`, `C:\srv\citybikes\data`, `C:\srv\citybikes\state`, and `C:\srv\citybikes\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "citybikes": {
      "command": "citybikes-pp-mcp",
      "env": {
        "CITYBIKES_HOME": "/srv/citybikes"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `CITYBIKES_DATA_DIR` overrides an explicit `--home` for that kind. Use `CITYBIKES_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CITYBIKES_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `citybikes-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `citybikes-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `citybikes-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `CITYBIKES_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store (including station snapshots), and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `CITYBIKES_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### networks

Bike-share networks tracked by CityBikes (about 800 systems worldwide)

- **`citybikes-pp-cli networks list`** - List every bike-share network with its city, country, coordinates, and operator
- **`citybikes-pp-cli networks get`** - Get one network with every station's live free bikes and empty docks
- **`citybikes-pp-cli networks find`** - Find bike-share networks by city, country, operator, GBFS feed, or distance from a point.

### stations

- **`citybikes-pp-cli stations`** - List a network's stations with live free bikes and empty docks, filtered and sorted

### nearest

- **`citybikes-pp-cli nearest`** - Rank the closest stations with a free bike (or a free dock) to any coordinates, using the network whose centre is closest unless you pass --network.

### trip

- **`citybikes-pp-cli trip`** - Pair the closest pickup station with bikes near your origin and the closest dropoff with free docks near your destination.

### summary

- **`citybikes-pp-cli summary`** - Health totals for a network: bikes, free docks, empty and full stations, e-bikes, share of docks holding a bike, and stale stations.

### history

- **`citybikes-pp-cli history`** - See how a station's bikes and docks changed over time, or its typical availability by hour of day, from snapshots this CLI records on each live fetch.


### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`citybikes-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`citybikes-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`citybikes-pp-cli learnings list`** - Inspect taught rows
- **`citybikes-pp-cli learnings forget <query>`** - Undo a teach
- **`citybikes-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`citybikes-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`citybikes-pp-cli teach-pattern`** - Install a query/resource template up front
- **`citybikes-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code or city alias) for pattern substitution

Pass `--no-learn` or set `CITYBIKES_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `citybikes-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
citybikes-pp-cli networks list

# JSON for scripting and agents
citybikes-pp-cli networks list --json
# Filter to specific fields
citybikes-pp-cli networks list --json --select id,name,href

# Dry run — show the request without sending
citybikes-pp-cli networks list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
citybikes-pp-cli networks list --agent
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
citybikes-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `citybikes-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/citybikes-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\citybikes-pp-cli\config.toml` on Windows; `--home`, `CITYBIKES_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CITYBIKES_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CITYBIKES_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `citybikes-pp-cli networks find --city <name>` to look up a network id

### API-specific
- **HTTP 429 or rate limit errors** — The API allows about 300 requests per hour; run 'citybikes-pp-cli sync --resources networks' once so nearest and networks find reuse the cached catalog
- **404 Not Found for a network** — Look up the exact id with 'citybikes-pp-cli networks find --city <name>'
- **history shows no rows** — Run 'citybikes-pp-cli stations <network>' or 'summary <network>' a few times; each live fetch records a snapshot
- **nearest or trip picked a small network instead of the main one** — Check nearby_networks in the output and re-run with --network citi-bike-nyc (or the id you want)
