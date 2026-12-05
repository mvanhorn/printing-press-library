# Swiss public transport (transport.opendata.ch) CLI

**Swiss trains, trams, buses and boats from the terminal: connections, departure boards, delays, prices and where to stand on the platform.**

Covers every transport.opendata.ch endpoint, including trip, formation and fare. Adds answers that take several calls by hand: price for plan-and-price, transfers for change slack, delays for a station summary, follow for a live train position and coach for the platform sector.

Learn more at [Swiss public transport (transport.opendata.ch)](https://transport.opendata.ch).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `swiss-transport-pp-cli` binary and the `pp-swiss-transport` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install swiss-transport
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install swiss-transport --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install swiss-transport --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install swiss-transport --agent claude-code
npx -y @mvanhorn/printing-press-library install swiss-transport --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/cmd/swiss-transport-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/swiss-transport-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install swiss-transport --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-swiss-transport --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-swiss-transport --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install swiss-transport --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/swiss-transport-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install both binaries and configure the server manually. The MCP server runs the transit commands (`next`, `last`, `delays`, `follow`, `transfers`, `coach`, `price`) through the companion `swiss-transport-pp-cli` binary, so install it too:

```bash
go install github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/cmd/swiss-transport-pp-mcp@latest
go install github.com/mvanhorn/printing-press-library/library/travel/swiss-transport/cmd/swiss-transport-pp-cli@latest
```

The server finds the companion next to its own executable first (both land in `$(go env GOPATH)/bin` above), then at `SWISS_TRANSPORT_CLI_PATH`, then on `PATH`. Claude Desktop does not inherit your shell `PATH`, so if the binaries live elsewhere, point the server at the CLI explicitly with `"env": {"SWISS_TRANSPORT_CLI_PATH": "/absolute/path/to/swiss-transport-pp-cli"}` in the config below.

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "swiss-transport": {
      "command": "swiss-transport-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`swiss-transport-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `SWISS_TRANSPORT_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `SWISS_TRANSPORT_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export SWISS_TRANSPORT_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
swiss-transport-pp-mcp --transport http
```

Set `SWISS_TRANSPORT_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirms the CLI is installed; no key is needed.
swiss-transport-pp-cli doctor --dry-run

# Find a station and its id.
swiss-transport-pp-cli locations --query Basel

# Next connections with platform and delay.
swiss-transport-pp-cli next Bern Basel --count 3

# How disrupted a station is right now.
swiss-transport-pp-cli delays "Zürich HB"

```

## Unique Features

### Cross-endpoint answers
- **`price`** — Get the next connections between two stations with the full and half-fare ticket price in both classes, in one call.

  _Reach for this when a user asks what a trip costs; it avoids hand-passing a connection object into the fare endpoint._

  ```bash
  swiss-transport-pp-cli price Bern Basel --count 2 --agent
  ```
- **`follow`** — See where a specific train is now: last stop passed, next stop, current delay and remaining stops.

  _Use this for 'where is IR 707' or 'is my train running' questions._

  ```bash
  swiss-transport-pp-cli follow 707 --agent
  ```
- **`coach`** — Find which platform sector to wait at for 1st class, bicycles, family, restaurant or wheelchair coaches on your next train.

  _Use this when a user needs to know where on the platform to stand._

  ```bash
  swiss-transport-pp-cli coach Bern Interlaken --want bicycle --agent
  ```

### Commuter answers
- **`next`** — See the next few connections between two stations as one compact row each, with platform, delay, changes and crowding.

  _Use this for 'when is the next train' questions; output is a few small rows, not a deep JSON tree._

  ```bash
  swiss-transport-pp-cli next Winterthur "Zürich HB" --count 3 --agent
  ```
- **`transfers`** — See how many minutes you have at each change, with real-time delays applied, and which changes are tight or already missed.

  _Use this when a user asks whether they will make a connection._

  ```bash
  swiss-transport-pp-cli transfers Lausanne Zermatt --min-slack 4 --agent
  ```
- **`delays`** — Count on-time, late and cancelled departures at a station, with median and worst delays.

  _Use this to answer 'is the network messed up right now' for a station without reading every departure._

  ```bash
  swiss-transport-pp-cli delays "Zürich HB" --limit 40 --agent
  ```
- **`last`** — Find the last connection of the day between two stations.

  _Use this for 'what is the last train tonight' questions._

  ```bash
  swiss-transport-pp-cli last "Zürich HB" Winterthur --agent
  ```

## Recipes

### Price the next trains

```bash
swiss-transport-pp-cli price Bern Basel --count 2 --agent
```

Connections with 1st and 2nd class full and half-fare prices.

### Narrow a connection search

```bash
swiss-transport-pp-cli connections --from Lausanne --to Genève --limit 2 --agent --select connections.from.departure,connections.to.arrival,connections.duration
```

Keeps only departure, arrival and duration from the deeply nested connection objects.

### Will I make my change?

```bash
swiss-transport-pp-cli transfers Lausanne Zermatt --agent
```

Minutes of slack at each change, flagged when tight.

### Where to wait with a bike

```bash
swiss-transport-pp-cli coach Bern Interlaken --want bicycle
```

Platform and sector of the bicycle coach on the next train.

## Usage

Run `swiss-transport-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `SWISS_TRANSPORT_CONFIG_DIR`, `SWISS_TRANSPORT_DATA_DIR`, `SWISS_TRANSPORT_STATE_DIR`, or `SWISS_TRANSPORT_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `SWISS_TRANSPORT_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export SWISS_TRANSPORT_HOME=/srv/swiss-transport
swiss-transport-pp-cli doctor
```

Under `SWISS_TRANSPORT_HOME=/srv/swiss-transport`, the four dirs resolve to `/srv/swiss-transport/config`, `/srv/swiss-transport/data`, `/srv/swiss-transport/state`, and `/srv/swiss-transport/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:SWISS_TRANSPORT_HOME = "C:\srv\swiss-transport"
swiss-transport-pp-cli doctor
```

Under `$env:SWISS_TRANSPORT_HOME = "C:\srv\swiss-transport"`, the four dirs resolve to `C:\srv\swiss-transport\config`, `C:\srv\swiss-transport\data`, `C:\srv\swiss-transport\state`, and `C:\srv\swiss-transport\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "swiss-transport": {
      "command": "swiss-transport-pp-mcp",
      "env": {
        "SWISS_TRANSPORT_HOME": "/srv/swiss-transport"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `SWISS_TRANSPORT_DATA_DIR` overrides an explicit `--home` for that kind. Use `SWISS_TRANSPORT_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `SWISS_TRANSPORT_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `swiss-transport-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `swiss-transport-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `swiss-transport-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `SWISS_TRANSPORT_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `SWISS_TRANSPORT_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### connections

Manage connections

- **`swiss-transport-pp-cli connections --from <a> --to <b>`** - The next connections from one stop to another.

### fare

Manage fare

- **`swiss-transport-pp-cli fare`** - Price one connection: pipe a connection from `connections` on stdin with `--stdin`. The answer is the price of a point-to-point ticket for one adult, full and with a half-fare card, in both classes, from the national fare service (NOVA). Prices are kept for days; when the shared quota is spent for the minute or the day, the answer is 503.

### formation

Manage formation

- **`swiss-transport-pp-cli formation`** - Coaches, sectors, classes and what each coach offers, the front first.

### health

Manage health

- **`swiss-transport-pp-cli health`** - Who is running, and in which timezone.

The timestamp is not decoration: it carries the offset, so a container that
came up on UTC says so in the smoke test instead of in the data months
later.

### locations

Manage locations

- **`swiss-transport-pp-cli locations`** - Stations by name, or the stations nearest a coordinate.

### stationboard

Manage stationboard

- **`swiss-transport-pp-cli stationboard`** - The next journeys leaving from (or arriving at) one stop.

### trip

Manage trip

- **`swiss-transport-pp-cli trip`** - Every stop of one trip, with platforms and real time.


### coach


- **`swiss-transport-pp-cli coach`** - Find which platform sector to wait at for 1st class, bicycles, family, restaurant or wheelchair coaches on your next train.


### delays


- **`swiss-transport-pp-cli delays`** - Count on-time, late and cancelled departures at a station, with median and worst delays.


### follow


- **`swiss-transport-pp-cli follow`** - See where a specific train is now: last stop passed, next stop, current delay and remaining stops.


### last


- **`swiss-transport-pp-cli last`** - Find the last connection of the day between two stations.


### next


- **`swiss-transport-pp-cli next`** - See the next few connections between two stations as one compact row each, with platform, delay, changes and crowding.


### price


- **`swiss-transport-pp-cli price`** - Get the next connections between two stations with the full and half-fare ticket price in both classes, in one call.


### transfers


- **`swiss-transport-pp-cli transfers`** - See how many minutes you have at each change, with real-time delays applied, and which changes are tight or already missed.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`swiss-transport-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`swiss-transport-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`swiss-transport-pp-cli learnings list`** - Inspect taught rows
- **`swiss-transport-pp-cli learnings forget <query>`** - Undo a teach
- **`swiss-transport-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`swiss-transport-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`swiss-transport-pp-cli teach-pattern`** - Install a query/resource template up front
- **`swiss-transport-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `SWISS_TRANSPORT_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `swiss-transport-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
swiss-transport-pp-cli connections

# JSON for scripting and agents
swiss-transport-pp-cli connections --json
# Filter to specific fields
swiss-transport-pp-cli connections --json --select connections,from,stations

# Dry run — show the request without sending
swiss-transport-pp-cli connections --dry-run

# Agent mode — JSON + compact + no prompts in one flag
swiss-transport-pp-cli connections --agent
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
swiss-transport-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `swiss-transport-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/swiss-transport-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\swiss-transport-pp-cli\config.toml` on Windows; `--home`, `SWISS_TRANSPORT_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `SWISS_TRANSPORT_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `SWISS_TRANSPORT_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Find station names and ids with `swiss-transport-pp-cli locations --query <name>`

### API-specific
- **fare returns no price or HTTP 503** — The fare service quota is spent for the minute or day; retry later, the connection itself is still valid.
- **coach says formation status pending** — Formations publish about three hours before departure; rerun closer to departure or pass a later train.
- **Requests get slow or throttled** — Avoid polling the same query every few seconds; real-time data refreshes about every 30 seconds.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**fahrplan**](https://github.com/the-compiler/fahrplan) — Python
- [**sbb-tui**](https://github.com/necrom4/sbb-tui) — Go
- [**public-transport-cli (spt_cli)**](https://github.com/sacovo/public-transport-cli) — Rust
- [**opentransport-client**](https://github.com/minderjan/opentransport-client) — Go
- [**transprt**](https://github.com/ghn/transprt) — Ruby

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
