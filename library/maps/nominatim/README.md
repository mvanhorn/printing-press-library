# Nominatim CLI

**OpenStreetMap geocoding from the terminal, with the OSMF usage policy built in: 1 request/second, an identifying User-Agent, and a local cache.**

Search places, reverse-geocode coordinates, look up OSM objects by id, and inspect place details against the public Nominatim server or your own instance. Every request is throttled to one per second and identified as nominatim-pp-cli, and results land in a local store so repeat lookups cost nothing.

## Install

The recommended path installs both the `nominatim-pp-cli` binary and the `pp-nominatim` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install nominatim
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install nominatim --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install nominatim --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install nominatim --agent claude-code
npx -y @mvanhorn/printing-press-library install nominatim --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/maps/nominatim/cmd/nominatim-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/nominatim-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install nominatim --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-nominatim --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-nominatim --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install nominatim --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/nominatim-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/maps/nominatim/cmd/nominatim-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "nominatim": {
      "command": "nominatim-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`nominatim-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `NOMINATIM_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `NOMINATIM_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export NOMINATIM_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
nominatim-pp-mcp --transport http
```

Set `NOMINATIM_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No API key. The public server at nominatim.openstreetmap.org is free under the OSMF usage policy (https://operations.osmfoundation.org/policies/nominatim/): at most 1 request per second, an identifying User-Agent, cached results, no bulk or systematic geocoding, and no autocomplete-as-you-type. The CLI enforces the 1 request/second ceiling client-side and sends User-Agent nominatim-pp-cli/<version>. To use your own Nominatim instance, set NOMINATIM_BASE_URL (or base_url in the config file).

## Quick Start

```bash
# Check config and the resolved server without making a request
nominatim-pp-cli doctor --dry-run

# Confirm the server is up and see when its OSM data was last updated
nominatim-pp-cli status

# Forward-geocode a free-form query
nominatim-pp-cli geocode --query "Eiffel Tower" --limit 1

# Reverse-geocode a coordinate; negative longitudes need the --lon=-122.6784 form
nominatim-pp-cli reverse --lat=45.5152 --lon=-122.6784 --zoom 10

# Fetch an OSM object by its type-prefixed id
nominatim-pp-cli lookup --osm-ids W5013364

```

## Unique Features

### Policy-safe geocoding workflows
- **`batch`** — Geocode a short list of addresses serially at 1 request/second, with cached rows skipped on re-runs and a low-confidence flag on weak matches.

  _Reach for this instead of looping geocode calls: it respects the usage policy, resumes for free, and flags rows that need a human look._

  _`--timeout` applies to each request. If any row errors or the run is interrupted, unfinished rows are listed as `error` or `not_run` and the command exits 5 with the count._

  ```bash
  nominatim-pp-cli batch --addresses "Eiffel Tower|Louvre Museum" --agent
  ```

### Answers no single endpoint gives
- **`distance`** — Get the great-circle distance and bearing between two places or coordinates in one command.

  _Use it for 'how far is X from Y' questions instead of doing two lookups and the math inline._

  ```bash
  nominatim-pp-cli distance "Eiffel Tower" "Louvre Museum" --unit km --agent
  ```
- **`where`** — Turn a coordinate into a short label like 'Pearl District, Portland, Oregon, United States' at the level you choose.

  _Use it when a person-readable place name is the answer, not the full address object._

  ```bash
  nominatim-pp-cli where 45.5152,-122.6784 --level city --agent
  ```

### Self-hosting and server checks
- **`freshness`** — Check how old a Nominatim server's OSM data is and exit non-zero when it is older than your threshold.

  _Use it in cron or CI to catch a stalled replication on a self-hosted instance._

  ```bash
  nominatim-pp-cli freshness --max-age 48h --agent
  ```
- **`server-diff`** — Run the same query against two Nominatim servers and see where their answers disagree.

  _Use it after an import or update to check a self-hosted instance against the public server._

  _CLI only: it is not exposed as an MCP tool, because `--against` can name any host._

  ```bash
  nominatim-pp-cli server-diff "Eiffel Tower" --against https://nominatim.openstreetmap.org --agent
  ```

## Recipes

### Structured address geocode

```bash
nominatim-pp-cli geocode --street "Avenue des Champs-Elysees" --city Paris --country fr --limit 1
```

Structured fields match addresses more precisely than a free-form query.

### Compact coordinates for an agent

```bash
nominatim-pp-cli geocode --query "Golden Gate Bridge" --limit 1 --agent --select display_name,lat,lon,osm_type,osm_id
```

Narrow the response to the fields an agent actually needs.

### Neighborhood for a southern-hemisphere coordinate

```bash
nominatim-pp-cli reverse --lat=-33.8568 --lon=151.2153 --zoom 14
```

Zoom 14 returns suburb-level results; negative values use the equals form.

### Address hierarchy for an OSM object

```bash
nominatim-pp-cli details --osmtype W --osmid 5013364 --addressdetails 1
```

Shows which suburb, city, state and country an object sits in.

### Distance between two landmarks

```bash
nominatim-pp-cli distance "Eiffel Tower" "Louvre Museum" --unit km
```

Resolves both names, then reports great-circle distance and bearing.

## Usage

Run `nominatim-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `NOMINATIM_CONFIG_DIR`, `NOMINATIM_DATA_DIR`, `NOMINATIM_STATE_DIR`, or `NOMINATIM_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `NOMINATIM_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export NOMINATIM_HOME=/srv/nominatim
nominatim-pp-cli doctor
```

Under `NOMINATIM_HOME=/srv/nominatim`, the four dirs resolve to `/srv/nominatim/config`, `/srv/nominatim/data`, `/srv/nominatim/state`, and `/srv/nominatim/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:NOMINATIM_HOME = "C:\srv\nominatim"
nominatim-pp-cli doctor
```

Under `$env:NOMINATIM_HOME = "C:\srv\nominatim"`, the four dirs resolve to `C:\srv\nominatim\config`, `C:\srv\nominatim\data`, `C:\srv\nominatim\state`, and `C:\srv\nominatim\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "nominatim": {
      "command": "nominatim-pp-mcp",
      "env": {
        "NOMINATIM_HOME": "/srv/nominatim"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `NOMINATIM_DATA_DIR` overrides an explicit `--home` for that kind. Use `NOMINATIM_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `NOMINATIM_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `nominatim-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for 24 hours (the OSMF usage policy asks clients to cache) under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `nominatim-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `nominatim-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `NOMINATIM_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), and nothing new is written to the store. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `NOMINATIM_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### details

Full details for one place, including address hierarchy and linked places (Nominatim /details)

- **`nominatim-pp-cli details`** - Show everything Nominatim knows about one OSM object: names, tags, address hierarchy, linked places. Identify it with --osmtype and --osmid (preferred, stable) or --place-id (instance-local).

### geocode

Forward geocoding: find places by free-form query or structured address (Nominatim /search)

- **`nominatim-pp-cli geocode`** - Search OSM places by free-form query or structured address. One request per call, throttled to 1 request/second.

### lookup

Look up OSM objects by id (Nominatim /lookup)

- **`nominatim-pp-cli lookup`** - Look up address details for up to 50 OSM objects by id. Ids are type-prefixed: N (node), W (way), R (relation), like W5013364,R7444

### reverse

Reverse geocoding: find the address or place at a coordinate (Nominatim /reverse)

- **`nominatim-pp-cli reverse`** - Find the nearest address or place for a latitude/longitude. Negative values work: --lat=-33.8568 --lon=151.2153

### status

Server health and data freshness (Nominatim /status)

- **`nominatim-pp-cli status`** - Report server status, software version and when the OSM data was last updated


### batch


- **`nominatim-pp-cli batch`** - Geocode a short list of addresses serially at 1 request/second, with cached rows skipped on re-runs and a low-confidence flag on weak matches.


### distance


- **`nominatim-pp-cli distance`** - Get the great-circle distance and bearing between two places or coordinates in one command.


### freshness


- **`nominatim-pp-cli freshness`** - Check how old a Nominatim server's OSM data is and exit non-zero when it is older than your threshold.


### server-diff


- **`nominatim-pp-cli server-diff`** - Run the same query against two Nominatim servers and see where their answers disagree.


### where


- **`nominatim-pp-cli where`** - Turn a coordinate into a short label like 'Pearl District, Portland, Oregon, United States' at the level you choose.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`nominatim-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`nominatim-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`nominatim-pp-cli learnings list`** - Inspect taught rows
- **`nominatim-pp-cli learnings forget <query> --all`** - Undo a teach
- **`nominatim-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`nominatim-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`nominatim-pp-cli teach-pattern`** - Install a query/resource template up front
- **`nominatim-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `NOMINATIM_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `nominatim-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
nominatim-pp-cli details

# JSON for scripting and agents
nominatim-pp-cli details --osmtype W --osmid 5013364 --json
# Filter to specific fields
nominatim-pp-cli details --osmtype W --osmid 5013364 --json --select place_id,osm_type,osm_id

# Dry run — show the request without sending
nominatim-pp-cli details --osmtype W --osmid 5013364 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
nominatim-pp-cli details --osmtype W --osmid 5013364 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - read commands can answer from the local SQLite store with `--data-source local`
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `1` stale data (`freshness`), `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
nominatim-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `nominatim-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/nominatim-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\nominatim-pp-cli\config.toml` on Windows; `--home`, `NOMINATIM_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `NOMINATIM_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `NOMINATIM_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the OSM type and id, or run `geocode` to find the object first

### API-specific
- **HTTP 403 or 429 from nominatim.openstreetmap.org** — You are being throttled or blocked under the usage policy. Slow down, keep requests serial, and for heavy use point NOMINATIM_BASE_URL at your own Nominatim instance.
- **Negative latitude/longitude parsed as a flag** — Use the equals form: --lat=-33.8568 --lon=151.2153
- **Empty array from geocode** — Loosen the query, drop --countrycodes/--bounded, or try structured flags like --city and --country instead of --query

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**geopy**](https://github.com/geopy/geopy) — Python (4875 stars)
- [**cyanheads/openstreetmap-mcp-server**](https://github.com/cyanheads/openstreetmap-mcp-server) — TypeScript (10 stars)
- [**tpp6me/osm-mcp-server**](https://github.com/tpp6me/osm-mcp-server) — Python (6 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
