# Aviation Weather CLI

**NOAA Aviation Weather Center data for pilots and agents, with preflight briefs, crosswind math and TAF windows built in.**

The current AWC data API products (METAR, TAF, PIREP, SIGMET, G-AIRMET, CWA, station and airport data) as keyless JSON commands, plus briefing-shaped commands like brief, taf-window and crosswind that would otherwise take several lookups and hand math. Not for flight-critical use: always get an official briefing before flight.

Learn more at [Aviation Weather](https://aviationweather.gov).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `aviationweather-pp-cli` binary and the `pp-aviationweather` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install aviationweather
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install aviationweather --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install aviationweather --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install aviationweather --agent claude-code
npx -y @mvanhorn/printing-press-library install aviationweather --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/travel/aviationweather/cmd/aviationweather-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/aviationweather-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install aviationweather --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-aviationweather --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-aviationweather --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install aviationweather --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/aviationweather-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/travel/aviationweather/cmd/aviationweather-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "aviationweather": {
      "command": "aviationweather-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`aviationweather-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `AVIATIONWEATHER_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `AVIATIONWEATHER_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export AVIATIONWEATHER_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
aviationweather-pp-mcp --transport http
```

Set `AVIATIONWEATHER_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Checks the install without touching the network
aviationweather-pp-cli doctor --dry-run

# Current decoded METAR for Seattle-Tacoma
aviationweather-pp-cli metar --ids KSEA

# One-call preflight package for a route
aviationweather-pp-cli brief KSEA KPDX

# Runway wind components against a personal limit
aviationweather-pp-cli crosswind KBFI --max 15

```

## Unique Features

### Briefings in one call
- **`brief`** — Get METAR, TAF, nearby pilot reports and the SIGMETs, G-AIRMETs and center advisories that touch your route in one call.

  _Reach for this when asked whether a flight between airports looks workable; it replaces four or more separate product lookups._

  ```bash
  aviationweather-pp-cli brief KSEA KPDX --agent
  ```
- **`taf-window`** — See prevailing and worst-case forecast wind, visibility, ceiling and flight category for your arrival window.

  _Use it to answer 'will it be VFR when I get there?' without reasoning over raw change groups._

  ```bash
  aviationweather-pp-cli taf-window KPDX --eta 3h --pad 1h --agent
  ```

### Computed from live data
- **`crosswind`** — Headwind, crosswind and tailwind for every runway end from the current METAR, with gusts and a best-runway pick.

  _Use it for runway choice and personal crosswind limits instead of asking a model to do vector math._

  ```bash
  aviationweather-pp-cli crosswind KBFI --max 15 --agent
  ```
- **`categories`** — Scan a state or bounding box and list IFR and LIFR stations first, with category counts.

  _Use it to find where the bad weather is across a region in one call._

  ```bash
  aviationweather-pp-cli categories @WA --at-or-below IFR --agent
  ```
- **`alternates`** — Find nearby airports with long enough runways that currently meet a flight-category minimum, nearest first.

  _Use it when the destination is below minimums and you need a usable alternate._

  ```bash
  aviationweather-pp-cli alternates KPDX --radius 50 --min MVFR --agent
  ```
- **`trend`** — See how a station changed over the last hours: category transitions, pressure tendency and fog risk from a closing temperature/dewpoint spread.

  _Use it to tell whether conditions are improving or getting worse._

  ```bash
  aviationweather-pp-cli trend KSEA --hours 6 --agent
  ```

## Recipes

### Route briefing for an agent

```bash
aviationweather-pp-cli brief KSEA KPDX --agent --select airports,hazards
```

Narrows the briefing to per-airport conditions and route hazards.

### Just the flight category and raw METAR

```bash
aviationweather-pp-cli metar --ids KSEA,KPDX,KGEG --agent --select icaoId,fltCat,rawOb
```

Keeps a multi-station pull small enough for agent context.

### IFR pockets in a state

```bash
aviationweather-pp-cli categories @OR --at-or-below IFR
```

Worst stations first with counts per category.

### Arrival window forecast

```bash
aviationweather-pp-cli taf-window KPDX --eta 2h --pad 1h
```

Prevailing and worst-case conditions around your ETA.

## Usage

Run `aviationweather-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `AVIATIONWEATHER_CONFIG_DIR`, `AVIATIONWEATHER_DATA_DIR`, `AVIATIONWEATHER_STATE_DIR`, or `AVIATIONWEATHER_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `AVIATIONWEATHER_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export AVIATIONWEATHER_HOME=/srv/aviationweather
aviationweather-pp-cli doctor
```

Under `AVIATIONWEATHER_HOME=/srv/aviationweather`, the four dirs resolve to `/srv/aviationweather/config`, `/srv/aviationweather/data`, `/srv/aviationweather/state`, and `/srv/aviationweather/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:AVIATIONWEATHER_HOME = "C:\srv\aviationweather"
aviationweather-pp-cli doctor
```

Under `$env:AVIATIONWEATHER_HOME = "C:\srv\aviationweather"`, the four dirs resolve to `C:\srv\aviationweather\config`, `C:\srv\aviationweather\data`, `C:\srv\aviationweather\state`, and `C:\srv\aviationweather\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "aviationweather": {
      "command": "aviationweather-pp-mcp",
      "env": {
        "AVIATIONWEATHER_HOME": "/srv/aviationweather"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `AVIATIONWEATHER_DATA_DIR` overrides an explicit `--home` for that kind. Use `AVIATIONWEATHER_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `AVIATIONWEATHER_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `aviationweather-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. API responses are not cached on disk (AWC data is live). The learn journal lives under `learn/` in the state directory. `aviationweather-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `aviationweather-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `AVIATIONWEATHER_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `AVIATIONWEATHER_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### airmet

Read airmet

- **`aviationweather-pp-cli airmet`** - Decoded domestic AIRMETs (Alaska only). See /api/data/gairmet for similar advisories over the contiguous United States.

### airport

Read airport

- **`aviationweather-pp-cli airport`** - Information about airports

### areafcst

Read areafcst

- **`aviationweather-pp-cli areafcst`** - Text Area Forecasts for the United States outside the contiguous states (Alaska)

### cwa

Read cwa

- **`aviationweather-pp-cli cwa`** - Center Weather Advisories issued by NWS Center Weather Service Units (CWSUs)

### fcstdisc

Read fcstdisc

- **`aviationweather-pp-cli fcstdisc`** - Aviation Forecast Discussions issued by NWS Weather Forecast Offices. Returns aviation section or full discussion issued within the past six hours.

### feature

Read feature

- **`aviationweather-pp-cli feature`** - Additional geographic features

### fix

Read fix

- **`aviationweather-pp-cli fix`** - Navigational fix/waypoint info

### gairmet

Read gairmet

- **`aviationweather-pp-cli gairmet`** - Decoded G-AIRMETs for the contiguous United States. See /api/data/airmet for similar advisories over Alaska.

### metar

Read metar

- **`aviationweather-pp-cli metar`** - Decoded aviation weather observations. Station identifiers or a bounding box is required.

### mis

Read mis

- **`aviationweather-pp-cli mis`** - Meteorological Information Statements issued by NWS Center Weather Service Units (CWSU)

### navaid

Read navaid

- **`aviationweather-pp-cli navaid`** - Navigational aid data

### obstacle

Read obstacle

- **`aviationweather-pp-cli obstacle`** - Aviation obstacle information

### pirep

Read pirep

- **`aviationweather-pp-cli pirep`** - Pilot reports issued in PIREP or AIREP format. Bounding box, or center point identifier and radial distance, required.

### sigmet

Read sigmet

- **`aviationweather-pp-cli sigmet`** - Decoded SIGMETs. This includes SIGMETs issued by the United States in domestic format (i.e. convective and non-convective domestic) and international SIGMETs.

### stationinfo

Read stationinfo

- **`aviationweather-pp-cli stationinfo`** - Station observation location information

### taf

Read taf

- **`aviationweather-pp-cli taf`** - Decoded Terminal Aerodrome Forecast products. Station identifiers or a bounding box is required.

### tcf

Read tcf

- **`aviationweather-pp-cli tcf`** - Traffic Flow Management (TFM) Convective Forecast. See https://aviationweather.gov/tcf/ for more information.


### alternates


- **`aviationweather-pp-cli alternates`** - Find nearby airports with long enough runways that currently meet a flight-category minimum, nearest first.


### brief


- **`aviationweather-pp-cli brief`** - Get METAR, TAF, nearby pilot reports and the SIGMETs, G-AIRMETs and center advisories that touch your route in one call.


### categories


- **`aviationweather-pp-cli categories`** - Scan a state or bounding box and list IFR and LIFR stations first, with category counts.


### crosswind


- **`aviationweather-pp-cli crosswind`** - Headwind, crosswind and tailwind for every runway end from the current METAR, with gusts and a best-runway pick.


### taf-window


- **`aviationweather-pp-cli taf-window`** - See prevailing and worst-case forecast wind, visibility, ceiling and flight category for your arrival window.


### trend


- **`aviationweather-pp-cli trend`** - See how a station changed over the last hours: category transitions, pressure tendency and fog risk from a closing temperature/dewpoint spread.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`aviationweather-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`aviationweather-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`aviationweather-pp-cli learnings list`** - Inspect taught rows
- **`aviationweather-pp-cli learnings forget <query>`** - Undo a teach
- **`aviationweather-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`aviationweather-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`aviationweather-pp-cli teach-pattern`** - Install a query/resource template up front
- **`aviationweather-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `AVIATIONWEATHER_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `aviationweather-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
aviationweather-pp-cli airmet --format json

# JSON for scripting and agents
aviationweather-pp-cli airmet --format json --json
# Filter to specific fields by name
aviationweather-pp-cli airmet --format json --json --select <field>[,<field>...]

# Dry run — show the request without sending
aviationweather-pp-cli airmet --format json --dry-run

# Agent mode — JSON + compact + no prompts in one flag
aviationweather-pp-cli airmet --format json --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
aviationweather-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `aviationweather-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/aviationweather-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\aviationweather-pp-cli\config.toml` on Windows; `--home`, `AVIATIONWEATHER_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `AVIATIONWEATHER_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `AVIATIONWEATHER_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the ICAO identifier (e.g. KSEA, not SEA)
- crosswind, alternates and brief exit 3 when the airport or its current METAR is not found

### API-specific
- **HTTP 429 or requests blocked** — AWC allows 100 requests per minute; slow down batch scripts and rely on the built-in limiter
- **Empty result for a valid station** — AWC returns 204 when there is no data in the window; widen it with --hours 3
- **HTTP 400 Bad Request** — AWC rejects unknown query parameters; check flags with --help

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**aviation-weather-mcp-server**](https://github.com/cyanheads/aviation-weather-mcp-server) — TypeScript
- [**aviation-mcp**](https://github.com/finack/aviation-mcp) — TypeScript
- [**mcp-metar**](https://github.com/daedalus/mcp-metar) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
