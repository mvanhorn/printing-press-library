# NOAA Tides & Currents CLI

**NOAA tide predictions, water levels, currents and weather sensor data from the terminal, plus tide windows, slack water, surge and flood checks the API does not compute.**

Every CO-OPS Data API product and Metadata API station endpoint as typed, keyless commands that split long date ranges under NOAA's per-request limits. On top: tides near finds the closest station to a coordinate, tides window and currents slack turn predictions into usable time windows, and surge, conditions and flood outlook join products the API serves separately.

Learn more at [NOAA Tides & Currents](https://tidesandcurrents.noaa.gov).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `noaa-tides-pp-cli` binary and the `pp-noaa-tides` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install noaa-tides
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install noaa-tides --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install noaa-tides --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install noaa-tides --agent claude-code
npx -y @mvanhorn/printing-press-library install noaa-tides --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/noaa-tides/cmd/noaa-tides-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/noaa-tides-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install noaa-tides --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-noaa-tides --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-noaa-tides --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install noaa-tides --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/noaa-tides-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/other/noaa-tides/cmd/noaa-tides-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "noaa-tides": {
      "command": "noaa-tides-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`noaa-tides-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `NOAA_TIDES_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `NOAA_TIDES_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export NOAA_TIDES_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
noaa-tides-pp-mcp --transport http
```

Set `NOAA_TIDES_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirm the CLI is installed; no key is needed
noaa-tides-pp-cli doctor --dry-run

# Find tide stations near a coordinate; the station list is cached locally for a week
noaa-tides-pp-cli stations near --lat 37.81 --lon -122.47 --type tidepredictions --limit 3

# Next highs and lows at the closest station
noaa-tides-pp-cli tides near --lat 37.81 --lon -122.47

# What the water and weather are doing now at San Francisco
noaa-tides-pp-cli conditions 9414290

```

## Unique Features

### Computed tide and current windows
- **`tides near`** — Get the next highs and lows at the closest tide station to a coordinate, with station name and distance.

  _Answers 'when is low tide near X' without knowing a station ID._

  ```bash
  noaa-tides-pp-cli tides near --lat 38.0 --lon -122.97 --date tomorrow --agent
  ```
- **`tides window`** — List the time windows when predicted water is below (or above) a height, with start, end, duration and extreme.

  _Use it to plan tidepooling, launches, or clearance under a height._

  ```bash
  noaa-tides-pp-cli tides window 9415020 --below 0 --days 7 --agent
  ```
- **`currents slack`** — Find slack-water windows at a current station and what flood or ebb follows.

  _Use it to time a crossing or dive around slack current._

  ```bash
  noaa-tides-pp-cli currents slack SFB1201 --max-speed 0.5 --days 3 --agent
  ```

### Cross-product joins
- **`surge`** — Observed minus predicted water level over any date range, with peak residual and when it happened.

  _Use it to quantify storm surge or anomalies after an event._

  ```bash
  noaa-tides-pp-cli surge 9414290 --begin 2024-01-01 --end 2024-02-15 --agent
  ```
- **`conditions`** — Latest water level, prediction, residual, wind, air and water temperature, and pressure at a station in one object.

  _Use it for a one-call 'what is the water doing now' answer._

  ```bash
  noaa-tides-pp-cli conditions 9414290 --agent
  ```
- **`flood outlook`** — Upcoming predicted highs compared against the station's minor, moderate and major flood thresholds.

  _Use it to spot king-tide flooding risk ahead of time._

  ```bash
  noaa-tides-pp-cli flood outlook 9414290 --days 14 --agent
  ```

## Recipes

### Minus tides this week

```bash
noaa-tides-pp-cli tides window 9415020 --below 0 --days 7 --agent
```

Every window this week when predicted water at Point Reyes is below 0 ft MLLW, with duration and lowest value.

### Slack before a Golden Gate crossing

```bash
noaa-tides-pp-cli currents slack SFB1201 --max-speed 0.5 --days 2 --agent
```

Slack windows and the flood or ebb that follows.

### Narrow station metadata

```bash
noaa-tides-pp-cli stations get 9414290 --agent --select name,lat,lng,state
```

Keep only the fields you need from the large station record.

### Storm surge after an event

```bash
noaa-tides-pp-cli surge 9414290 --begin 2024-01-01 --end 2024-02-15 --agent
```

Peak, low, mean and latest residual with timestamps across a range longer than NOAA's 31-day limit; add --series for every 6-minute point.

## Usage

Run `noaa-tides-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `NOAA_TIDES_CONFIG_DIR`, `NOAA_TIDES_DATA_DIR`, `NOAA_TIDES_STATE_DIR`, or `NOAA_TIDES_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `NOAA_TIDES_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export NOAA_TIDES_HOME=/srv/noaa-tides
noaa-tides-pp-cli doctor
```

Under `NOAA_TIDES_HOME=/srv/noaa-tides`, the four dirs resolve to `/srv/noaa-tides/config`, `/srv/noaa-tides/data`, `/srv/noaa-tides/state`, and `/srv/noaa-tides/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:NOAA_TIDES_HOME = "C:\srv\noaa-tides"
noaa-tides-pp-cli doctor
```

Under `$env:NOAA_TIDES_HOME = "C:\srv\noaa-tides"`, the four dirs resolve to `C:\srv\noaa-tides\config`, `C:\srv\noaa-tides\data`, `C:\srv\noaa-tides\state`, and `C:\srv\noaa-tides\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "noaa-tides": {
      "command": "noaa-tides-pp-mcp",
      "env": {
        "NOAA_TIDES_HOME": "/srv/noaa-tides"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `NOAA_TIDES_DATA_DIR` overrides an explicit `--home` for that kind. Use `NOAA_TIDES_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `NOAA_TIDES_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `noaa-tides-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. Metadata API GET responses are cached for five minutes under `http/` in the cache directory; Data API (datagetter) responses are never cached because observed values change. The learn journal lives under `learn/` in the state directory. `noaa-tides-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `noaa-tides-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `NOAA_TIDES_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `NOAA_TIDES_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### data

Data API (datagetter): observed water levels, tide predictions, currents and meteorological sensor readings for one station

- **`noaa-tides-pp-cli data air-gap`** - Air gap (bridge clearance to water surface) at bridge stations
- **`noaa-tides-pp-cli data air-pressure`** - Barometric pressure at the station
- **`noaa-tides-pp-cli data air-temperature`** - Air temperature at the station (6-minute, or hourly with --interval h)
- **`noaa-tides-pp-cli data conductivity`** - Water conductivity at the station
- **`noaa-tides-pp-cli data currents`** - Observed currents at a currents station (6-minute; max 31 days per request)
- **`noaa-tides-pp-cli data currents-predictions`** - Tidal current predictions; --interval max_slack for max flood/ebb and slack times
- **`noaa-tides-pp-cli data daily-mean`** - Verified daily mean water level, Great Lakes stations only (use --time-zone lst)
- **`noaa-tides-pp-cli data high-low`** - Verified observed high and low water levels (max 1 year per request)
- **`noaa-tides-pp-cli data hourly-height`** - Verified hourly water heights (max 1 year per request)
- **`noaa-tides-pp-cli data humidity`** - Relative humidity at the station
- **`noaa-tides-pp-cli data monthly-mean`** - Verified monthly mean water level (max 200 years per request)
- **`noaa-tides-pp-cli data one-minute-water-level`** - Preliminary 1-minute water levels (max 4 days per request)
- **`noaa-tides-pp-cli data predictions`** - Tide predictions; --interval hilo for high/low times (10 years max), h or minutes (1 year max)
- **`noaa-tides-pp-cli data salinity`** - Salinity and specific gravity at the station
- **`noaa-tides-pp-cli data visibility`** - Visibility at the station
- **`noaa-tides-pp-cli data water-level`** - Preliminary or verified 6-minute water levels (max 31 days per request; longer ranges are split)
- **`noaa-tides-pp-cli data water-temperature`** - Water temperature at the station
- **`noaa-tides-pp-cli data wind`** - Wind speed, direction and gusts at the station

### stations

Metadata API (mdapi): station catalog, details, datums, harmonic constituents, sensors and flood levels

- **`noaa-tides-pp-cli stations benchmarks`** - Survey benchmarks near the station
- **`noaa-tides-pp-cli stations bins`** - Current meter depth bins for a currents station
- **`noaa-tides-pp-cli stations datums`** - Tidal datums (MHHW, MLLW, NAVD88, ...) for the station
- **`noaa-tides-pp-cli stations details`** - Station details: established date, NOAA chart, time meridian, time zone
- **`noaa-tides-pp-cli stations floodlevels`** - NWS minor/moderate/major flood thresholds for the station
- **`noaa-tides-pp-cli stations get`** - Get one station record; --expand adds details,sensors,products,datums,floodlevels,harcon,benchmarks,nearby,notices
- **`noaa-tides-pp-cli stations harcon`** - Harmonic constituents (amplitude, phase, speed) used for tide predictions
- **`noaa-tides-pp-cli stations list`** - List stations, optionally filtered by type (waterlevels, tidepredictions, currentpredictions, met, ...)
- **`noaa-tides-pp-cli stations nearby`** - Stations near this station (server-side nearby list)
- **`noaa-tides-pp-cli stations products`** - Data products and web pages available for the station
- **`noaa-tides-pp-cli stations sensors`** - Sensors installed at the station and their status
- **`noaa-tides-pp-cli stations tidepredoffsets`** - Tide prediction offsets for a subordinate tide station
- **`noaa-tides-pp-cli stations near`** - Nearest stations of a type to a latitude/longitude, with distance
- **`noaa-tides-pp-cli stations find`** - Find stations by name or ID substring, optionally within a state


### conditions


- **`noaa-tides-pp-cli conditions`** - Latest water level, prediction, residual, wind, air and water temperature, and pressure at a station in one object.


### currents


- **`noaa-tides-pp-cli currents slack`** - Find slack-water windows at a current station and what flood or ebb follows.


### flood


- **`noaa-tides-pp-cli flood outlook`** - Upcoming predicted highs compared against the station's minor, moderate and major flood thresholds.


### surge


- **`noaa-tides-pp-cli surge`** - Observed minus predicted water level over any date range, with peak residual and when it happened.


### tides


- **`noaa-tides-pp-cli tides near`** - Get the next highs and lows at the closest tide station to a coordinate, with station name and distance.

- **`noaa-tides-pp-cli tides window`** - List the time windows when predicted water is below (or above) a height, with start, end, duration and extreme.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`noaa-tides-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`noaa-tides-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`noaa-tides-pp-cli learnings list`** - Inspect taught rows
- **`noaa-tides-pp-cli learnings forget <query>`** - Undo a teach
- **`noaa-tides-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`noaa-tides-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`noaa-tides-pp-cli teach-pattern`** - Install a query/resource template up front
- **`noaa-tides-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `NOAA_TIDES_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `noaa-tides-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
noaa-tides-pp-cli stations list

# JSON for scripting and agents
noaa-tides-pp-cli stations list --json
# Filter to specific fields
noaa-tides-pp-cli stations list --json --select id,name,state

# Dry run — show the request without sending
noaa-tides-pp-cli stations list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
noaa-tides-pp-cli stations list --agent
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
noaa-tides-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `noaa-tides-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/noaa-tides-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\noaa-tides-pp-cli\config.toml` on Windows; `--home`, `NOAA_TIDES_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `NOAA_TIDES_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `NOAA_TIDES_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Range Limit Exceeded error from NOAA** — Use the CLI's --begin-date/--end-date flags; the CLI splits ranges, or shorten the range for one-minute data (4 days)
- **No data was found / station is not valid** — Check the station supports that product with noaa-tides-pp-cli stations products <id>
- **tides near or stations near returns an unexpected or stale station** — Rerun with --refresh to fetch the NOAA station catalog again

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**noaa_coops**](https://github.com/GClunies/noaa_coops) — Python
- [**NOAA-Tides-And-Currents-MCP**](https://github.com/RyanCardin15/NOAA-Tides-And-Currents-MCP) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
