# WHO Global Health Observatory CLI

**WHO health statistics from the terminal: rank countries, compare them over time, and benchmark against regional and global figures in one command.**

The GHO API is raw OData keyed by opaque indicator and dimension codes. who-gho-pp-cli adds friendly country, year and sex filters, offline indicator search, and answer-shaped commands like rank, compare, country, benchmark, movers and sex-gap.

## Install

The recommended path installs both the `who-gho-pp-cli` binary and the `pp-who-gho` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install who-gho
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install who-gho --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install who-gho --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install who-gho --agent claude-code
npx -y @mvanhorn/printing-press-library install who-gho --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/who-gho/cmd/who-gho-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/who-gho-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install who-gho --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-who-gho --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-who-gho --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install who-gho --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/who-gho-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/who-gho/cmd/who-gho-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "who-gho": {
      "command": "who-gho-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`who-gho-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `WHO_GHO_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `WHO_GHO_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export WHO_GHO_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
who-gho-pp-mcp --transport http
```

Set `WHO_GHO_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the CLI is wired up; no key is needed
who-gho-pp-cli doctor --dry-run

# Cache the indicator catalog locally for offline search
who-gho-pp-cli sync --resources indicators

# Find indicator codes by keyword
who-gho-pp-cli search "life expectancy"

# Pull life expectancy rows for one country
who-gho-pp-cli facts WHOSIS_000001 --country USA --from 2015

# Rank European countries by their latest value
who-gho-pp-cli rank WHOSIS_000001 --region EUR --top 10

```

## Unique Features

### Answers, not rows
- **`rank`** — Rank every country by its most recent value on an indicator, optionally within one WHO region.

  _Reach for this when asked where a country stands or which countries lead or trail on a health measure._

  ```bash
  who-gho-pp-cli rank WHOSIS_000001 --region EUR --bottom 10 --agent
  ```
- **`compare`** — Put several countries side by side on one indicator across a year range, with the change over the window.

  _Use it for named-country comparisons over time instead of filtering raw rows._

  ```bash
  who-gho-pp-cli compare WHOSIS_000001 --country USA,GBR,JPN --from 2010 --to 2021 --agent
  ```
- **`country`** — See one country's latest value, year and uncertainty interval across several indicators at once.

  _Use it for a quick country health snapshot across measures._

  ```bash
  who-gho-pp-cli country KEN --indicators WHOSIS_000001,MDG_0000000007 --agent
  ```
- **`benchmark`** — Compare a country's latest value with its WHO region, the global figure and every World Bank income group for the same year.

  _Use it to say whether a country is above or below its peers._

  ```bash
  who-gho-pp-cli benchmark WHOSIS_000001 --country BRA --agent
  ```
- **`sex-gap`** — Rank countries by the gap between male and female values on an indicator at their latest shared year.

  _Use it for sex-disparity questions on any sex-disaggregated indicator._

  ```bash
  who-gho-pp-cli sex-gap WHOSIS_000001 --region AFR --top 15 --agent
  ```
- **`movers`** — Find the countries that changed the most on an indicator between two years.

  _Use it for 'who improved most' or 'who got worse' questions._

  ```bash
  who-gho-pp-cli movers WHOSIS_000001 --from 2010 --to 2021 --top 10 --agent
  ```

### Know the data first
- **`describe`** — See which countries, years, sex/age dimensions and uncertainty bounds an indicator actually has before you filter it.

  _Run it first on an unfamiliar indicator so later filters do not silently return nothing._

  ```bash
  who-gho-pp-cli describe WHOSIS_000001 --country IND --agent
  ```

## Recipes

### Rank a WHO region

```bash
who-gho-pp-cli rank WHOSIS_000001 --region AFR --bottom 5
```

Lowest life expectancy in the African Region at each country's latest year.

### Narrow raw rows for an agent

```bash
who-gho-pp-cli facts WHOSIS_000001 --country JPN --sex both --agent --select spatial,year,numeric_value
```

Keep only country, year and value from the fact rows.

### Country snapshot

```bash
who-gho-pp-cli country NGA --indicators WHOSIS_000001,MDG_0000000007,MDG_0000000026
```

Latest life expectancy, under-five mortality and maternal mortality for Nigeria.

### Who improved most

```bash
who-gho-pp-cli movers MDG_0000000007 --from 2000 --to 2020 --top 10
```

Countries with the largest change in under-five mortality.

## Usage

Run `who-gho-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `WHO_GHO_CONFIG_DIR`, `WHO_GHO_DATA_DIR`, `WHO_GHO_STATE_DIR`, or `WHO_GHO_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `WHO_GHO_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export WHO_GHO_HOME=/srv/who-gho
who-gho-pp-cli doctor
```

Under `WHO_GHO_HOME=/srv/who-gho`, the four dirs resolve to `/srv/who-gho/config`, `/srv/who-gho/data`, `/srv/who-gho/state`, and `/srv/who-gho/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:WHO_GHO_HOME = "C:\srv\who-gho"
who-gho-pp-cli doctor
```

Under `$env:WHO_GHO_HOME = "C:\srv\who-gho"`, the four dirs resolve to `C:\srv\who-gho\config`, `C:\srv\who-gho\data`, `C:\srv\who-gho\state`, and `C:\srv\who-gho\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "who-gho": {
      "command": "who-gho-pp-mcp",
      "env": {
        "WHO_GHO_HOME": "/srv/who-gho"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `WHO_GHO_DATA_DIR` overrides an explicit `--home` for that kind. Use `WHO_GHO_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `WHO_GHO_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `who-gho-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `who-gho-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `who-gho-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `WHO_GHO_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `WHO_GHO_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### data

Indicator fact rows (raw OData access to one indicator's data table)

- **`who-gho-pp-cli data <indicator>`** - Fetch fact rows for one indicator code with raw OData query options

### dimensions

GHO dimensions (COUNTRY, REGION, SEX, AGEGROUP, ...) and their code lists

- **`who-gho-pp-cli dimensions list`** - List all GHO dimension codes and titles
- **`who-gho-pp-cli dimensions values`** - List the codes and labels of one dimension, e.g. COUNTRY (ISO3 codes with WHO region parent), REGION, SEX

### indicators

WHO GHO indicator catalog (indicator codes and names)

- **`who-gho-pp-cli indicators`** - List GHO indicators, optionally narrowed with an OData $filter such as contains(IndicatorName,'malaria')


### benchmark


- **`who-gho-pp-cli benchmark`** - Compare a country's latest value with its WHO region, World Bank income group and the global figure for the same year.


### compare


- **`who-gho-pp-cli compare`** - Put several countries side by side on one indicator across a year range, with the change over the window.


### country


- **`who-gho-pp-cli country`** - See one country's latest value, year and uncertainty interval across several indicators at once.


### describe


- **`who-gho-pp-cli describe`** - See which countries, years, sex/age dimensions and uncertainty bounds an indicator actually has before you filter it.


### movers


- **`who-gho-pp-cli movers`** - Find the countries that changed the most on an indicator between two years.


### rank


- **`who-gho-pp-cli rank`** - Rank every country by its most recent value on an indicator, optionally within one WHO region.


### sex-gap


- **`who-gho-pp-cli sex-gap`** - Rank countries by the gap between male and female values on an indicator at their latest shared year.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`who-gho-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`who-gho-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`who-gho-pp-cli learnings list`** - Inspect taught rows
- **`who-gho-pp-cli learnings forget <query>`** - Undo a teach
- **`who-gho-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`who-gho-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`who-gho-pp-cli teach-pattern`** - Install a query/resource template up front
- **`who-gho-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `WHO_GHO_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `who-gho-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
who-gho-pp-cli data WHOSIS_000001

# JSON for scripting and agents
who-gho-pp-cli data WHOSIS_000001 --json
# Filter to specific fields
who-gho-pp-cli data WHOSIS_000001 --json --select Id,IndicatorCode,SpatialDimType

# Dry run — show the request without sending
who-gho-pp-cli data WHOSIS_000001 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
who-gho-pp-cli data WHOSIS_000001 --agent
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

Set `WHO_GHO_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths:
- `who-gho-pp-cli dimensions`
- `who-gho-pp-cli dimensions list`
- `who-gho-pp-cli indicators`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
who-gho-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `who-gho-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/who-gho-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\who-gho-pp-cli\config.toml` on Windows; `--home`, `WHO_GHO_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `WHO_GHO_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `WHO_GHO_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the indicator code with `who-gho-pp-cli search "<keyword>"` or `who-gho-pp-cli indicators --filter "contains(IndicatorName,'<keyword>')"`

### API-specific
- **facts returns no rows** — Run who-gho-pp-cli describe <CODE> to see which Dim1 values and years the indicator really has
- **HTTP 404 for an indicator** — The code is wrong; find it with who-gho-pp-cli indicators --filter "contains(IndicatorName,'malaria')"
- **search finds nothing** — Run who-gho-pp-cli sync --resources indicators first

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**who-gho-mcp-server**](https://github.com/cyanheads/who-gho-mcp-server) — TypeScript (3 stars)
- [**ghoclient**](https://github.com/fccoelho/ghoclient) — Python (2 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
