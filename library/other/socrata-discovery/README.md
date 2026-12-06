# Socrata Discovery CLI

**Find open data across every Socrata city, state and federal portal, grouped by portal, checked for freshness and ready to join.**

Search the cross-portal Socrata catalog with every filter, then go further: `portals` groups a topic by publisher, `columns` finds datasets that share join keys, `stale` and `overview` show which data is still maintained, and `lineage` resolves filtered views to their source. No key, read-only.

## Install

The recommended path installs both the `socrata-discovery-pp-cli` binary and the `pp-socrata-discovery` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install socrata-discovery
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install socrata-discovery --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install socrata-discovery --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install socrata-discovery --agent claude-code
npx -y @mvanhorn/printing-press-library install socrata-discovery --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/socrata-discovery/cmd/socrata-discovery-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/socrata-discovery-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install socrata-discovery --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-socrata-discovery --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-socrata-discovery --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install socrata-discovery --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/socrata-discovery-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/other/socrata-discovery/cmd/socrata-discovery-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "socrata-discovery": {
      "command": "socrata-discovery-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`socrata-discovery-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `SOCRATA_DISCOVERY_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `SOCRATA_DISCOVERY_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export SOCRATA_DISCOVERY_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
socrata-discovery-pp-mcp --transport http
```

Set `SOCRATA_DISCOVERY_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirm the CLI is installed; no key is needed
socrata-discovery-pp-cli doctor --dry-run

# Search every portal's catalog
socrata-discovery-pp-cli assets list --q "building permits" --only dataset --limit 5

# See which portals publish it
socrata-discovery-pp-cli portals "building permits" --only dataset

# Read one dataset's columns, owner and freshness
socrata-discovery-pp-cli assets get --ids ijzp-q8t2

# Summarize a portal
socrata-discovery-pp-cli overview data.cityofchicago.org

```

## Unique Features

### Cross-portal discovery
- **`portals`** — See which city, state and federal portals publish a topic, with a count, the most-viewed asset and the latest update for each portal.

  _Reach for this when the question is which cities or agencies publish something, not which single dataset is best._

  ```bash
  socrata-discovery-pp-cli portals "building permits" --only dataset --agent
  ```
- **`columns`** — Find datasets that contain every column you name, with the matching field names and types, grouped by portal.

  _Use it to find joinable or mappable datasets before writing SODA queries._

  ```bash
  socrata-discovery-pp-cli columns latitude longitude --domains data.cityofchicago.org --agent
  ```

### Portal health
- **`overview`** — One summary per portal: asset types, top categories and tags, most-viewed and most recently updated datasets, and the share of stale datasets.

  _Use it to size up or compare portals in one call instead of four._

  ```bash
  socrata-discovery-pp-cli overview data.cityofchicago.org data.ny.gov --agent
  ```
- **`stale`** — List datasets whose data has not been updated within a cutoff, ranked by how much they are still viewed.

  _Use it before trusting a dataset, or to find a portal's abandoned but still popular data._

  ```bash
  socrata-discovery-pp-cli stale --domain data.cityofchicago.org --older-than 365d --agent
  ```

### Schema work
- **`joinable`** — Check whether two or more known datasets share column names, and flag shared columns whose types differ.

  _Use it before joining datasets so the join key and type are known up front._

  ```bash
  socrata-discovery-pp-cli joinable ijzp-q8t2 x2n5-8w5q --agent
  ```
- **`lineage`** — Resolve a filtered view or chart to its parent dataset and list the views derived from a dataset.

  _Use it so SODA queries target the canonical dataset, not a filtered view._

  ```bash
  socrata-discovery-pp-cli lineage ijzp-q8t2 --agent
  ```

## Recipes

### Which cities publish eviction data

```bash
socrata-discovery-pp-cli portals eviction --only dataset --agent
```

Groups matching datasets by portal with the most-viewed one per portal.

### Compact search results

```bash
socrata-discovery-pp-cli assets list --q crime --domains data.cityofchicago.org --agent --select resource.id,resource.name,resource.data_updated_at
```

Narrows the large nested catalog payload to id, name and data freshness.

### Datasets with coordinates

```bash
socrata-discovery-pp-cli columns latitude longitude --domains data.cityofchicago.org --agent
```

Finds mappable datasets on one portal.

### Abandoned but popular

```bash
socrata-discovery-pp-cli stale --domain data.cityofchicago.org --older-than 730d --agent
```

Datasets untouched for two years, ranked by recent views.

## Usage

Run `socrata-discovery-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `SOCRATA_DISCOVERY_CONFIG_DIR`, `SOCRATA_DISCOVERY_DATA_DIR`, `SOCRATA_DISCOVERY_STATE_DIR`, or `SOCRATA_DISCOVERY_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `SOCRATA_DISCOVERY_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export SOCRATA_DISCOVERY_HOME=/srv/socrata-discovery
socrata-discovery-pp-cli doctor
```

Under `SOCRATA_DISCOVERY_HOME=/srv/socrata-discovery`, the four dirs resolve to `/srv/socrata-discovery/config`, `/srv/socrata-discovery/data`, `/srv/socrata-discovery/state`, and `/srv/socrata-discovery/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:SOCRATA_DISCOVERY_HOME = "C:\srv\socrata-discovery"
socrata-discovery-pp-cli doctor
```

Under `$env:SOCRATA_DISCOVERY_HOME = "C:\srv\socrata-discovery"`, the four dirs resolve to `C:\srv\socrata-discovery\config`, `C:\srv\socrata-discovery\data`, `C:\srv\socrata-discovery\state`, and `C:\srv\socrata-discovery\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "socrata-discovery": {
      "command": "socrata-discovery-pp-mcp",
      "env": {
        "SOCRATA_DISCOVERY_HOME": "/srv/socrata-discovery"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `SOCRATA_DISCOVERY_DATA_DIR` overrides an explicit `--home` for that kind. Use `SOCRATA_DISCOVERY_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `SOCRATA_DISCOVERY_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `socrata-discovery-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `socrata-discovery-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `socrata-discovery-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `SOCRATA_DISCOVERY_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `SOCRATA_DISCOVERY_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### assets

Search catalog assets (datasets, maps, charts, filtered views, files, stories) across every Socrata portal

- **`socrata-discovery-pp-cli assets get`** - Get full catalog metadata for one or more 4x4 asset ids: columns, owner, license, freshness, views and permalink
- **`socrata-discovery-pp-cli assets list`** - Search the cross-portal catalog with keyword and metadata filters

### autocomplete

Title completions for a partial query

- **`socrata-discovery-pp-cli autocomplete`** - Suggest asset titles that complete a partial query

### categories

Domain category counts across all portals or within chosen portals

- **`socrata-discovery-pp-cli categories`** - Count catalog assets per domain category, globally or for --domains

### facets

Facet counts for one portal: asset types, categories, tags and custom metadata

- **`socrata-discovery-pp-cli facets <domain>`** - Get facet counts (datatypes, categories, tags, custom metadata) for one portal domain

### tags

Domain tag counts across all portals or within chosen portals

- **`socrata-discovery-pp-cli tags`** - Count catalog assets per domain tag, globally or for --domains


### columns


- **`socrata-discovery-pp-cli columns`** - Find datasets that contain every column you name, with the matching field names and types, grouped by portal.


### joinable


- **`socrata-discovery-pp-cli joinable`** - Check whether two or more known datasets share column names, and flag shared columns whose types differ.


### lineage


- **`socrata-discovery-pp-cli lineage`** - Resolve a filtered view or chart to its parent dataset and list the views derived from a dataset.


### overview


- **`socrata-discovery-pp-cli overview`** - One summary per portal: asset types, top categories and tags, most-viewed and most recently updated datasets, and the share of stale datasets.


### portals


- **`socrata-discovery-pp-cli portals`** - See which city, state and federal portals publish a topic, with a count, the most-viewed asset and the latest update for each portal.


### stale


- **`socrata-discovery-pp-cli stale`** - List datasets whose data has not been updated within a cutoff, ranked by how much they are still viewed.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`socrata-discovery-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`socrata-discovery-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`socrata-discovery-pp-cli learnings list`** - Inspect taught rows
- **`socrata-discovery-pp-cli learnings forget <query>`** - Undo a teach
- **`socrata-discovery-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`socrata-discovery-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`socrata-discovery-pp-cli teach-pattern`** - Install a query/resource template up front
- **`socrata-discovery-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `SOCRATA_DISCOVERY_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `socrata-discovery-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
socrata-discovery-pp-cli assets list

# JSON for scripting and agents
socrata-discovery-pp-cli assets list --json
# Filter to specific fields by name
socrata-discovery-pp-cli assets list --json --select <field>[,<field>...]

# Dry run — show the request without sending
socrata-discovery-pp-cli assets list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
socrata-discovery-pp-cli assets list --agent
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
socrata-discovery-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `socrata-discovery-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/socrata-discovery-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\socrata-discovery-pp-cli\config.toml` on Windows; `--home`, `SOCRATA_DISCOVERY_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `SOCRATA_DISCOVERY_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `SOCRATA_DISCOVERY_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Sum of offset and limit cannot exceed 10000** — Lower --offset, or use --all on assets list, which switches to scroll_id deep paging
- **No results for a European portal** — Set SOCRATA_DISCOVERY_BASE_URL=https://api.eu.socrata.com/api/catalog
- **--categories or --tags returns nothing** — Add --search-context <portal domain>; custom categories and tags are scoped to a portal

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**sodapy**](https://github.com/afeld/sodapy) — Python
- [**RSocrata**](https://github.com/Chicago/RSocrata) — R

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
