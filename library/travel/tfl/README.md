# TfL CLI

**London tube, bus, bike and road status for agents, with station names instead of naptan ids and a local status history.**

Covers the Transport for London Unified API keyless. 'next' turns a station name into live arrivals, 'disrupted' ranks every non-Good-Service line and road, 'commute' overlays live status on a journey plan, and 'changed' plus 'reliability' keep a status history TfL does not.

Learn more at [TfL](https://tfl.gov.uk).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `tfl-pp-cli` binary and the `pp-tfl` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install tfl
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install tfl --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install tfl --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install tfl --agent claude-code
npx -y @mvanhorn/printing-press-library install tfl --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/travel/tfl/cmd/tfl-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/tfl-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install tfl --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-tfl --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-tfl --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install tfl --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/tfl-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Optionally fill in `TFL_APP_KEY` when Claude Desktop prompts you (leave it blank for anonymous use).

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/travel/tfl/cmd/tfl-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "tfl": {
      "command": "tfl-pp-mcp",
      "env": {
        "TFL_APP_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`tfl-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `TFL_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `TFL_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export TFL_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
tfl-pp-mcp --transport http
```

Set `TFL_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Optional: API Key

**All commands work without setup.** The optional key below only raises the anonymous rate limit.

No key needed. TfL allows anonymous use at a low rate limit. If you register a free app key at api-portal.tfl.gov.uk, set TFL_APP_KEY and it is sent as the app_key query parameter for a higher limit.

## Quick Start

```bash
# Check config without network
tfl-pp-cli doctor --dry-run

# What is not running normally right now
tfl-pp-cli disrupted --modes tube,elizabeth-line

# Next departures by station name
tfl-pp-cli next "oxford circus" --limit 5

# Nearest docks with bikes
tfl-pp-cli bikes near 51.5072,-0.1276 --min-bikes 2

```

## Unique Features

### Answers in one call
- **`next`** — Get the next trains or buses at a stop by typing its name, not its naptan id.

  _Reach for this instead of chaining StopPoint/Search and Arrivals calls when a user names a station._

  ```bash
  tfl-pp-cli next "oxford circus" --line victoria --limit 5 --agent
  ```
- **`disrupted`** — See everything that is not Good Service across tube, DLR, Overground, Elizabeth line and roads, worst first.

  _Use this as the first call when asked whether London transport is running normally._

  ```bash
  tfl-pp-cli disrupted --modes tube,dlr,overground,elizabeth-line --roads --agent
  ```
- **`bikes near`** — Find the nearest Santander Cycles dock with bikes, e-bikes or free spaces.

  _Use when a user wants a bike or a free dock near a place, not raw bike point metadata._

  ```bash
  tfl-pp-cli bikes near 51.5072,-0.1276 --min-bikes 2 --limit 5 --agent
  ```
- **`commute`** — Plan a journey and see which legs run on a line that is currently disrupted.

  _Use for A-to-B questions where the user cares whether the route is affected right now._

  ```bash
  tfl-pp-cli commute 1000129 1000173 --agent
  ```

### Local history
- **`changed`** — Show only lines whose status changed since the last check.

  _Use when polling on a schedule so unchanged network status is not resent._

  ```bash
  tfl-pp-cli changed --modes tube,elizabeth-line --agent
  ```
- **`reliability`** — See which lines were disrupted most over the past days from stored snapshots.

  _Use for questions like which line was worst this week._

  ```bash
  tfl-pp-cli reliability --since 7d --mode tube --agent
  ```

## Recipes

### Only problem lines, compact

```bash
tfl-pp-cli disrupted --modes tube --agent --select name,status,reason
```

Narrow the status sweep to the fields an agent needs.

### Arrivals narrowed with select

```bash
tfl-pp-cli next "kings cross" --agent --select line,destination,minutes
```

Compact next-departure rows.

### Poll for changes

```bash
tfl-pp-cli changed --modes tube,elizabeth-line,overground --agent
```

Run on a schedule; emits lines whose status changed. The first run records a baseline.

## Usage

Run `tfl-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `TFL_CONFIG_DIR`, `TFL_DATA_DIR`, `TFL_STATE_DIR`, or `TFL_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `TFL_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export TFL_HOME=/srv/tfl
tfl-pp-cli doctor
```

Under `TFL_HOME=/srv/tfl`, the four dirs resolve to `/srv/tfl/config`, `/srv/tfl/data`, `/srv/tfl/state`, and `/srv/tfl/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:TFL_HOME = "C:\srv\tfl"
tfl-pp-cli doctor
```

Under `$env:TFL_HOME = "C:\srv\tfl"`, the four dirs resolve to `C:\srv\tfl\config`, `C:\srv\tfl\data`, `C:\srv\tfl\state`, and `C:\srv\tfl\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "tfl": {
      "command": "tfl-pp-mcp",
      "env": {
        "TFL_HOME": "/srv/tfl"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `TFL_DATA_DIR` overrides an explicit `--home` for that kind. Use `TFL_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `TFL_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `tfl-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `tfl-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `tfl-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `TFL_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `TFL_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### accident-stats

Manage accident stats

- **`tfl-pp-cli accident-stats`** - Gets all accident details for accidents occuring in the specified year

### air-quality

Manage air quality

- **`tfl-pp-cli air-quality`** - Gets air quality data feed

### bike-point

Manage bike point

- **`tfl-pp-cli bike-point get`** - Gets the bike point with the given id.
- **`tfl-pp-cli bike-point get-all`** - Gets all bike point locations. The Place object has an addtionalProperties array which contains the nbBikes, nbDocks and nbSpaces
            numbers which give the status of the BikePoint. A mismatch in these numbers i.e. nbDocks - (nbBikes + nbSpaces) != 0 indicates broken docks.
- **`tfl-pp-cli bike-point search`** - Search for bike stations by their name, a bike point's name often contains information about the name of the street
            or nearby landmarks, for example. Note that the search result does not contain the PlaceProperties i.e. the status
            or occupancy of the BikePoint, to get that information you should retrieve the BikePoint by its id on /BikePoint/id.

### cabwise

Manage cabwise

- **`tfl-pp-cli cabwise`** - Gets taxis and minicabs contact information

### journey

Manage journey

- **`tfl-pp-cli journey meta`** - Gets a list of all of the available journey planner modes
- **`tfl-pp-cli journey results`** - Perform a Journey Planner search from the parameters specified in simple types

### line

Manage line

- **`tfl-pp-cli line disruption-by-mode`** - Get disruptions for all lines of the given modes.
- **`tfl-pp-cli line get`** - Gets lines that match the specified line ids.
- **`tfl-pp-cli line get-by-mode`** - Gets lines that serve the given modes.
- **`tfl-pp-cli line meta-disruption-categories`** - Gets a list of valid disruption categories
- **`tfl-pp-cli line meta-modes`** - Gets a list of valid modes
- **`tfl-pp-cli line meta-service-types`** - Gets a list of valid ServiceTypes to filter on
- **`tfl-pp-cli line meta-severity`** - Gets a list of valid severity codes
- **`tfl-pp-cli line route`** - Get all valid routes for all lines, including the name and id of the originating and terminating stops for each route.
- **`tfl-pp-cli line route-by-mode`** - Gets all lines and their valid routes for given modes, including the name and id of the originating and terminating stops for each route
- **`tfl-pp-cli line search`** - Search for lines or routes matching the query string
- **`tfl-pp-cli line status-by-mode`** - Gets the line status of for all lines for the given modes
- **`tfl-pp-cli line status-by-severity`** - Gets the line status for all lines with a given severity
            A list of valid severity codes can be obtained from a call to Line/Meta/Severity

### mode

Manage mode

- **`tfl-pp-cli mode`** - Returns the service type active for a mode.
            Currently only supports tube

### occupancy

Manage occupancy

- **`tfl-pp-cli occupancy get`** - Gets the occupancy for a car park with a given id
- **`tfl-pp-cli occupancy get-all-charge-connector-status`** - Gets the occupancy for all charge connectors
- **`tfl-pp-cli occupancy get-bike-points-occupancies`** - Get the occupancy for bike points.
- **`tfl-pp-cli occupancy get-charge-connector-status`** - Gets the occupancy for a charge connectors with a given id (sourceSystemPlaceId)

### place

Manage place

- **`tfl-pp-cli place get`** - Gets the place with the given id.
- **`tfl-pp-cli place get-by-geo`** - Gets the places that lie within a geographic region. The geographic region of interest can either be specified
            by using a lat/lon geo-point and a radius in metres to return places within the locus defined by the lat/lon of
            its centre or alternatively, by the use of a bounding box defined by the lat/lon of its north-west and south-east corners.
            Optionally filters on type and can strip properties for a smaller payload.
- **`tfl-pp-cli place get-by-type`** - Gets all places of a given type
- **`tfl-pp-cli place get-streets-by-post-code`** - Gets the set of streets associated with a post code.
- **`tfl-pp-cli place meta-categories`** - Gets a list of all of the available place property categories and keys.
- **`tfl-pp-cli place meta-types`** - Gets a list of the available types of Place.
- **`tfl-pp-cli place search`** - Gets all places that matches the given query

### road

Manage road

- **`tfl-pp-cli road disrupted-streets`** - Gets a list of disrupted streets. If no date filters are provided, current disruptions are returned.
- **`tfl-pp-cli road disruption-by-id`** - Gets a list of active disruptions filtered by disruption Ids.
- **`tfl-pp-cli road get`** - Gets all roads managed by TfL
- **`tfl-pp-cli road get-ids`** - Gets the road with the specified id (e.g. A1)
- **`tfl-pp-cli road meta-categories`** - Gets a list of valid RoadDisruption categories
- **`tfl-pp-cli road meta-severities`** - Gets a list of valid RoadDisruption severity codes

### site_search

Manage site search

- **`tfl-pp-cli site-search search-bus-schedules`** - Searches the bus schedules folder on S3 for a given bus number.
- **`tfl-pp-cli site-search search-get`** - Search the site for occurrences of the query string. The maximum number of results returned is equal to the maximum page size
            of 100. To return subsequent pages, use the paginated overload.
- **`tfl-pp-cli site-search search-meta-categories`** - Gets the available search categories.
- **`tfl-pp-cli site-search search-meta-search-providers`** - Gets the available searchProvider names.
- **`tfl-pp-cli site-search search-meta-sorts`** - Gets the available sorting options.

### stop-point

Manage stop point

- **`tfl-pp-cli stop-point disruption-by-mode`** - Gets a distinct list of disrupted stop points for the given modes
- **`tfl-pp-cli stop-point get`** - Gets a list of StopPoints corresponding to the given list of stop ids.
- **`tfl-pp-cli stop-point get-by-geo-point`** - Gets a list of StopPoints within {radius} by the specified criteria
- **`tfl-pp-cli stop-point get-by-mode`** - Gets a list of StopPoints filtered by the modes available at that StopPoint.
- **`tfl-pp-cli stop-point get-by-sms`** - Gets a StopPoint for a given sms code.
- **`tfl-pp-cli stop-point get-by-type`** - Gets all stop points of a given type
- **`tfl-pp-cli stop-point get-by-type-with-pagination`** - Gets all the stop points of given type(s) with a page number
- **`tfl-pp-cli stop-point get-service-types`** - Gets the service types for a given stoppoint
- **`tfl-pp-cli stop-point list`** - Search StopPoints by their common name, or their 5-digit Countdown Bus Stop Code.
- **`tfl-pp-cli stop-point meta-categories`** - Gets the list of available StopPoint additional information categories
- **`tfl-pp-cli stop-point meta-modes`** - Gets the list of available StopPoint modes
- **`tfl-pp-cli stop-point meta-stop-types`** - Gets the list of available StopPoint types
- **`tfl-pp-cli stop-point search`** - Search StopPoints by their common name, or their 5-digit Countdown Bus Stop Code.

### travel-times

Manage travel times

- **`tfl-pp-cli travel-times get-compare-overlay`** - Gets the TravelTime overlay.
- **`tfl-pp-cli travel-times get-overlay`** - Gets the TravelTime overlay.

### vehicle

Manage vehicle



### bikes


- **`tfl-pp-cli bikes near`** - Find the nearest Santander Cycles dock with bikes, e-bikes or free spaces.


### changed


- **`tfl-pp-cli changed`** - Show only lines whose status changed since the last check.


### commute


- **`tfl-pp-cli commute`** - Plan a journey and see which legs run on a line that is currently disrupted.


### disrupted


- **`tfl-pp-cli disrupted`** - See everything that is not Good Service across tube, DLR, Overground, Elizabeth line and roads, worst first.


### next


- **`tfl-pp-cli next`** - Get the next trains or buses at a stop by typing its name, not its naptan id.


### reliability


- **`tfl-pp-cli reliability`** - See which lines were disrupted most over the past days from stored snapshots.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`tfl-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`tfl-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`tfl-pp-cli learnings list`** - Inspect taught rows
- **`tfl-pp-cli learnings forget <query>`** - Undo a teach
- **`tfl-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`tfl-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`tfl-pp-cli teach-pattern`** - Install a query/resource template up front
- **`tfl-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `TFL_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `tfl-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
tfl-pp-cli accident-stats --year 42

# JSON for scripting and agents
tfl-pp-cli accident-stats --year 42 --json
# Filter to specific fields by name
tfl-pp-cli accident-stats --year 42 --json --select <field>[,<field>...]

# Dry run — show the request without sending
tfl-pp-cli accident-stats --year 42 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
tfl-pp-cli accident-stats --year 42 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Health Check

```bash
tfl-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `tfl-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/tfl-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\tfl-pp-cli\config.toml` on Windows; `--home`, `TFL_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `TFL_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `TFL_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `TFL_APP_KEY` | per_call | No | Optional free TfL app key; raises the anonymous rate limit. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `tfl-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `tfl-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $TFL_APP_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 429 Too Many Requests** — Anonymous quota hit; wait a minute or export TFL_APP_KEY=<your free key>
- **next says no stop matched** — Try another spelling, narrow with --modes tube, or pass a naptan id like 940GZZLUOXC

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**daanrongen/tfl-mcp**](https://github.com/daanrongen/tfl-mcp) — TypeScript
- [**oneill9/tfl-mcp-server**](https://github.com/oneill9/tfl-mcp-server) — TypeScript
- [**jamesalexatkin/tfl-cli**](https://github.com/jamesalexatkin/tfl-cli) — Go
- [**bluedaniel/gotube**](https://github.com/bluedaniel/gotube) — Go
- [**nitronoid/tfl-status**](https://github.com/nitronoid/tfl-status) — Rust
- [**smallwat3r/tubestatus**](https://github.com/smallwat3r/tubestatus) — Shell

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
