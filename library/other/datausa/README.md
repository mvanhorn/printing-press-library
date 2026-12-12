# Data USA CLI

**US population, income, housing and jobs data by place and year, with place-name resolution and cross-cube comparisons the raw API lacks.**

Data USA serves Census ACS, PUMS, BLS and education data through a Tesseract OLAP API with opaque cube names and geo IDs. This CLI resolves place names, picks the right cube, and returns compact rows: place profile, place compare, place trend and rank answer common questions in one call, and every raw Tesseract parameter is still a flag on the data command.

## Install

The recommended path installs both the `datausa-pp-cli` binary and the `pp-datausa` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install datausa
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install datausa --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install datausa --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install datausa --agent claude-code
npx -y @mvanhorn/printing-press-library install datausa --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/datausa/cmd/datausa-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/datausa-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install datausa --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-datausa --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-datausa --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install datausa --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/datausa-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/other/datausa/cmd/datausa-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "datausa": {
      "command": "datausa-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`datausa-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `DATAUSA_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `DATAUSA_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export DATAUSA_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
datausa-pp-mcp --transport http
```

Set `DATAUSA_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or key. The API is public and read-only.

## Quick Start

```bash
# Check the CLI is wired up without touching the network
datausa-pp-cli doctor --dry-run

# Resolve a place name to Data USA geo IDs
datausa-pp-cli place find Seattle

# Headline facts for one place
datausa-pp-cli place profile "Seattle, WA"

# Compare places side by side
datausa-pp-cli place compare Seattle Portland Denver

# Run a raw Tesseract query
datausa-pp-cli data --cube acs_yg_total_population_5 --drilldowns State --measures Population --time Year.latest

```

## Unique Features

### Answers in one call
- **`place find`** — Turn a place name like Seattle into Data USA geo IDs across Place, County, MSA, State, Congressional District and Nation levels in one call.

  _Reach for this first whenever a question names a city, county or state; every other query needs the geo ID._

  ```bash
  datausa-pp-cli place find Seattle --agent
  ```
- **`place profile`** — Headline facts for one place: population, median household income, median property value and wage Gini, latest year.

  _One call answers 'tell me about this place' without knowing any cube names._

  ```bash
  datausa-pp-cli place profile "Seattle, WA" --agent
  ```
- **`place compare`** — Side-by-side table of headline measures for two or more places.

  _Use for any 'how does X compare to Y' question about US places._

  ```bash
  datausa-pp-cli place compare Seattle Portland Denver --agent
  ```
- **`place trend`** — One place's measure over the last N years with year-over-year change and CAGR.

  _Use when a question asks whether something is rising or falling._

  ```bash
  datausa-pp-cli place trend Spokane --measure population --years 10 --agent
  ```

### Screening and discovery
- **`rank`** — Rank the counties or places inside a state by a headline measure, optionally keeping only rows above a threshold on a second measure.

  _Use for 'largest/richest/most expensive counties in a state' screens._

  ```bash
  datausa-pp-cli rank --measure population --level county --within Texas --top 10 --agent
  ```
- **`measure find`** — Find every cube that carries a measure, and which geography levels and dataset it covers.

  _Use before writing a custom data query so you pick a cube that actually has the measure at your level._

  ```bash
  datausa-pp-cli measure find "property value" --level County --agent
  ```

## Recipes

### Median income for three cities

```bash
datausa-pp-cli place compare Seattle Austin Denver --agent --select places.name,places.values.median_household_income
```

Compare one headline measure across cities and keep only the fields you need.

### Largest counties in Texas

```bash
datausa-pp-cli rank --measure population --level county --within Texas --top 10 --agent
```

Rank the counties inside a state by population, latest ACS year.

### Population trend

```bash
datausa-pp-cli place trend "Boise City, ID" --measure population --years 10 --agent
```

Ten years of population with year-over-year change and CAGR.

### Find the right cube

```bash
datausa-pp-cli measure find "property value" --level County --agent
```

List cubes carrying a measure at a geography level before writing a custom query.

### Raw state population export

```bash
datausa-pp-cli data --cube acs_yg_total_population_5 --drilldowns State --measures Population --time Year.latest --csv
```

Any Tesseract query as CSV.

## Usage

Run `datausa-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `DATAUSA_CONFIG_DIR`, `DATAUSA_DATA_DIR`, `DATAUSA_STATE_DIR`, or `DATAUSA_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `DATAUSA_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export DATAUSA_HOME=/srv/datausa
datausa-pp-cli doctor
```

Under `DATAUSA_HOME=/srv/datausa`, the four dirs resolve to `/srv/datausa/config`, `/srv/datausa/data`, `/srv/datausa/state`, and `/srv/datausa/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:DATAUSA_HOME = "C:\srv\datausa"
datausa-pp-cli doctor
```

Under `$env:DATAUSA_HOME = "C:\srv\datausa"`, the four dirs resolve to `C:\srv\datausa\config`, `C:\srv\datausa\data`, `C:\srv\datausa\state`, and `C:\srv\datausa\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "datausa": {
      "command": "datausa-pp-mcp",
      "env": {
        "DATAUSA_HOME": "/srv/datausa"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `DATAUSA_DATA_DIR` overrides an explicit `--home` for that kind. Use `DATAUSA_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `DATAUSA_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `datausa-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `datausa-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `datausa-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `DATAUSA_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `DATAUSA_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### cubes

Manage cubes

- **`datausa-pp-cli cubes get`** - Show one cube's measures, dimensions, hierarchies and levels.
- **`datausa-pp-cli cubes list`** - List every data cube with its measures, dimensions, levels and source annotations.

### data

Manage data

- **`datausa-pp-cli data`** - Aggregate measures from a cube sliced by drilldown levels, with member include/exclude cuts, time restrictions, top-N, sorting, growth, ranking and measure filters.

### members

Manage members

- **`datausa-pp-cli members`** - List or search the members (IDs and captions) of one level in a cube, e.g. every State or Places matching 'Seattle'.

### server

Manage server

- **`datausa-pp-cli server`** - Report Tesseract server module, version and health.


### measure


- **`datausa-pp-cli measure find`** - Find every cube that carries a measure, and which geography levels and dataset it covers.


### place


- **`datausa-pp-cli place find`** - Turn a place name like Seattle into Data USA geo IDs across Place, County, MSA, State, Congressional District and Nation levels in one call.

- **`datausa-pp-cli place profile`** - Headline facts for one place: population, median household income, median property value and wage Gini, latest year.

- **`datausa-pp-cli place compare`** - Side-by-side table of headline measures for two or more places.

- **`datausa-pp-cli place trend`** - One place's measure over the last N years with year-over-year change and CAGR.


### rank


- **`datausa-pp-cli rank`** - Rank the counties or places inside a state by a headline measure, optionally keeping only rows above a threshold on a second measure.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`datausa-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`datausa-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`datausa-pp-cli learnings list`** - Inspect taught rows
- **`datausa-pp-cli learnings forget <query>`** - Undo a teach
- **`datausa-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`datausa-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`datausa-pp-cli teach-pattern`** - Install a query/resource template up front
- **`datausa-pp-cli teach-lookup`** - Add an entity mapping (e.g. a state abbreviation or city alias) for pattern substitution

Pass `--no-learn` or set `DATAUSA_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `datausa-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
datausa-pp-cli cubes list

# JSON for scripting and agents
datausa-pp-cli cubes list --json
# Filter to specific fields
datausa-pp-cli cubes list --json --select annotations,cubes,default_locale

# Dry run — show the request without sending
datausa-pp-cli cubes list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
datausa-pp-cli cubes list --agent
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
datausa-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `datausa-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/datausa-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\datausa-pp-cli\config.toml` on Windows; `--home`, `DATAUSA_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `DATAUSA_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `DATAUSA_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `datausa-pp-cli place find <name>` or `datausa-pp-cli cubes list` to see valid IDs

### API-specific
- **A data query returns an empty data array** — Run measure find <measure> --level <Level> to confirm the cube has that level; 1-year ACS cubes skip small places, use the _5 cube
- **'Household Income' looks far too large** — In acs_yg_household_income_5 it is a household count; use place profile or the acs_ygr_median_household_income_race_5 cube for median income
- **A place name matches several places** — Pass the full caption, e.g. "Portland, OR", or the geo ID from place find

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**DataUSA/datausa-api**](https://github.com/DataUSA/datausa-api) — Python (230 stars)
- [**DataUSA/datausa-tutorials**](https://github.com/DataUSA/datausa-tutorials) — CSS (10 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
