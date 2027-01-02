# Opendatasoft CLI

**Query any Opendatasoft open-data portal with schema-aware ODSQL checks, dataset profiles, and multi-portal search.**

One keyless binary for the Explore API v2.1 that every Opendatasoft portal serves. Find datasets by keyword or by column (has-field), profile them before querying (shape), validate ODSQL with field-name suggestions (check), search many portals at once (across), and export results as CSV, JSON, GeoJSON, Parquet, XLSX and the other formats the portal offers.

## Install

The recommended path installs both the `opendatasoft-pp-cli` binary and the `pp-opendatasoft` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install opendatasoft
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install opendatasoft --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install opendatasoft --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install opendatasoft --agent claude-code
npx -y @mvanhorn/printing-press-library install opendatasoft --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/opendatasoft/cmd/opendatasoft-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/opendatasoft-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install opendatasoft --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-opendatasoft --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-opendatasoft --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install opendatasoft --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/opendatasoft-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/other/opendatasoft/cmd/opendatasoft-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "opendatasoft": {
      "command": "opendatasoft-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`opendatasoft-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `OPENDATASOFT_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `OPENDATASOFT_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export OPENDATASOFT_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
opendatasoft-pp-mcp --transport http
```

Set `OPENDATASOFT_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No API key is needed for public datasets. The default portal is public.opendatasoft.com; set OPENDATASOFT_BASE_URL to another portal's https://<domain>/api/explore/v2.1 to point every command at it.

## Quick Start

```bash
# Confirm the CLI is installed and see which portal it targets
opendatasoft-pp-cli doctor

# Search two portals at once
opendatasoft-pp-cli across --portals public.opendatasoft.com,opendata.paris.fr population --agent

# Learn the dataset's columns and value shapes
opendatasoft-pp-cli shape geonames-all-cities-with-a-population-1000 --agent

# Catch a misspelled field before running the query
opendatasoft-pp-cli check geonames-all-cities-with-a-population-1000 --where "popultion > 1000000" --agent

```

## Unique Features

### Schema-aware querying
- **`check`** — Validate an ODSQL where/select/group-by/order-by against the dataset schema and get real field-name suggestions before running it.

  _Agents stop burning turns guessing column names after an ODSQLError._

  ```bash
  opendatasoft-pp-cli check geonames-all-cities-with-a-population-1000 --where "popultion > 1000000" --agent
  ```
- **`shape`** — One shape report per dataset: record count, field types, null counts, min/max and top values.

  _Use it before writing queries to learn what each column actually contains._

  ```bash
  opendatasoft-pp-cli shape geonames-all-cities-with-a-population-1000 --agent
  ```
- **`near`** — Return records within a radius of a point, with the geo column detected from the schema.

  _Use it for location questions without knowing ODSQL geo syntax or the geo column name._

  ```bash
  opendatasoft-pp-cli near geonames-all-cities-with-a-population-1000 --lat 48.85 --lon 2.35 --radius 20km --agent
  ```

### Local catalog intelligence
- **`has-field`** — Find datasets with a column matching a name or label, optionally by field type: exhaustive over a synced catalog, or a bounded live scan without one.

  _Reach for it when the question is which dataset has a column called X._

  ```bash
  opendatasoft-pp-cli has-field population --type int --agent
  ```
- **`changed`** — List datasets modified within a time window; after a sync, each row also shows the record-count change since then.

  _Use it for a weekly check of what moved on a portal._

  ```bash
  opendatasoft-pp-cli changed --since 7d --agent
  ```

### Multi-portal reach
- **`across`** — Search several Opendatasoft portals at once and get one merged table with a portal column.

  _Use it when the right dataset might live on any of several city or national portals._

  ```bash
  opendatasoft-pp-cli across --portals public.opendatasoft.com,opendata.paris.fr velo --agent
  ```

## Recipes

### Profile a dataset's columns

```bash
opendatasoft-pp-cli shape geonames-all-cities-with-a-population-1000 --agent --select fields
```

Narrow the shape report to the per-field section (types, null rates, ranges, top values) an agent needs before querying.

### Datasets with a population column

```bash
opendatasoft-pp-cli has-field population --agent
```

List datasets that carry a matching column; exhaustive after 'sync', otherwise a bounded live scan of the catalog.

### Cities near Paris

```bash
opendatasoft-pp-cli near geonames-all-cities-with-a-population-1000 --lat 48.85 --lon 2.35 --radius 20km --agent
```

Detects the coordinates column and builds the geo filter.

### What changed this week

```bash
opendatasoft-pp-cli changed --since 7d --agent
```

Datasets modified in the last seven days.

### Export rows to CSV

```bash
opendatasoft-pp-cli catalog export-records geonames-all-cities-with-a-population-1000 --format csv --limit 100
```

Exports stream past the 10,000-row paging cap; pick csv, json, geojson, parquet, xlsx and other formats with --format.

## Usage

Run `opendatasoft-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `OPENDATASOFT_CONFIG_DIR`, `OPENDATASOFT_DATA_DIR`, `OPENDATASOFT_STATE_DIR`, or `OPENDATASOFT_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `OPENDATASOFT_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export OPENDATASOFT_HOME=/srv/opendatasoft
opendatasoft-pp-cli doctor
```

Under `OPENDATASOFT_HOME=/srv/opendatasoft`, the four dirs resolve to `/srv/opendatasoft/config`, `/srv/opendatasoft/data`, `/srv/opendatasoft/state`, and `/srv/opendatasoft/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:OPENDATASOFT_HOME = "C:\srv\opendatasoft"
opendatasoft-pp-cli doctor
```

Under `$env:OPENDATASOFT_HOME = "C:\srv\opendatasoft"`, the four dirs resolve to `C:\srv\opendatasoft\config`, `C:\srv\opendatasoft\data`, `C:\srv\opendatasoft\state`, and `C:\srv\opendatasoft\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "opendatasoft": {
      "command": "opendatasoft-pp-mcp",
      "env": {
        "OPENDATASOFT_HOME": "/srv/opendatasoft"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `OPENDATASOFT_DATA_DIR` overrides an explicit `--home` for that kind. Use `OPENDATASOFT_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `OPENDATASOFT_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `opendatasoft-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db` for the default portal; another portal set through `OPENDATASOFT_BASE_URL` gets its own `data-portal-<hash>.db`, so mirrors and sync state never mix) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `opendatasoft-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `opendatasoft-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `OPENDATASOFT_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `OPENDATASOFT_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### catalog

API to enumerate datasets

- **`opendatasoft-pp-cli catalog export-csv`** - Export a catalog in CSV (Comma Separated Values). Specific parameters are described here
- **`opendatasoft-pp-cli catalog export-datasets`** - Export a catalog in the desired format.
- **`opendatasoft-pp-cli catalog export-dcat`** - Export a catalog in RDF/XML described with DCAT (Data Catalog Vocabulary). Specific parameters are described here
- **`opendatasoft-pp-cli catalog export-records`** - Export a dataset in the desired format.
**Note:** The `group_by` parameter is only available on exports starting with the v2.1
- **`opendatasoft-pp-cli catalog export-records-csv`** - Export a dataset in CSV (Comma Separated Values). Specific parameters are described here
- **`opendatasoft-pp-cli catalog export-records-gpx`** - Export a dataset in GPX. Specific parameters are described here
- **`opendatasoft-pp-cli catalog export-records-parquet`** - Export a dataset in Parquet. Specific parameters are described here
- **`opendatasoft-pp-cli catalog get-dataset`** - Returns a list of available endpoints for the specified dataset, with metadata and endpoints.

The response includes the following links:
* the attachments endpoint
* the files endpoint
* the records endpoint
* the catalog endpoint.
- **`opendatasoft-pp-cli catalog get-dataset-attachments`** - Returns a list of all available attachments for a dataset.
- **`opendatasoft-pp-cli catalog get-datasets`** - Retrieve available datasets.
- **`opendatasoft-pp-cli catalog get-datasets-facets`** - Enumerate facet values for datasets and returns a list of values for each facet.
Can be used to implement guided navigation in large result sets.
- **`opendatasoft-pp-cli catalog get-record`** - Reads a single dataset record based on its identifier.
- **`opendatasoft-pp-cli catalog get-records`** - Perform a query on dataset records.
- **`opendatasoft-pp-cli catalog get-records-facets`** - Enumerates facet values for records and returns a list of values for each facet.
Can be used to implement guided navigation in large result sets.
- **`opendatasoft-pp-cli catalog list-dataset-export-formats`** - List available export formats
- **`opendatasoft-pp-cli catalog list-export-formats`** - List available export formats


### across


- **`opendatasoft-pp-cli across`** - Search several Opendatasoft portals at once and get one merged table with a portal column.


### changed


- **`opendatasoft-pp-cli changed`** - List datasets modified within a time window; after a sync, each row also shows the record-count change since then.


### check


- **`opendatasoft-pp-cli check`** - Validate an ODSQL where/select/group-by/order-by against the dataset schema and get real field-name suggestions before running it.


### has-field


- **`opendatasoft-pp-cli has-field`** - Find datasets with a column matching a name or label, optionally by field type: exhaustive over a synced catalog, or a bounded live scan without one.


### near


- **`opendatasoft-pp-cli near`** - Return records within a radius of a point, with the geo column detected from the schema.


### shape


- **`opendatasoft-pp-cli shape`** - One shape report per dataset: record count, field types, null counts, min/max and top values.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`opendatasoft-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`opendatasoft-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`opendatasoft-pp-cli learnings list`** - Inspect taught rows
- **`opendatasoft-pp-cli learnings forget <query>`** - Undo a teach
- **`opendatasoft-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`opendatasoft-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`opendatasoft-pp-cli teach-pattern`** - Install a query/resource template up front
- **`opendatasoft-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `OPENDATASOFT_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `opendatasoft-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
opendatasoft-pp-cli catalog get-datasets --limit 5

# JSON for scripting and agents
opendatasoft-pp-cli catalog get-datasets --limit 5 --json
# Ask the portal for specific fields (ODSQL select)
opendatasoft-pp-cli catalog get-datasets --limit 5 --json --select dataset_id

# Dry run — show the request without sending
opendatasoft-pp-cli catalog get-datasets --limit 5 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
opendatasoft-pp-cli catalog get-datasets --limit 5 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - on generic commands `--select` keeps a subset of output fields; on `catalog get-records`/`get-datasets`/`export-records` it is the ODSQL select clause sent to the portal
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
opendatasoft-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `opendatasoft-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/opendatasoft-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\opendatasoft-pp-cli\config.toml` on Windows; `--home`, `OPENDATASOFT_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `OPENDATASOFT_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `OPENDATASOFT_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `opendatasoft-pp-cli catalog get-datasets --where 'search("keyword")'` to find valid dataset IDs

### API-specific
- **ODSQLError: Unknown field** — Run opendatasoft-pp-cli check <dataset_id> --where "..." to get the real field names
- **offset + limit must be <= 10000** — Use the dataset export endpoint for more than 10,000 rows instead of paging records
- **Results come from the wrong portal** — export OPENDATASOFT_BASE_URL=https://<portal-domain>/api/explore/v2.1

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**mcp-data-bs**](https://github.com/DCC-BS/mcp-data-bs) — Python (3 stars)
- [**mcp-opendatasoft**](https://github.com/pipeworx-io/mcp-opendatasoft) — TypeScript
- [**mcp-opendatasoft-universal**](https://github.com/Hug0x0/mcp-opendatasoft-universal) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
