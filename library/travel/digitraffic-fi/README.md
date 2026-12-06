# Digitraffic Finland CLI

**Finnish trains, roads, and ships from one keyless command line, with station boards, delay math, and vessel lookups built for agents.**

Wraps the three official Fintraffic Digitraffic APIs (rail, road, marine) in one CLI. Ask for a station board by name instead of short code, get a train's delay and composition in one call, check road weather and cameras, and find where a ship is and which port it is heading to.

## Install

The recommended path installs both the `digitraffic-fi-pp-cli` binary and the `pp-digitraffic-fi` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install digitraffic-fi
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install digitraffic-fi --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install digitraffic-fi --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install digitraffic-fi --agent claude-code
npx -y @mvanhorn/printing-press-library install digitraffic-fi --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/travel/digitraffic-fi/cmd/digitraffic-fi-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/digitraffic-fi-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install digitraffic-fi --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-digitraffic-fi --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-digitraffic-fi --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install digitraffic-fi --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/digitraffic-fi-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/travel/digitraffic-fi/cmd/digitraffic-fi-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "digitraffic-fi": {
      "command": "digitraffic-fi-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`digitraffic-fi-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `DIGITRAFFIC_FI_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `DIGITRAFFIC_FI_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export DIGITRAFFIC_FI_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
digitraffic-fi-pp-mcp --transport http
```

Set `DIGITRAFFIC_FI_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No API key. Digitraffic asks every client to identify itself with a Digitraffic-User header and to accept gzip; this CLI sends both on every request.

## Quick Start

```bash
# Confirm the CLI is installed without touching the network
digitraffic-fi-pp-cli doctor --dry-run

# Next departures from Helsinki central station, resolved by name, with delay minutes and track
digitraffic-fi-pp-cli board Helsinki --limit 5

# Today's IC 27: delay at each passed station, composition and last GPS fix
digitraffic-fi-pp-cli train 27

# Road weather and cameras nearest to central Helsinki
digitraffic-fi-pp-cli road-weather near 60.17,24.94

# Ships due in or out of the Port of Helsinki
digitraffic-fi-pp-cli port FIHEL

```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Rail
- **`board`** — See every train at a station (or between two stations) with live estimates, delay minutes, track and cancellations, using the station's name.

  _Reach for this when someone asks what leaves a Finnish station next or whether trains there are late._

  ```bash
  digitraffic-fi-pp-cli board Helsinki --to Tampere --limit 5
  ```
- **`train`** — One answer for one train: delay at each passed station, next stop, decoded delay causes, composition and last GPS fix.

  _Use this when the question is about a specific train number, not a station._

  ```bash
  digitraffic-fi-pp-cli train 27 --agent
  ```

### Roads
- **`road-weather near`** — Air and road temperature, road condition, wind, and the nearest camera images around a point or station name.

  _Use this for 'is the road icy near X' questions._

  ```bash
  digitraffic-fi-pp-cli road-weather near 61.4978,23.7610 --n 3
  ```
- **`road`** — Forecast road condition, active announcements and roadworks, and cameras along one numbered road.

  _Use this before a drive on a named Finnish highway._

  ```bash
  digitraffic-fi-pp-cli road 4
  ```

### Sea
- **`vessel`** — Latest AIS position, speed, heading, destination and port calls for a ship by MMSI, IMO or name.

  _Use this when asked where a ship in Finnish waters is or when it arrives._

  ```bash
  digitraffic-fi-pp-cli vessel 230629000
  ```
- **`port`** — Arrivals, departures and ships in port for one Finnish port with vessel names and winter navigation restrictions.

  _Use this for 'what ships are due at Helsinki/Turku' questions._

  ```bash
  digitraffic-fi-pp-cli port FIHEL --hours 24
  ```

### Rail and road together
- **`disruptions`** — Rail and road incidents, restrictions and roadworks within a radius of a station or coordinates.

  _Use this for 'is anything disrupted around X' across trains and roads._

  ```bash
  digitraffic-fi-pp-cli disruptions Tampere --radius 30
  ```

## Recipes

### Commute check between two stations

```bash
digitraffic-fi-pp-cli board Kerava --to Helsinki --limit 5
```

Only trains that run from Kerava to Helsinki, with live estimates and delay minutes.

### Late trains first

```bash
digitraffic-fi-pp-cli board Tampere --late --agent --select station,train,scheduled,estimate,delay_minutes,track
```

Sort the Tampere board by delay and keep only the fields an agent needs.

### Drive conditions on a highway

```bash
digitraffic-fi-pp-cli road 4 --agent
```

Forecast road condition, active announcements and roadworks, and cameras along Route 4 in one call.

### Where is a ship

```bash
digitraffic-fi-pp-cli vessel 230629000
```

Latest AIS position, speed and destination plus port calls for one MMSI or vessel name.

### Everything disrupted near a town

```bash
digitraffic-fi-pp-cli disruptions Tampere --radius 30
```

Rail notices, rail restrictions and trackwork plus road announcements and roadworks within 30 km of Tampere.

## Usage

Run `digitraffic-fi-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `DIGITRAFFIC_FI_CONFIG_DIR`, `DIGITRAFFIC_FI_DATA_DIR`, `DIGITRAFFIC_FI_STATE_DIR`, or `DIGITRAFFIC_FI_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `DIGITRAFFIC_FI_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export DIGITRAFFIC_FI_HOME=/srv/digitraffic-fi
digitraffic-fi-pp-cli doctor
```

Under `DIGITRAFFIC_FI_HOME=/srv/digitraffic-fi`, the four dirs resolve to `/srv/digitraffic-fi/config`, `/srv/digitraffic-fi/data`, `/srv/digitraffic-fi/state`, and `/srv/digitraffic-fi/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:DIGITRAFFIC_FI_HOME = "C:\srv\digitraffic-fi"
digitraffic-fi-pp-cli doctor
```

Under `$env:DIGITRAFFIC_FI_HOME = "C:\srv\digitraffic-fi"`, the four dirs resolve to `C:\srv\digitraffic-fi\config`, `C:\srv\digitraffic-fi\data`, `C:\srv\digitraffic-fi\state`, and `C:\srv\digitraffic-fi\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "digitraffic-fi": {
      "command": "digitraffic-fi-pp-mcp",
      "env": {
        "DIGITRAFFIC_FI_HOME": "/srv/digitraffic-fi"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `DIGITRAFFIC_FI_DATA_DIR` overrides an explicit `--home` for that kind. Use `DIGITRAFFIC_FI_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `DIGITRAFFIC_FI_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `digitraffic-fi-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `digitraffic-fi-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `digitraffic-fi-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `DIGITRAFFIC_FI_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `DIGITRAFFIC_FI_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### ais

Manage ais

- **`digitraffic-fi-pp-cli ais locations`** - Find latest vessel locations by mmsi and optional timestamp interval in milliseconds from Unix epoch.
- **`digitraffic-fi-pp-cli ais vessel`** - Return latest vessel metadata by mmsi.
- **`digitraffic-fi-pp-cli ais vessels`** - Return latest vessel metadata for all known vessels.

### aton

Manage aton

- **`digitraffic-fi-pp-cli aton`** - Return all active faults in GeoJSON

### compositions

Returns compositions of trains

- **`digitraffic-fi-pp-cli compositions by-date`** - Returns all compositions for trains run on {departure_date}
- **`digitraffic-fi-pp-cli compositions get`** - Returns composition for a specific train

### live_trains

Returns trains that have been recently active

- **`digitraffic-fi-pp-cli live-trains route`** - Return trains that run from {arrival_station} to {departure_station}
- **`digitraffic-fi-pp-cli live-trains station`** - Returns trains that pass through {station}

### metadata

Returns supporting metadata. For example list of stations

- **`digitraffic-fi-pp-cli metadata cause-codes`** - Returns list of cause category codes
- **`digitraffic-fi-pp-cli metadata detailed-cause-codes`** - Returns list of detailed cause category codes
- **`digitraffic-fi-pp-cli metadata operators`** - Returns list of operators
- **`digitraffic-fi-pp-cli metadata stations`** - Returns list of stations
- **`digitraffic-fi-pp-cli metadata train-categories`** - Returns a list of train categories
- **`digitraffic-fi-pp-cli metadata train-types`** - Returns a list of train types

### passenger_information

Manage passenger information

- **`digitraffic-fi-pp-cli passenger-information`** - Get currently active passenger information messages

### port_calls

Manage port calls

- **`digitraffic-fi-pp-cli port-calls port-info`** - Return one port with port areas and berths by SafeSeaNet location code (locode)
- **`digitraffic-fi-pp-cli port-calls ports`** - Return all ports with port areas and berths.
- **`digitraffic-fi-pp-cli port-calls visit`** - Return one visit.
- **`digitraffic-fi-pp-cli port-calls visits`** - Return all active visits. Visits are sorted by default in ascending order by ATA if available, otherwise by ETA.

### rail_restrictions

Manage rail restrictions

- **`digitraffic-fi-pp-cli rail-restrictions get`** - Returns the latest version of a trafficrestriction notification in JSON format or an empty list if the notification does not exist
- **`digitraffic-fi-pp-cli rail-restrictions list`** - Returns newest versions of trafficrestriction notifications by state in JSON format, limited to 500 results

### signs

Manage signs

- **`digitraffic-fi-pp-cli signs get`** - Return the latest value of a variable sign
- **`digitraffic-fi-pp-cli signs list`** - Return the latest data of variable signs. If deviceId is given, latest data for that sign will be returned, otherwise return the latest data for each sign from the last 60 days.

### tms

Manage tms

- **`digitraffic-fi-pp-cli tms data`** - Current data of one TMS station
- **`digitraffic-fi-pp-cli tms data-all`** - Current data of TMS stations
- **`digitraffic-fi-pp-cli tms sensors`** - The static information of available sensors of TMS stations
- **`digitraffic-fi-pp-cli tms station`** - The static information of one TMS station
- **`digitraffic-fi-pp-cli tms stations`** - The static information of TMS stations

### trackwork

Manage trackwork

- **`digitraffic-fi-pp-cli trackwork get`** - Returns the latest version of a trackwork notification in JSON format or an empty list if the notification does not exist
- **`digitraffic-fi-pp-cli trackwork list`** - Returns newest versions of trackwork notifications by state in JSON format, limited to 500 results

### traffic

Manage traffic

- **`digitraffic-fi-pp-cli traffic announcements`** - Traffic announcements as json
- **`digitraffic-fi-pp-cli traffic exempted-transports`** - Exempted transports as json
- **`digitraffic-fi-pp-cli traffic message`** - Traffic message by situationId as json
- **`digitraffic-fi-pp-cli traffic roadworks`** - Roadworks as json
- **`digitraffic-fi-pp-cli traffic weight-restrictions`** - Weight restrictions as json

### train_locations

Train locations

- **`digitraffic-fi-pp-cli train-locations all`** - Returns latest wsg84 coordinates for trains
- **`digitraffic-fi-pp-cli train-locations get`** - Returns wsg84 coordinates for a train run on departure date
- **`digitraffic-fi-pp-cli train-locations latest`** - Returns latest wsg84 coordinates for a train

### train_tracking

Returns detailed information about train's location

- **`digitraffic-fi-pp-cli train-tracking latest`** - Returns latest train running messages for single train
- **`digitraffic-fi-pp-cli train-tracking station`** - Returns train running messages for trains that have passed {station} on {departure_date}

### trains

Manage trains

- **`digitraffic-fi-pp-cli trains by-date`** - Returns trains run on {departure_date}
- **`digitraffic-fi-pp-cli trains get`** - Returns a specific train
- **`digitraffic-fi-pp-cli trains latest`** - Returns latest train

### weather

Manage weather

- **`digitraffic-fi-pp-cli weather data`** - Current data of one weather station
- **`digitraffic-fi-pp-cli weather data-all`** - Current data of weather stations
- **`digitraffic-fi-pp-cli weather forecast`** - Current data of a simple weather forecast section
- **`digitraffic-fi-pp-cli weather forecast-section`** - The static information of a simple weather forecast section
- **`digitraffic-fi-pp-cli weather forecast-sections`** - The static information of simple weather forecast sections
- **`digitraffic-fi-pp-cli weather forecasts`** - Current data of simple weather forecast sections
- **`digitraffic-fi-pp-cli weather sensors`** - The static information of available sensors of weather stations
- **`digitraffic-fi-pp-cli weather station`** - The static information of one weather station
- **`digitraffic-fi-pp-cli weather stations`** - The static information of weather stations

### weathercams

Manage weathercams

- **`digitraffic-fi-pp-cli weathercams data`** - Current data of weathercam
- **`digitraffic-fi-pp-cli weathercams data-all`** - Current data of weathercams
- **`digitraffic-fi-pp-cli weathercams get`** - The static information of weather camera station
- **`digitraffic-fi-pp-cli weathercams list`** - The static information of weather camera stations

### winter_navigation

Manage winter navigation

- **`digitraffic-fi-pp-cli winter-navigation dirways`** - Return all dirways
- **`digitraffic-fi-pp-cli winter-navigation location`** - Return one location
- **`digitraffic-fi-pp-cli winter-navigation locations`** - Return all locations
- **`digitraffic-fi-pp-cli winter-navigation vessel`** - Return one vessel
- **`digitraffic-fi-pp-cli winter-navigation vessels`** - Return all vessels


### board


- **`digitraffic-fi-pp-cli board`** - See every train at a station (or between two stations) with live estimates, delay minutes, track and cancellations, using the station's name.


### disruptions


- **`digitraffic-fi-pp-cli disruptions`** - Rail and road incidents, restrictions and roadworks within a radius of a station or coordinates.


### port


- **`digitraffic-fi-pp-cli port`** - Arrivals, departures and ships in port for one Finnish port with vessel names and winter navigation restrictions.


### road


- **`digitraffic-fi-pp-cli road`** - Forecast road condition, active announcements and roadworks, and cameras along one numbered road.


### road-weather


- **`digitraffic-fi-pp-cli road-weather near`** - Air and road temperature, road condition, wind, and the nearest camera images around a point or station name.


### train


- **`digitraffic-fi-pp-cli train`** - One answer for one train: delay at each passed station, next stop, decoded delay causes, composition and last GPS fix.


### vessel


- **`digitraffic-fi-pp-cli vessel`** - Latest AIS position, speed, heading, destination and port calls for a ship by MMSI or name.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`digitraffic-fi-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`digitraffic-fi-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`digitraffic-fi-pp-cli learnings list`** - Inspect taught rows
- **`digitraffic-fi-pp-cli learnings forget <query>`** - Undo a teach
- **`digitraffic-fi-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`digitraffic-fi-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`digitraffic-fi-pp-cli teach-pattern`** - Install a query/resource template up front
- **`digitraffic-fi-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `DIGITRAFFIC_FI_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `digitraffic-fi-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
digitraffic-fi-pp-cli compositions get 27 --departure-date 2026-12-05 --digitraffic-user digitraffic-fi-pp-cli

# JSON for scripting and agents
digitraffic-fi-pp-cli compositions get 27 --departure-date 2026-12-05 --digitraffic-user digitraffic-fi-pp-cli --json
# Filter to specific fields
digitraffic-fi-pp-cli compositions get 27 --departure-date 2026-12-05 --digitraffic-user digitraffic-fi-pp-cli --json --select departureDate,journeySections,operatorShortCode

# Dry run — show the request without sending
digitraffic-fi-pp-cli compositions get 27 --departure-date 2026-12-05 --digitraffic-user digitraffic-fi-pp-cli --dry-run

# Agent mode — JSON + compact + no prompts in one flag
digitraffic-fi-pp-cli compositions get 27 --departure-date 2026-12-05 --digitraffic-user digitraffic-fi-pp-cli --agent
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
digitraffic-fi-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `digitraffic-fi-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/digitraffic-fi-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\digitraffic-fi-pp-cli\config.toml` on Windows; `--home`, `DIGITRAFFIC_FI_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `DIGITRAFFIC_FI_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `DIGITRAFFIC_FI_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 400 Illegal query parameter name** — Digitraffic rejects unknown query parameters; run the command with --help and use only the listed flags
- **HTTP 429 Too Many Requests** — Digitraffic rate-limits per IP; wait a minute or narrow the request (single station, single train) instead of whole-network feeds
- **Station code not recognised** — Look up the short code with digitraffic-fi-pp-cli metadata stations --json --select stationName,stationShortCode
