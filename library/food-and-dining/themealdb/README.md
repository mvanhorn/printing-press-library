# TheMealDB CLI

**Search TheMealDB, then cook from what you have: pantry matching, shopping lists and clean recipe cards from a local mirror of the whole database.**

Every free TheMealDB endpoint as a command, plus a local mirror that answers questions the free API cannot. pantry ranks meals by the ingredients you have, shopping-list merges several recipes, and recipe pairs every ingredient with its measure.

## Install

The recommended path installs both the `themealdb-pp-cli` binary and the `pp-themealdb` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install themealdb
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install themealdb --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install themealdb --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install themealdb --agent claude-code
npx -y @mvanhorn/printing-press-library install themealdb --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/cmd/themealdb-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/themealdb-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install themealdb --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-themealdb --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-themealdb --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install themealdb --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/themealdb-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/themealdb/cmd/themealdb-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "themealdb": {
      "command": "themealdb-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`themealdb-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `THEMEALDB_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `THEMEALDB_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export THEMEALDB_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
themealdb-pp-mcp --transport http
```

Set `THEMEALDB_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No signup needed. The CLI uses TheMealDB's public development key 1, which TheMealDB offers for development and educational use. Premium-only endpoints are not included.

## Quick Start

```bash
# Check the CLI is installed and configured
themealdb-pp-cli doctor --dry-run

# Read one full recipe with paired ingredients
themealdb-pp-cli recipe 52772

# Mirror the meal database locally for offline commands
themealdb-pp-cli sync

# Find meals you can make with what you have
themealdb-pp-cli pantry --have chicken,garlic,rice

```

## Unique Features

### Cook from what you have
- **`pantry`** — Rank every meal by how many of your on-hand ingredients it uses and list what is still missing.

  _Reach for this when a user starts from what is in their fridge instead of a dish name._

  ```bash
  themealdb-pp-cli pantry --have chicken,garlic,rice --max-missing 2 --agent
  ```
- **`recipe`** — One recipe with ingredients paired to their measures, numbered steps, and source, video and page links.

  _Use it to present a recipe with exact measures instead of parsing raw slot fields._

  ```bash
  themealdb-pp-cli recipe 52772 --agent
  ```

### Plan the week
- **`shopping-list`** — Combine ingredients for several meals into one list, summing matching units and skipping what you already have.

  _Use it after choosing the week's meals to produce one grocery list._

  ```bash
  themealdb-pp-cli shopping-list 53138 53187 --have salt --agent
  ```
- **`pick`** — Random meal ideas filtered by category, cuisine and ingredient, several at a time.

  _Use it for 'surprise me' requests with constraints._

  ```bash
  themealdb-pp-cli pick --area Thai --count 3 --agent
  ```

### Explore the catalog
- **`cuisine`** — See a cuisine's meal count, category mix and signature ingredients at a glance.

  _Use it to explain or plan around a cuisine rather than listing dish names._

  ```bash
  themealdb-pp-cli cuisine Moroccan --agent
  ```
- **`similar`** — Find meals that share the most ingredients with one you liked.

  _Use it for 'more like this' follow-ups._

  ```bash
  themealdb-pp-cli similar 52772 --limit 5 --agent
  ```
- **`quality`** — Spot missing cuisines, empty measures, slot gaps and missing media before building on the data.

  _Use it before relying on the dataset for an app or analysis._

  ```bash
  themealdb-pp-cli quality --agent
  ```

## Recipes

### Dinner from the fridge

```bash
themealdb-pp-cli pantry --have chicken,garlic,rice --max-missing 2 --agent
```

Ranks meals by coverage of your ingredients and lists what is missing.

### Week's grocery list

```bash
themealdb-pp-cli shopping-list 53138 53187 --have salt
```

Merges ingredients across meals and drops pantry staples.

### Narrow a big lookup

```bash
themealdb-pp-cli meals search --name chicken --agent --select idMeal,strMeal,strArea
```

Full meal records are large; select only the fields you need.

### Thai dinner ideas

```bash
themealdb-pp-cli pick --area Thai --count 3
```

Random picks from one cuisine.

## Usage

Run `themealdb-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `THEMEALDB_CONFIG_DIR`, `THEMEALDB_DATA_DIR`, `THEMEALDB_STATE_DIR`, or `THEMEALDB_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `THEMEALDB_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export THEMEALDB_HOME=/srv/themealdb
themealdb-pp-cli doctor
```

Under `THEMEALDB_HOME=/srv/themealdb`, the four dirs resolve to `/srv/themealdb/config`, `/srv/themealdb/data`, `/srv/themealdb/state`, and `/srv/themealdb/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:THEMEALDB_HOME = "C:\srv\themealdb"
themealdb-pp-cli doctor
```

Under `$env:THEMEALDB_HOME = "C:\srv\themealdb"`, the four dirs resolve to `C:\srv\themealdb\config`, `C:\srv\themealdb\data`, `C:\srv\themealdb\state`, and `C:\srv\themealdb\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "themealdb": {
      "command": "themealdb-pp-mcp",
      "env": {
        "THEMEALDB_HOME": "/srv/themealdb"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `THEMEALDB_DATA_DIR` overrides an explicit `--home` for that kind. Use `THEMEALDB_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `THEMEALDB_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `themealdb-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `themealdb-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `themealdb-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `THEMEALDB_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `THEMEALDB_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### areas

Areas (cuisines) used to classify meals

- **`themealdb-pp-cli areas`** - List every area/cuisine name with its country

### categories

Meal categories with descriptions and thumbnails

- **`themealdb-pp-cli categories`** - List all meal categories with descriptions

### ingredients

Ingredients with descriptions

- **`themealdb-pp-cli ingredients`** - List every ingredient with its description and type

### meals

Search, look up, filter and randomly pick meals

- **`themealdb-pp-cli meals filter`** - Filter meal summaries by one main ingredient, category, or area (supply exactly one)
- **`themealdb-pp-cli meals lookup`** - Look up one full meal record by its numeric ID
- **`themealdb-pp-cli meals random`** - Get one random full meal
- **`themealdb-pp-cli meals search`** - Search meals by full or partial name, or list meals starting with one letter (supply one of --name or --letter)


### cuisine


- **`themealdb-pp-cli cuisine`** - See a cuisine's meal count, category mix and signature ingredients at a glance.


### pantry


- **`themealdb-pp-cli pantry`** - Rank every meal by how many of your on-hand ingredients it uses and list what is still missing.


### pick


- **`themealdb-pp-cli pick`** - Random meal ideas filtered by category, cuisine and ingredient, several at a time.


### quality


- **`themealdb-pp-cli quality`** - Spot missing cuisines, empty measures, slot gaps and missing media before building on the data.


### recipe


- **`themealdb-pp-cli recipe`** - One recipe with ingredients paired to their measures, numbered steps, and source, video and page links.


### shopping-list


- **`themealdb-pp-cli shopping-list`** - Combine ingredients for several meals into one list, summing matching units and skipping what you already have.


### similar


- **`themealdb-pp-cli similar`** - Find meals that share the most ingredients with one you liked.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`themealdb-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`themealdb-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`themealdb-pp-cli learnings list`** - Inspect taught rows
- **`themealdb-pp-cli learnings forget <query>`** - Undo a teach
- **`themealdb-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`themealdb-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`themealdb-pp-cli teach-pattern`** - Install a query/resource template up front
- **`themealdb-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `THEMEALDB_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `themealdb-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
themealdb-pp-cli areas

# JSON for scripting and agents
themealdb-pp-cli areas --json
# Filter to specific fields
themealdb-pp-cli areas --json --select strArea,strCountry

# Dry run — show the request without sending
themealdb-pp-cli areas --dry-run

# Agent mode — JSON + compact + no prompts in one flag
themealdb-pp-cli areas --agent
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

Set `THEMEALDB_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths:
- `themealdb-pp-cli areas`
- `themealdb-pp-cli categories`
- `themealdb-pp-cli ingredients`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
themealdb-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `themealdb-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/themealdb-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\themealdb-pp-cli\config.toml` on Windows; `--home`, `THEMEALDB_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `THEMEALDB_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `THEMEALDB_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `themealdb-pp-cli meals search --name <dish>` or `meals filter --category <name>` to find meal IDs

### API-specific
- **pantry, pick or cuisine return nothing** — Run themealdb-pp-cli sync first to mirror the meals locally
- **An area filter returns no meals** — Try the country name (Belgium) instead of the demonym (Belgian); pick and cuisine match both

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**mealserver**](https://github.com/d-c2211/mealserver) — Python
- [**mealdb-mcp**](https://github.com/Traves-Theberge/mealdb-mcp) — TypeScript
- [**mcp_server_mealdb**](https://github.com/brachaleah1/mcp_server_mealdb) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
