# CDC Open Data CLI

**Find, inspect, and query any data.cdc.gov dataset from the terminal, with ready answers for overdose, NNDSS, PLACES, and COVID data.**

Search the CDC catalog, read a dataset's columns, and run SoQL queries without hunting for 4x4 IDs in a browser. Curated commands like overdose, nndss, places, and covid answer the common questions directly, and values shows the real values in any column before you filter.

## Install

The recommended path installs both the `cdc-data-pp-cli` binary and the `pp-cdc-data` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install cdc-data
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install cdc-data --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install cdc-data --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install cdc-data --agent claude-code
npx -y @mvanhorn/printing-press-library install cdc-data --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/cdc-data/cmd/cdc-data-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/cdc-data-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install cdc-data --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-cdc-data --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-cdc-data --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install cdc-data --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/cdc-data-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/cdc-data/cmd/cdc-data-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "cdc-data": {
      "command": "cdc-data-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`cdc-data-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `CDC_DATA_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `CDC_DATA_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export CDC_DATA_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
cdc-data-pp-mcp --transport http
```

Set `CDC_DATA_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No key is needed. data.cdc.gov is public and read-only. Socrata throttles unauthenticated clients that send many requests quickly; space out bulk queries.

## Quick Start

```bash
# Confirm the CLI is installed (no network call)
cdc-data-pp-cli doctor --dry-run

# Find datasets by topic
cdc-data-pp-cli datasets --query overdose --limit 5

# Read a dataset's description and columns
cdc-data-pp-cli views xkb8-kh2a

# Query rows with SoQL
cdc-data-pp-cli rows xkb8-kh2a --where "state='WA'" --order "year DESC" --limit 10

# Get the overdose trend for one state
cdc-data-pp-cli overdose --state WA

```

## Unique Features

### Curated CDC answers
- **`overdose`** — See a state's 12-month-ending drug overdose death trend with year-over-year change, or rank every state by change for the latest month.

  _Reach for this when asked whether overdose deaths are rising or falling in a state, instead of hand-writing SoQL against xkb8-kh2a._

  ```bash
  cdc-data-pp-cli overdose --state OH --months 12 --agent
  ```
- **`nndss`** — Read the latest NNDSS weekly notifiable disease counts with labeled columns, flags for diseases whose current week is above the 52-week max, and year-to-date change.

  _Use it for 'is measles up this week' style surveillance questions._

  ```bash
  cdc-data-pp-cli nndss --disease measles --agent
  ```
- **`places`** — Get one county's PLACES health measures as a single card, with its rank among counties in the same state.

  _Use for county obesity, diabetes, smoking, and similar prevalence questions._

  ```bash
  cdc-data-pp-cli places --county King --state WA --category 'Health Outcomes'
  ```
- **`covid`** — Weekly COVID-19 deaths and percent of expected deaths for a state, with the change over the prior four weeks when no week is suppressed.

  _Use for recent COVID mortality questions by state._

  ```bash
  cdc-data-pp-cli covid --state Washington --weeks 12
  ```

### Dataset discovery
- **`values`** — See the real values and ranges in the columns you choose (the first 5 by default) of any CDC dataset before writing a filter.

  _Run this before a rows query on an unfamiliar dataset so the --where clause uses values that exist._

  ```bash
  cdc-data-pp-cli values xkb8-kh2a --top 5
  ```
- **`fresh`** — List CDC datasets whose data changed recently, separated from metadata-only edits.

  _Use it to answer 'what did CDC update this week' or to trigger pipeline refreshes._

  ```bash
  cdc-data-pp-cli fresh --since 7d --data-only
  ```
- **`datasets with-column`** — Find every synced CDC dataset that has a given column, such as county_fips or mmwr_week (run sync first; it reads the local catalog).

  _Use it when you need datasets that can be joined on a shared field; run 'cdc-data-pp-cli sync' first._

  ```bash
  cdc-data-pp-cli datasets with-column mmwr_week
  ```

## Recipes

### Rank states by overdose change

```bash
cdc-data-pp-cli overdose --agent
```

Without --state, ranks every state by year-over-year change for the latest 12-month-ending period.

### Narrow catalog results for an agent

```bash
cdc-data-pp-cli datasets --query vaccination --limit 10 --agent --select resource.id,resource.name,resource.data_updated_at
```

Catalog results are deeply nested; --select keeps only the ID, name, and update time.

### Aggregate rows with SoQL

```bash
cdc-data-pp-cli rows xkb8-kh2a --soql-select "state, count(*)" --group state --order state --limit 60
```

Counts rows per state using SoQL group-by.

### See what changed this week

```bash
cdc-data-pp-cli fresh --since 7d --data-only
```

Lists datasets whose data, not just metadata, was updated in the last week.

## Usage

Run `cdc-data-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CDC_DATA_CONFIG_DIR`, `CDC_DATA_DATA_DIR`, `CDC_DATA_STATE_DIR`, or `CDC_DATA_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CDC_DATA_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CDC_DATA_HOME=/srv/cdc-data
cdc-data-pp-cli doctor
```

Under `CDC_DATA_HOME=/srv/cdc-data`, the four dirs resolve to `/srv/cdc-data/config`, `/srv/cdc-data/data`, `/srv/cdc-data/state`, and `/srv/cdc-data/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CDC_DATA_HOME = "C:\srv\cdc-data"
cdc-data-pp-cli doctor
```

Under `$env:CDC_DATA_HOME = "C:\srv\cdc-data"`, the four dirs resolve to `C:\srv\cdc-data\config`, `C:\srv\cdc-data\data`, `C:\srv\cdc-data\state`, and `C:\srv\cdc-data\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "cdc-data": {
      "command": "cdc-data-pp-mcp",
      "env": {
        "CDC_DATA_HOME": "/srv/cdc-data"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `CDC_DATA_DATA_DIR` overrides an explicit `--home` for that kind. Use `CDC_DATA_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CDC_DATA_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `cdc-data-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `cdc-data-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `cdc-data-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `CDC_DATA_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `CDC_DATA_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### categories

Dataset categories on data.cdc.gov

- **`cdc-data-pp-cli categories`** - List dataset categories on data.cdc.gov with dataset counts

### datasets

Search the data.cdc.gov dataset catalog (Socrata Discovery API)

- **`cdc-data-pp-cli datasets`** - Search or list CDC datasets in the catalog

### rows

Query dataset rows with SoQL (SODA 2 resource API)

- **`cdc-data-pp-cli rows <id>`** - Query rows of a dataset with SoQL clauses

### tags

Dataset tags on data.cdc.gov

- **`cdc-data-pp-cli tags`** - List dataset tags on data.cdc.gov with dataset counts

### views

Dataset metadata and column schema

- **`cdc-data-pp-cli views <id>`** - Show a dataset's metadata (name, description, category, update time) and columns


### covid


- **`cdc-data-pp-cli covid`** - Weekly COVID-19 deaths and percent of expected deaths for a state, with the change over the prior four weeks when no week is suppressed.


### datasets


- **`cdc-data-pp-cli datasets with-column`** - Find every synced CDC dataset that has a given column, such as county_fips or mmwr_week (run sync first; it reads the local catalog).


### fresh


- **`cdc-data-pp-cli fresh`** - List CDC datasets whose data changed recently, separated from metadata-only edits.


### nndss


- **`cdc-data-pp-cli nndss`** - Read the latest NNDSS weekly notifiable disease counts with labeled columns, flags for diseases whose current week is above the 52-week max, and year-to-date change.


### overdose


- **`cdc-data-pp-cli overdose`** - See a state's 12-month-ending drug overdose death trend with year-over-year change, or rank every state by change for the latest month.


### places


- **`cdc-data-pp-cli places`** - Get one county's PLACES health measures as a single card, with its rank among counties in the same state.


### values


- **`cdc-data-pp-cli values`** - See the real values and ranges in the columns you choose (the first 5 by default) of any CDC dataset before writing a filter.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`cdc-data-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`cdc-data-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`cdc-data-pp-cli learnings list`** - Inspect taught rows
- **`cdc-data-pp-cli learnings forget <query>`** - Undo a teach
- **`cdc-data-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`cdc-data-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`cdc-data-pp-cli teach-pattern`** - Install a query/resource template up front
- **`cdc-data-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `CDC_DATA_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `cdc-data-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
cdc-data-pp-cli categories

# JSON for scripting and agents
cdc-data-pp-cli categories --json
# Filter to specific fields by name
cdc-data-pp-cli categories --json --select <field>[,<field>...]

# Dry run — show the request without sending
cdc-data-pp-cli categories --dry-run

# Agent mode — JSON + compact + no prompts in one flag
cdc-data-pp-cli categories --agent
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
cdc-data-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `cdc-data-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/cdc-data-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\cdc-data-pp-cli\config.toml` on Windows; `--home`, `CDC_DATA_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CDC_DATA_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CDC_DATA_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `cdc-data-pp-cli datasets --query <topic>` to find dataset IDs, then `cdc-data-pp-cli views <id>` to check them

### API-specific
- **HTTP 400 query.compiler.malformed** — List field names with the views command, then quote text values in the rows filter, e.g. cdc-data-pp-cli rows xkb8-kh2a --where "state='WA'"
- **HTTP 429 or throttling errors** — Wait a minute and rerun; reduce --limit or add pauses between bulk queries
- **Empty result for a state filter** — Run 'cdc-data-pp-cli values <id> --column state' to see whether the dataset uses codes (WA) or names (Washington)

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**sodapy**](https://github.com/xmunoz/sodapy) — Python
- [**RSocrata**](https://github.com/Chicago/RSocrata) — R
- [**soda-js**](https://github.com/socrata/soda-js) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
