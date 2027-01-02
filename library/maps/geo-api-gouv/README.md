# API Géo CLI

**Every API Géo lookup for French communes, EPCI, départements and régions, plus exact name resolution, postal code checks and offline territory rankings.**

Query geo.api.gouv.fr from the terminal with JSON or GeoJSON output, no key required. resolve fixes the fuzzy name search, postcode-check validates address pairs, and a local mirror powers rank, rollup, near and audit-codes.

Learn more at [API Géo](https://geo.api.gouv.fr).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `geo-api-gouv-pp-cli` binary and the `pp-geo-api-gouv` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install geo-api-gouv
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install geo-api-gouv --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install geo-api-gouv --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install geo-api-gouv --agent claude-code
npx -y @mvanhorn/printing-press-library install geo-api-gouv --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/cmd/geo-api-gouv-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/geo-api-gouv-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install geo-api-gouv --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-geo-api-gouv --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-geo-api-gouv --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install geo-api-gouv --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/geo-api-gouv-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/maps/geo-api-gouv/cmd/geo-api-gouv-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "geo-api-gouv": {
      "command": "geo-api-gouv-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`geo-api-gouv-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `GEO_API_GOUV_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `GEO_API_GOUV_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export GEO_API_GOUV_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
geo-api-gouv-pp-mcp --transport http
```

Set `GEO_API_GOUV_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirm the CLI is installed; no key is needed
geo-api-gouv-pp-cli doctor --dry-run

# Get the INSEE code and hierarchy for a name
geo-api-gouv-pp-cli resolve Paris --agent

# Communes behind a postal code
geo-api-gouv-pp-cli communes list --code-postal 69003 --agent

# Mirror the reference data locally for offline commands
geo-api-gouv-pp-cli sync --resources communes,departements,regions,epcis,communes-associees-deleguees

# Rank communes offline
geo-api-gouv-pp-cli rank --dept 35 --by population --limit 10 --agent

```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Agent-safe lookups
- **`resolve`** — Turn a free-text French commune name into its INSEE code, postal codes and EPCI/département/région, with an explicit flag when the name is ambiguous.

  _Reach for this before any other call when you only have a place name; it tells you when you need to ask which one._

  ```bash
  geo-api-gouv-pp-cli resolve "Saint-Denis" --agent
  ```
- **`postcode-check`** — Check whether a postal code and city name belong together, with candidate communes when they do not.

  _Use it to validate addresses before shipping or geocoding them._

  ```bash
  geo-api-gouv-pp-cli postcode-check 42000 "St Etienne" --agent
  ```

### Offline territory analytics
- **`rank`** — List the communes of a département, région or EPCI ordered by population, density or surface.

  _Use it for 'biggest/densest communes in X' questions without downloading and sorting yourself._

  ```bash
  geo-api-gouv-pp-cli rank --dept 69 --by density --limit 10 --agent
  ```
- **`audit-codes`** — Classify a list of INSEE codes as current, merged into a commune nouvelle, or unknown; with --dept, also list current communes missing from the list.

  _Run it before joining an older INSEE-keyed dataset so merged communes do not silently drop out._

  ```bash
  geo-api-gouv-pp-cli audit-codes 01120 75056 --agent
  ```
- **`near`** — Find communes within a radius of a point, or the nearest ones, filtered by population.

  _Use it for service-area and catchment questions around a site._

  ```bash
  geo-api-gouv-pp-cli near --lat 48.11 --lon -1.68 --radius 20 --min-pop 5000 --agent
  ```
- **`rollup`** — Totals for a département, région or EPCI: commune count, population, surface, density, median commune size, largest and smallest commune.

  _Use it for one-shot territory summaries instead of summing many API rows._

  ```bash
  geo-api-gouv-pp-cli rollup --dept 35 --agent
  ```

## Recipes

### Disambiguate a commune name

```bash
geo-api-gouv-pp-cli resolve "Saint-Denis" --agent
```

Returns every commune named Saint-Denis, most populous first, with ambiguous=true so the agent can ask which one.

### Narrow a large payload

```bash
geo-api-gouv-pp-cli departements communes get 35 --agent --select nom,code,population
```

Keep only the fields you need from a 300+ row département listing.

### Densest communes in Rhône

```bash
geo-api-gouv-pp-cli rank --dept 69 --by density --limit 10 --agent
```

Offline ranking from the synced mirror.

### Validate an address pair

```bash
geo-api-gouv-pp-cli postcode-check 69003 Lyon --agent
```

Returns ok or mismatch with the communes that postal code really serves.

## Usage

Run `geo-api-gouv-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `GEO_API_GOUV_CONFIG_DIR`, `GEO_API_GOUV_DATA_DIR`, `GEO_API_GOUV_STATE_DIR`, or `GEO_API_GOUV_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `GEO_API_GOUV_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export GEO_API_GOUV_HOME=/srv/geo-api-gouv
geo-api-gouv-pp-cli doctor
```

Under `GEO_API_GOUV_HOME=/srv/geo-api-gouv`, the four dirs resolve to `/srv/geo-api-gouv/config`, `/srv/geo-api-gouv/data`, `/srv/geo-api-gouv/state`, and `/srv/geo-api-gouv/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:GEO_API_GOUV_HOME = "C:\srv\geo-api-gouv"
geo-api-gouv-pp-cli doctor
```

Under `$env:GEO_API_GOUV_HOME = "C:\srv\geo-api-gouv"`, the four dirs resolve to `C:\srv\geo-api-gouv\config`, `C:\srv\geo-api-gouv\data`, `C:\srv\geo-api-gouv\state`, and `C:\srv\geo-api-gouv\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "geo-api-gouv": {
      "command": "geo-api-gouv-pp-mcp",
      "env": {
        "GEO_API_GOUV_HOME": "/srv/geo-api-gouv"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `GEO_API_GOUV_DATA_DIR` overrides an explicit `--home` for that kind. Use `GEO_API_GOUV_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `GEO_API_GOUV_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `geo-api-gouv-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `geo-api-gouv-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `geo-api-gouv-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `GEO_API_GOUV_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `GEO_API_GOUV_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### communes

Manage communes

- **`geo-api-gouv-pp-cli communes get`** - Récupérer les informations concernant une commune
- **`geo-api-gouv-pp-cli communes list`** - Recherche des communes

### communes-associees-deleguees

Manage communes associees deleguees

- **`geo-api-gouv-pp-cli communes-associees-deleguees get`** - Récupérer les informations concernant une commune associée ou déléguée
- **`geo-api-gouv-pp-cli communes-associees-deleguees list`** - Recherche des communes associées et/ou déléguées

### departements

Manage departements

- **`geo-api-gouv-pp-cli departements get`** - Récupérer les informations concernant un département
- **`geo-api-gouv-pp-cli departements list`** - Recherche des départements

### epcis

Manage epcis

- **`geo-api-gouv-pp-cli epcis get`** - Récupérer les informations concernant un EPCI
- **`geo-api-gouv-pp-cli epcis list`** - Recherche des EPCI

### regions

Manage regions

- **`geo-api-gouv-pp-cli regions get`** - Récupérer les informations concernant une région
- **`geo-api-gouv-pp-cli regions list`** - Recherche des régions


### audit-codes


- **`geo-api-gouv-pp-cli audit-codes`** - Classify a list of INSEE codes as current, merged into a commune nouvelle, or unknown; with --dept, also list current communes missing from the list.


### near


- **`geo-api-gouv-pp-cli near`** - Find communes within a radius of a point, or the nearest ones, filtered by population.


### postcode-check


- **`geo-api-gouv-pp-cli postcode-check`** - Check whether a postal code and city name belong together, with candidate communes when they do not.


### rank


- **`geo-api-gouv-pp-cli rank`** - List the communes of a département, région or EPCI ordered by population, density or surface.


### resolve


- **`geo-api-gouv-pp-cli resolve`** - Turn a free-text French commune name into its INSEE code, postal codes and EPCI/département/région, with an explicit flag when the name is ambiguous.


### rollup


- **`geo-api-gouv-pp-cli rollup`** - Totals for a département, région or EPCI: commune count, population, surface, density, median commune size, largest and smallest commune.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`geo-api-gouv-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`geo-api-gouv-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`geo-api-gouv-pp-cli learnings list`** - Inspect taught rows
- **`geo-api-gouv-pp-cli learnings forget <query>`** - Undo a teach
- **`geo-api-gouv-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`geo-api-gouv-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`geo-api-gouv-pp-cli teach-pattern`** - Install a query/resource template up front
- **`geo-api-gouv-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `GEO_API_GOUV_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `geo-api-gouv-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
geo-api-gouv-pp-cli communes list

# JSON for scripting and agents
geo-api-gouv-pp-cli communes list --json
# Filter to specific fields
geo-api-gouv-pp-cli communes list --json --select nom,code,population

# Dry run — show the request without sending
geo-api-gouv-pp-cli communes list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
geo-api-gouv-pp-cli communes list --agent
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

Set `GEO_API_GOUV_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths:
- `geo-api-gouv-pp-cli communes`
- `geo-api-gouv-pp-cli communes get`
- `geo-api-gouv-pp-cli communes list`
- `geo-api-gouv-pp-cli communes-associees-deleguees`
- `geo-api-gouv-pp-cli communes-associees-deleguees get`
- `geo-api-gouv-pp-cli communes-associees-deleguees list`
- `geo-api-gouv-pp-cli departements`
- `geo-api-gouv-pp-cli departements get`
- `geo-api-gouv-pp-cli departements list`
- `geo-api-gouv-pp-cli epcis`
- `geo-api-gouv-pp-cli epcis get`
- `geo-api-gouv-pp-cli epcis list`
- `geo-api-gouv-pp-cli regions`
- `geo-api-gouv-pp-cli regions get`
- `geo-api-gouv-pp-cli regions list`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
geo-api-gouv-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `geo-api-gouv-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/geo-api-gouv-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\geo-api-gouv-pp-cli\config.toml` on Windows; `--home`, `GEO_API_GOUV_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `GEO_API_GOUV_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `GEO_API_GOUV_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Searching Paris returns Parisot first** — Run 'geo-api-gouv-pp-cli resolve Paris', or 'geo-api-gouv-pp-cli communes list --nom Paris --boost population'
- **rank, rollup, near or audit-codes print a sync hint and no rows** — Run 'geo-api-gouv-pp-cli sync --resources communes,departements,regions,epcis,communes-associees-deleguees' first
- **An old INSEE code returns 404** — Run 'geo-api-gouv-pp-cli audit-codes <code>' to find the commune it merged into
