# TheCocktailDB CLI

**Search TheCocktailDB from the terminal, then ask what you can make with the bottles you actually own.**

Every free TheCocktailDB lookup (name, first letter, ingredient, category, glass, alcoholic filter, random) from the terminal. Mirror the catalog locally with catalog refresh, and makeable, unlock, and pick answer bar questions the free API cannot; recipe and shopping-list turn the flat ingredient columns into clean, scaled lists.

## Install

The recommended path installs both the `thecocktaildb-pp-cli` binary and the `pp-thecocktaildb` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install thecocktaildb
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install thecocktaildb --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install thecocktaildb --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install thecocktaildb --agent claude-code
npx -y @mvanhorn/printing-press-library install thecocktaildb --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/cmd/thecocktaildb-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/thecocktaildb-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install thecocktaildb --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-thecocktaildb --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-thecocktaildb --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install thecocktaildb --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/thecocktaildb-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/thecocktaildb/cmd/thecocktaildb-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "thecocktaildb": {
      "command": "thecocktaildb-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`thecocktaildb-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `THECOCKTAILDB_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `THECOCKTAILDB_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export THECOCKTAILDB_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
thecocktaildb-pp-mcp --transport http
```

Set `THECOCKTAILDB_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No signup or key needed. The CLI uses TheCocktailDB's documented developer test key "1", which the site offers for development and educational use. Premium-only endpoints (popular, latest, multi-ingredient filter) are not included.

## Quick Start

```bash
# Confirm the CLI is installed; no key needed
thecocktaildb-pp-cli doctor --dry-run

# Search cocktails by name
thecocktaildb-pp-cli drinks search --name margarita

# Mirror the drinks reachable on the free key locally (makeable, unlock, and pick also do this on first run)
thecocktaildb-pp-cli catalog refresh

# Tell the CLI what you have
thecocktaildb-pp-cli bar add gin lime "triple sec" tequila

# See what you can make now or with one more bottle
thecocktaildb-pp-cli makeable --missing 1

```

## Unique Features

### Your bar, offline
- **`bar`** — Keep a local list of the bottles and mixers you have on hand.

  _Reach for this before answering any 'what can I make' question so the user's shelf persists between turns._

  ```bash
  thecocktaildb-pp-cli bar add gin "dry vermouth" lime
  ```
- **`makeable`** — List every cocktail in the local catalog you can make with your bar, or that is only N ingredients short.

  _One call answers 'what can I make with what I have' instead of dozens of single-ingredient lookups._

  ```bash
  thecocktaildb-pp-cli makeable --missing 1 --agent
  ```
- **`unlock`** — Rank the ingredients you don't have by how many new cocktails each one would unlock.

  _Use it when the user asks what to buy next to expand their options._

  ```bash
  thecocktaildb-pp-cli unlock --top 5 --agent
  ```
- **`pick`** — Pick a random cocktail from the local catalog that matches your bar, a category, a glass, or non-alcoholic only.

  _Use it for 'surprise me' requests that still have constraints._

  ```bash
  thecocktaildb-pp-cli pick --non-alcoholic --agent
  ```

### Recipes that are ready to use
- **`recipe`** — Print a cocktail's ingredients, measures, glass, and steps, with parseable measures scaled to any number of servings and instructions in another language.

  _Use it to answer 'how do I make X' with a clean, ready-to-follow recipe._

  ```bash
  thecocktaildb-pp-cli recipe margarita --servings 4
  ```
- **`shopping-list`** — Combine several cocktails into one scaled buy list, minus what's already in your bar.

  _Use it when planning drinks for a group._

  ```bash
  thecocktaildb-pp-cli shopping-list margarita mojito --servings 6 --subtract-bar
  ```

## Recipes

### Mocktail ideas

```bash
thecocktaildb-pp-cli drinks filter --alcoholic Non_Alcoholic --agent --select strDrink,idDrink
```

List non-alcoholic drinks with just names and IDs.

### Narrow a full recipe

```bash
thecocktaildb-pp-cli drinks get --id 11007 --agent --select strDrink,strGlass,strInstructions
```

Pull only the fields an agent needs from a full drink record.

### Party prep

```bash
thecocktaildb-pp-cli shopping-list margarita mojito --servings 8 --subtract-bar
```

One buy list for several drinks.

### What to buy next

```bash
thecocktaildb-pp-cli unlock --top 3
```

The bottles that open up the most new drinks.

## Usage

Run `thecocktaildb-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `THECOCKTAILDB_CONFIG_DIR`, `THECOCKTAILDB_DATA_DIR`, `THECOCKTAILDB_STATE_DIR`, or `THECOCKTAILDB_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `THECOCKTAILDB_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export THECOCKTAILDB_HOME=/srv/thecocktaildb
thecocktaildb-pp-cli doctor
```

Under `THECOCKTAILDB_HOME=/srv/thecocktaildb`, the four dirs resolve to `/srv/thecocktaildb/config`, `/srv/thecocktaildb/data`, `/srv/thecocktaildb/state`, and `/srv/thecocktaildb/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:THECOCKTAILDB_HOME = "C:\srv\thecocktaildb"
thecocktaildb-pp-cli doctor
```

Under `$env:THECOCKTAILDB_HOME = "C:\srv\thecocktaildb"`, the four dirs resolve to `C:\srv\thecocktaildb\config`, `C:\srv\thecocktaildb\data`, `C:\srv\thecocktaildb\state`, and `C:\srv\thecocktaildb\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "thecocktaildb": {
      "command": "thecocktaildb-pp-mcp",
      "env": {
        "THECOCKTAILDB_HOME": "/srv/thecocktaildb"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `THECOCKTAILDB_DATA_DIR` overrides an explicit `--home` for that kind. Use `THECOCKTAILDB_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `THECOCKTAILDB_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `thecocktaildb-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `thecocktaildb-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `thecocktaildb-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `THECOCKTAILDB_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `THECOCKTAILDB_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### drinks

Search, look up, filter, and randomize cocktails

- **`thecocktaildb-pp-cli drinks filter`** - Filter cocktails by one of ingredient, alcoholic, category, or glass (returns id, name, thumbnail). The free key returns only one match for --ingredient; use makeable for multi-ingredient questions.
- **`thecocktaildb-pp-cli drinks get`** - Look up full cocktail details by numeric drink ID
- **`thecocktaildb-pp-cli drinks random`** - Get one random cocktail with full details
- **`thecocktaildb-pp-cli drinks search`** - Search cocktails by full or partial name, or list cocktails starting with one letter (the free key caps --first-letter at 25 drinks)

### ingredients

Search and look up cocktail ingredients

- **`thecocktaildb-pp-cli ingredients get`** - Look up an ingredient by numeric ingredient ID
- **`thecocktaildb-pp-cli ingredients search`** - Search ingredients by name, with description, type, and ABV

### lists

List the values accepted by drinks filter

- **`thecocktaildb-pp-cli lists alcoholic`** - List alcoholic classifications
- **`thecocktaildb-pp-cli lists categories`** - List drink categories
- **`thecocktaildb-pp-cli lists glasses`** - List glass types
- **`thecocktaildb-pp-cli lists ingredients`** - List ingredient names (the free key returns the first 100)


### bar


- **`thecocktaildb-pp-cli bar`** - Keep a local list of the bottles and mixers you have on hand.


### makeable


- **`thecocktaildb-pp-cli makeable`** - List every cocktail in the local catalog you can make with your bar, or that is only N ingredients short.


### pick


- **`thecocktaildb-pp-cli pick`** - Pick a random cocktail from the local catalog that matches your bar, a category, a glass, or non-alcoholic only.


### recipe


- **`thecocktaildb-pp-cli recipe`** - Print a cocktail's ingredients, measures, glass, and steps, with parseable measures scaled to any number of servings and instructions in another language.


### shopping-list


- **`thecocktaildb-pp-cli shopping-list`** - Combine several cocktails into one scaled buy list, minus what's already in your bar.


### unlock


- **`thecocktaildb-pp-cli unlock`** - Rank the ingredients you don't have by how many new cocktails each one would unlock.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`thecocktaildb-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`thecocktaildb-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`thecocktaildb-pp-cli learnings list`** - Inspect taught rows
- **`thecocktaildb-pp-cli learnings forget <query>`** - Undo a teach
- **`thecocktaildb-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`thecocktaildb-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`thecocktaildb-pp-cli teach-pattern`** - Install a query/resource template up front
- **`thecocktaildb-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `THECOCKTAILDB_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `thecocktaildb-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
thecocktaildb-pp-cli drinks get --id 11007

# JSON for scripting and agents
thecocktaildb-pp-cli drinks get --id 11007 --json
# Filter to specific fields
thecocktaildb-pp-cli drinks get --id 11007 --json --select idDrink,strDrink,strCategory

# Dry run — show the request without sending
thecocktaildb-pp-cli drinks get --id 11007 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
thecocktaildb-pp-cli drinks get --id 11007 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - `catalog refresh` mirrors drinks locally; `makeable`, `unlock`, `pick`, and `search` read the local store
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
thecocktaildb-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `thecocktaildb-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/thecocktaildb-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\thecocktaildb-pp-cli\config.toml` on Windows; `--home`, `THECOCKTAILDB_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `THECOCKTAILDB_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `THECOCKTAILDB_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Find a drink ID with `thecocktaildb-pp-cli drinks search --name margarita`, or an ingredient ID with `thecocktaildb-pp-cli ingredients search --name vodka`

### API-specific
- **drinks filter --ingredient returns only one drink** — The free test key limits ingredient filters to one result. Run thecocktaildb-pp-cli catalog refresh, then thecocktaildb-pp-cli makeable, or thecocktaildb-pp-cli search margarita --type drinks for local full-text search
- **framework sync stores nothing** — This API has no list endpoint to sync; use thecocktaildb-pp-cli catalog refresh to mirror the catalog
- **makeable, unlock, or pick only know a few hundred drinks** — The free key returns at most 25 drinks per first letter, so catalog refresh mirrors about 440 drinks, not the full database

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**cocktaildb-cli**](https://github.com/tamnd/cocktaildb-cli) — Go
- [**cocktail-api-facade**](https://github.com/LeszekKicior/cocktail-api-facade) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
