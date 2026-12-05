# Open Brewery DB CLI

**Find breweries by place, type or radius, with real distances, crawl routes and an offline copy of the whole dataset.**

Every Open Brewery DB endpoint with validated filters and clean errors, plus answers the API can't give directly: radius search with distances (near), ordered brewery crawls (crawl) and filtered random picks (pick). After a one-time sync, it also analyzes the full dataset offline (gaps, hotspots, changes). No API key needed.

## Install

The recommended path installs both the `openbrewerydb-pp-cli` binary and the `pp-openbrewerydb` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install openbrewerydb
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install openbrewerydb --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install openbrewerydb --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install openbrewerydb --agent claude-code
npx -y @mvanhorn/printing-press-library install openbrewerydb --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/cmd/openbrewerydb-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/openbrewerydb-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install openbrewerydb --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-openbrewerydb --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-openbrewerydb --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install openbrewerydb --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/openbrewerydb-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/openbrewerydb/cmd/openbrewerydb-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "openbrewerydb": {
      "command": "openbrewerydb-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`openbrewerydb-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `OPENBREWERYDB_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `OPENBREWERYDB_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export OPENBREWERYDB_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
openbrewerydb-pp-mcp --transport http
```

Set `OPENBREWERYDB_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No authentication. Open Brewery DB is free and keyless; the API allows about 120 requests per minute.

## Quick Start

```bash
# Check the CLI is installed and configured; no network needed.
openbrewerydb-pp-cli doctor --dry-run

# List micro breweries in a city.
openbrewerydb-pp-cli breweries list --by-city san_diego --by-type micro --per-page 5

# Open breweries within 3 miles of downtown Portland, with distances.
openbrewerydb-pp-cli near --lat 45.5231 --lng -122.6765 --radius 3mi

# Counts by type and country for a state.
openbrewerydb-pp-cli breweries meta --by-state oregon

```

## Unique Features

### Location answers
- **`near`** — Breweries within a real radius of a point, nearest first, with distance on every row and closed or planned breweries hidden by default.

  _Reach for this when a question says 'near', 'within N miles' or 'walking distance' instead of over-fetching and filtering yourself._

  ```bash
  openbrewerydb-pp-cli near --lat 45.5231 --lng -122.6765 --radius 3mi --agent
  ```
- **`crawl`** — An ordered visit route of N open breweries from a starting point, with per-leg and total distance.

  _Use it to answer 'plan a brewery crawl' in one call with a ready itinerary._

  ```bash
  openbrewerydb-pp-cli crawl --lat 39.7539 --lng -104.9997 --stops 4 --radius 2km --agent
  ```
- **`pick`** — Random breweries that match a city, state, type or country filter, open-only by default.

  _Use it for 'pick somewhere for tonight' questions that still have constraints._

  ```bash
  openbrewerydb-pp-cli pick --city asheville --type micro --count 2 --agent
  ```

### Local dataset tools
- **`changes`** — After a sync, lists breweries added, removed, closed, retyped or moved since the baseline you saved with changes --save-baseline.

  _Use it after a weekly 'sync --resources breweries --full' (a full sync also prunes breweries removed upstream) to push new, closed and removed breweries downstream; it needs one completed full sync plus a --save-baseline run before it has anything to compare._

  ```bash
  openbrewerydb-pp-cli changes --agent
  ```
- **`gaps`** — After a sync, counts and lists breweries missing coordinates, phone or website, or with malformed US postal codes, grouped by state or country.

  _Use it to find rows worth fixing upstream or to know which fields you can trust; it reads only the local store, so run sync --resources breweries first._

  ```bash
  openbrewerydb-pp-cli gaps --field coords --agent
  ```
- **`hotspots`** — After a sync, ranks geographic clusters of breweries on an equal-size grid, with count, centroid and top cities per cell.

  _Use it to answer 'where is the best place for a brewery weekend' by real density; it reads only the local store, so run sync --resources breweries first._

  ```bash
  openbrewerydb-pp-cli hotspots --cell 25km --country "United States" --limit 5 --agent
  ```

## Recipes

### Breweries near a hotel

```bash
openbrewerydb-pp-cli near --lat 47.6062 --lng -122.3321 --radius 2km --agent --select name,brewery_type,distance_km,website_url
```

Bounded, distance-annotated answer with only the fields an agent needs.

### Plan a four-stop crawl

```bash
openbrewerydb-pp-cli crawl --lat 39.7539 --lng -104.9997 --stops 4 --radius 2km
```

Nearest-neighbor route with leg distances.

### Random brewpub in a city

```bash
openbrewerydb-pp-cli pick --city portland --state oregon --type brewpub
```

A filtered random pick the random endpoint can't do.

### Count breweries by type in a state

```bash
openbrewerydb-pp-cli breweries meta --by-state colorado --agent --select total,by_type
```

One call for state totals.

## Usage

Run `openbrewerydb-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `OPENBREWERYDB_CONFIG_DIR`, `OPENBREWERYDB_DATA_DIR`, `OPENBREWERYDB_STATE_DIR`, or `OPENBREWERYDB_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `OPENBREWERYDB_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export OPENBREWERYDB_HOME=/srv/openbrewerydb
openbrewerydb-pp-cli doctor
```

Under `OPENBREWERYDB_HOME=/srv/openbrewerydb`, the four dirs resolve to `/srv/openbrewerydb/config`, `/srv/openbrewerydb/data`, `/srv/openbrewerydb/state`, and `/srv/openbrewerydb/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:OPENBREWERYDB_HOME = "C:\srv\openbrewerydb"
openbrewerydb-pp-cli doctor
```

Under `$env:OPENBREWERYDB_HOME = "C:\srv\openbrewerydb"`, the four dirs resolve to `C:\srv\openbrewerydb\config`, `C:\srv\openbrewerydb\data`, `C:\srv\openbrewerydb\state`, and `C:\srv\openbrewerydb\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "openbrewerydb": {
      "command": "openbrewerydb-pp-mcp",
      "env": {
        "OPENBREWERYDB_HOME": "/srv/openbrewerydb"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `OPENBREWERYDB_DATA_DIR` overrides an explicit `--home` for that kind. Use `OPENBREWERYDB_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `OPENBREWERYDB_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `openbrewerydb-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `openbrewerydb-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `openbrewerydb-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `OPENBREWERYDB_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `OPENBREWERYDB_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### breweries

Breweries, cideries, brewpubs and bottleshops from Open Brewery DB

- **`openbrewerydb-pp-cli breweries get`** - Get one brewery by its Open Brewery DB id
- **`openbrewerydb-pp-cli breweries list`** - List breweries filtered by city, state, country, postal code, type, name, ids or distance from a point
- **`openbrewerydb-pp-cli breweries meta`** - Counts of breweries (total, by state, by country, by type) for the same filters as list
- **`openbrewerydb-pp-cli breweries random`** - Get random breweries (no filters; see the pick command for filtered random picks)
- **`openbrewerydb-pp-cli breweries search`** - Search breweries by name and other text; also serves autocomplete


### changes


- **`openbrewerydb-pp-cli changes`** - After a sync, lists breweries added, removed, closed, retyped or moved since the baseline you saved with changes --save-baseline.


### crawl


- **`openbrewerydb-pp-cli crawl`** - An ordered visit route of N open breweries from a starting point, with per-leg and total distance.


### gaps


- **`openbrewerydb-pp-cli gaps`** - After a sync, counts and lists breweries missing coordinates, phone or website, or with malformed US postal codes, grouped by state or country.


### hotspots


- **`openbrewerydb-pp-cli hotspots`** - After a sync, ranks geographic clusters of breweries on an equal-size grid, with count, centroid and top cities per cell.


### near


- **`openbrewerydb-pp-cli near`** - Breweries within a real radius of a point, nearest first, with distance on every row and closed or planned breweries hidden by default.


### pick


- **`openbrewerydb-pp-cli pick`** - Random breweries that match a city, state, type or country filter, open-only by default.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`openbrewerydb-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`openbrewerydb-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`openbrewerydb-pp-cli learnings list`** - Inspect taught rows
- **`openbrewerydb-pp-cli learnings forget <query>`** - Undo a teach
- **`openbrewerydb-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`openbrewerydb-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`openbrewerydb-pp-cli teach-pattern`** - Install a query/resource template up front
- **`openbrewerydb-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `OPENBREWERYDB_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `openbrewerydb-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
openbrewerydb-pp-cli breweries list

# JSON for scripting and agents
openbrewerydb-pp-cli breweries list --json
# Filter to specific fields
openbrewerydb-pp-cli breweries list --json --select id,name,brewery_type

# Dry run — show the request without sending
openbrewerydb-pp-cli breweries list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
openbrewerydb-pp-cli breweries list --agent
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

## Freshness

This CLI owns bounded freshness for registered store-backed read command paths. In `--data-source auto` mode, covered commands check the local SQLite store before serving results; stale or missing resources trigger a bounded refresh, and refresh failures fall back to the existing local data with a warning. `--data-source local` never refreshes, and `--data-source live` reads the API without mutating the local store.

Set `OPENBREWERYDB_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths:
- `openbrewerydb-pp-cli breweries`
- `openbrewerydb-pp-cli breweries get`
- `openbrewerydb-pp-cli breweries list`
- `openbrewerydb-pp-cli breweries search`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
openbrewerydb-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `openbrewerydb-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/openbrewerydb-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\openbrewerydb-pp-cli\config.toml` on Windows; `--home`, `OPENBREWERYDB_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `OPENBREWERYDB_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `OPENBREWERYDB_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **A filter value returns an HTML redirect or no results** — Use full state names (oregon, not OR), underscores for spaces (san_diego), and a valid --by-type such as micro or brewpub.
- **HTTP 429 or slow responses** — The API allows about 120 requests per minute; run sync once and use --data-source local for repeated queries.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**openbrewerydb-php-client**](https://github.com/JoeyMckenzie/openbrewerydb-php-client) — PHP (20 stars)
- [**openbrewerydb-python**](https://github.com/jrbourbeau/openbrewerydb-python) — Python (16 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
