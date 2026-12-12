# OSRM CLI

**Drive times, routes and closest-of-N answers from any OSRM server, without hand-building URLs or reshaping matrices.**

The OSRM route, table, nearest, match and trip services with their documented query options, plus answer-shaped commands: closest ranks places by drive time, assign picks the nearest depot per job, tour orders stops, detour prices an extra stop, and directions prints readable turn-by-turn steps. It defaults to the public demo server at a polite 1 request per second and points at your own OSRM with one setting.

## Install

The recommended path installs both the `osrm-pp-cli` binary and the `pp-osrm` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install osrm
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install osrm --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install osrm --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install osrm --agent claude-code
npx -y @mvanhorn/printing-press-library install osrm --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/maps/osrm/cmd/osrm-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/osrm-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install osrm --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-osrm --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-osrm --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install osrm --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/osrm-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install both the MCP server and the companion CLI binary (the mirrored novel tools invoke `osrm-pp-cli` as a child process) and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/maps/osrm/cmd/osrm-pp-cli@latest
go install github.com/mvanhorn/printing-press-library/library/maps/osrm/cmd/osrm-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "osrm": {
      "command": "osrm-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`osrm-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `OSRM_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `OSRM_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export OSRM_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
osrm-pp-mcp --transport http
```

Set `OSRM_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check config and the server URL without a network call
osrm-pp-cli doctor --dry-run

# Distance (m) and duration (s) between two lon,lat points
osrm-pp-cli route driving '13.388860,52.517037;13.397634,52.529407' --overview false

# Rank three places by drive time from the first
osrm-pp-cli closest 13.388860,52.517037 13.397634,52.529407 13.428555,52.523219 13.377704,52.516275

# Readable turn-by-turn steps
osrm-pp-cli directions 13.388860,52.517037 13.397634,52.529407

```

## Unique Features

### Answers instead of matrices
- **`closest`** — Rank candidate places by real drive time or distance from one origin, with an optional time threshold.

  _Reach for this when asked which of several places is nearest by car; one call instead of N routes and no matrix math in context._

  ```bash
  osrm-pp-cli closest 13.388860,52.517037 13.397634,52.529407 13.428555,52.523219 13.377704,52.516275 --within 15m --agent
  ```
- **`directions`** — Numbered turn-by-turn instructions with road names and distances for a drive.

  _Use when a user wants to read directions, not parse step arrays._

  ```bash
  osrm-pp-cli directions 13.388860,52.517037 13.397634,52.529407
  ```

### Planning with several stops
- **`assign`** — Give each job its nearest depot or driver by drive time, with per-depot job counts.

  _Use for dispatch questions with several origins and several destinations._

  ```bash
  osrm-pp-cli assign --from '13.388860,52.517037;13.428555,52.523219' --to '13.397634,52.529407;13.377704,52.516275;13.412950,52.521918' --agent
  ```
- **`tour`** — Best visiting order for a set of stops with per-leg and cumulative drive time, mapped back to your input order.

  _Use when the user has an unordered list of stops and wants a plan._

  ```bash
  osrm-pp-cli tour 13.388860,52.517037 13.397634,52.529407 13.428555,52.523219 13.377704,52.516275
  ```
- **`detour`** — Rank candidate stops by how much time and distance each adds to an A-to-B drive.

  _Use when deciding where to stop for fuel, food or an extra job on the way._

  ```bash
  osrm-pp-cli detour 13.388860,52.517037 13.428555,52.523219 13.397634,52.529407 13.377704,52.516275
  ```

## Recipes

### Nearest place by car

```bash
osrm-pp-cli closest 13.388860,52.517037 13.397634,52.529407 13.428555,52.523219 --by duration --limit 1 --agent
```

One table call; returns the single nearest candidate with duration and distance.

### Just the totals

```bash
osrm-pp-cli route driving '13.388860,52.517037;13.397634,52.529407' --overview false --agent --select routes.distance,routes.duration
```

Narrow the route response to distance and duration for agents.

### Dispatch jobs to depots

```bash
osrm-pp-cli assign --from '13.388860,52.517037;13.428555,52.523219' --to '13.397634,52.529407;13.377704,52.516275'
```

Each job gets its nearest depot by drive time.

### Order an errand loop

```bash
osrm-pp-cli tour 13.388860,52.517037 13.397634,52.529407 13.428555,52.523219 --roundtrip
```

Visiting order with cumulative time, back to the start.

### Cheapest stop on the way

```bash
osrm-pp-cli detour 13.388860,52.517037 13.428555,52.523219 13.397634,52.529407 13.377704,52.516275
```

Ranks candidate stops by added minutes to the A-to-B drive.

## Demo server usage policy

By default the CLI talks to the public OSRM demo server at `https://router.project-osrm.org`. That server is for light, interactive use only:

- At most 1 request per second. The CLI enforces this by default (`--rate-limit 1`).
- No bulk or production workloads. It is a shared demo with no uptime guarantee, and table and trip responses can be slow when it is busy.
- Car routing only. The `driving` profile is served; bike and foot need your own server.
- Every request sends the User-Agent `osrm-pp-cli/<version>` and nothing else that identifies you.

For anything heavier, run your own OSRM (for example the `osrm/osrm-backend` Docker image) and point the CLI at it:

```bash
export OSRM_BASE_URL=http://localhost:5000      # or set base_url in the config file
osrm-pp-cli --rate-limit 0 table driving '13.388860,52.517037;13.397634,52.529407'
```

Coordinates are always `lon,lat` (longitude first). Put `--` before positional coordinates when the first one is negative, for example `osrm-pp-cli closest -- -122.67,45.52 -122.68,45.51`.

## Usage

Run `osrm-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `OSRM_CONFIG_DIR`, `OSRM_DATA_DIR`, `OSRM_STATE_DIR`, or `OSRM_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `OSRM_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export OSRM_HOME=/srv/osrm
osrm-pp-cli doctor
```

Under `OSRM_HOME=/srv/osrm`, the four dirs resolve to `/srv/osrm/config`, `/srv/osrm/data`, `/srv/osrm/state`, and `/srv/osrm/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:OSRM_HOME = "C:\srv\osrm"
osrm-pp-cli doctor
```

Under `$env:OSRM_HOME = "C:\srv\osrm"`, the four dirs resolve to `C:\srv\osrm\config`, `C:\srv\osrm\data`, `C:\srv\osrm\state`, and `C:\srv\osrm\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "osrm": {
      "command": "osrm-pp-mcp",
      "env": {
        "OSRM_HOME": "/srv/osrm"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `OSRM_DATA_DIR` overrides an explicit `--home` for that kind. Use `OSRM_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `OSRM_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `osrm-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `osrm-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `osrm-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `OSRM_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `OSRM_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### match

Map-match a noisy GPS trace onto the road network

- **`osrm-pp-cli match <profile> <coordinates>`** - Match GPS points to the most plausible route

### nearest

Snap a coordinate to the nearest road segments

- **`osrm-pp-cli nearest <profile> <coordinates>`** - Snap one lon,lat coordinate to the street network and return the nearest matches

### route

Fastest route between coordinates in the given order, with distance (m), duration (s), legs and optional turn-by-turn steps

- **`osrm-pp-cli route <profile> <coordinates>`** - Find the fastest route through two or more lon,lat coordinates

### table

Duration and distance matrix between all pairs of coordinates (or chosen sources/destinations)

- **`osrm-pp-cli table <profile> <coordinates>`** - Compute a duration (s) and/or distance (m) matrix

### trip

Solve the traveling salesman problem: best visiting order for the coordinates

- **`osrm-pp-cli trip <profile> <coordinates>`** - Find the fastest round trip or open trip visiting all coordinates


### assign


- **`osrm-pp-cli assign`** - Give each job its nearest depot or driver by drive time, with per-depot job counts.


### closest


- **`osrm-pp-cli closest`** - Rank candidate places by real drive time or distance from one origin, with an optional time threshold.


### detour


- **`osrm-pp-cli detour`** - Rank candidate stops by how much time and distance each adds to an A-to-B drive.


### directions


- **`osrm-pp-cli directions`** - Numbered turn-by-turn instructions with road names and distances for a drive.


### tour


- **`osrm-pp-cli tour`** - Best visiting order for a set of stops with per-leg and cumulative drive time, mapped back to your input order.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`osrm-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`osrm-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`osrm-pp-cli learnings list`** - Inspect taught rows
- **`osrm-pp-cli learnings forget <query>`** - Undo a teach
- **`osrm-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`osrm-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`osrm-pp-cli teach-pattern`** - Install a query/resource template up front
- **`osrm-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `OSRM_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `osrm-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
osrm-pp-cli match driving '13.388798,52.517033;13.390240,52.517229;13.391700,52.517400;13.393100,52.517580'

# JSON for scripting and agents
osrm-pp-cli match driving '13.388798,52.517033;13.390240,52.517229;13.391700,52.517400;13.393100,52.517580' --json
# Filter to specific fields by name
osrm-pp-cli match driving '13.388798,52.517033;13.390240,52.517229;13.391700,52.517400;13.393100,52.517580' --json --select <field>[,<field>...]

# Dry run — show the request without sending
osrm-pp-cli match driving '13.388798,52.517033;13.390240,52.517229;13.391700,52.517400;13.393100,52.517580' --dry-run

# Agent mode — JSON + compact + no prompts in one flag
osrm-pp-cli match driving '13.388798,52.517033;13.390240,52.517229;13.391700,52.517400;13.393100,52.517580' --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Cached** - GET responses are cached for five minutes; pass `--no-cache` for a fresh call
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
osrm-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `osrm-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/osrm-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\osrm-pp-cli\config.toml` on Windows; `--home`, `OSRM_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `OSRM_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `OSRM_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 429 or slow responses from router.project-osrm.org** — The demo server allows 1 request per second and no heavy use; point the CLI at your own server with OSRM_BASE_URL=http://localhost:5000
- **Coordinates snap to the wrong place or NoRoute** — OSRM takes lon,lat (longitude first); swap the numbers if you pasted lat,lon
- **A negative coordinate is read as a flag** — Put -- before positional coordinates, e.g. osrm-pp-cli closest -- -122.67,45.52 -122.68,45.51
- **bike or foot profile returns car routes** — The public demo serves driving only; run your own OSRM with the bike or foot profile and set OSRM_BASE_URL

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**py-osrm-client**](https://github.com/tomrss/py-osrm-client) — Python
- [**routingpy**](https://github.com/gis-ops/routingpy) — Python
- [**osm-mcp**](https://github.com/ni-c/osm-mcp) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
