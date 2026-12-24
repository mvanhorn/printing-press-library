# CheapShark CLI

**PC game prices across every store CheapShark tracks, with all-time lows, store names, and a local watchlist.**

Browse current deals with every CheapShark filter as a flag, or ask one question with 'price' and get each store's price next to the game's all-time low. 'compare' checks a whole wishlist in one batched lookup once titles resolve to game IDs, 'verdict' tells you whether a deal is actually good, and 'watch' keeps your target prices locally.

## Install

The recommended path installs both the `cheapshark-pp-cli` binary and the `pp-cheapshark` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install cheapshark
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install cheapshark --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install cheapshark --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install cheapshark --agent claude-code
npx -y @mvanhorn/printing-press-library install cheapshark --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/cmd/cheapshark-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/cheapshark-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install cheapshark --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-cheapshark --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-cheapshark --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install cheapshark --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/cheapshark-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/cheapshark/cmd/cheapshark-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "cheapshark": {
      "command": "cheapshark-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`cheapshark-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `CHEAPSHARK_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `CHEAPSHARK_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export CHEAPSHARK_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
cheapshark-pp-mcp --transport http
```

Set `CHEAPSHARK_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or API key. CheapShark requires a User-Agent, which the CLI sends as cheapshark-pp-cli/<version>. The API rate limits bursts with HTTP 429 and a Retry-After header, and it blocks clients that scrape the whole catalog, so this CLI keeps requests per question low, and 'sync' defaults to the small stores table. Do not sync the deals catalog.

## Quick Start

```bash
# Check the CLI is installed and configured
cheapshark-pp-cli doctor --dry-run

# See which stores are tracked and their IDs
cheapshark-pp-cli stores list

# Every store's price for one game plus its all-time low
cheapshark-pp-cli price "portal 2"

# Well-reviewed Steam deals under $10
cheapshark-pp-cli deals list --store steam --upper-price 10 --steam-rating 90

# Track a game until it drops under your price
cheapshark-pp-cli watch add 36 --target 5

```

## Unique Features

### Answers in one call
- **`price`** — See every store's current price for one game, with store names and its all-time low, in one command.

  _Reach for this when a user asks where one game is cheapest right now and whether that price is good._

  ```bash
  cheapshark-pp-cli price "portal 2" --agent
  ```
- **`compare`** — Compare up to 25 games at once: cheapest store, price, and how far above the all-time low each one is.

  _Use this for a one-off check of several games instead of looping single lookups._

  ```bash
  cheapshark-pp-cli compare 36 612 --agent
  ```
- **`verdict`** — Judge one deal: at its all-time low, near it, cheaper elsewhere, or above the low.

  _Use this when asked whether a specific deal link is actually a good price._

  ```bash
  cheapshark-pp-cli verdict 'rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D' --agent
  ```

### Local state that compounds
- **`watch`** — Keep a local list of games with target prices and check them all in one pass, with the change since your last check.

  _Use this when a user tracks games over time and wants to know which hit their price._

  ```bash
  cheapshark-pp-cli watch check --agent
  ```
- **`deals list`** — Filter deals by store name (steam, gog, fanatical) instead of numeric store IDs.

  _Use store names directly; no separate stores lookup needed._

  ```bash
  cheapshark-pp-cli deals list --store steam,gog --upper-price 10 --agent
  ```

## Recipes

### Cheapest store for one game

```bash
cheapshark-pp-cli price "hades" --agent
```

One command searches the title, looks up every store's price, and adds the all-time low.

### Narrow a deals page for an agent

```bash
cheapshark-pp-cli deals list --store steam,gog --upper-price 15 --steam-rating 85 --agent --select title,salePrice,normalPrice,savings,storeID,dealID
```

Filter by store name and keep only the fields needed to pick a deal.

### Is this deal good?

```bash
cheapshark-pp-cli verdict 'rwQ2JCEr5NOySyBsAj6fyPuZg4qMlh9w67U%2BmM6b2VE%3D'
```

Labels the deal AT_LOW, NEAR_LOW, CHEAPER_ELSEWHERE or ABOVE_LOW with the numbers behind it.

### Check a wishlist in one request

```bash
cheapshark-pp-cli compare 36 612 167613 --agent
```

One batched lookup returns the cheapest store and the gap to the all-time low for each game.

## Usage

Run `cheapshark-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CHEAPSHARK_CONFIG_DIR`, `CHEAPSHARK_DATA_DIR`, `CHEAPSHARK_STATE_DIR`, or `CHEAPSHARK_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CHEAPSHARK_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CHEAPSHARK_HOME=/srv/cheapshark
cheapshark-pp-cli doctor
```

Under `CHEAPSHARK_HOME=/srv/cheapshark`, the four dirs resolve to `/srv/cheapshark/config`, `/srv/cheapshark/data`, `/srv/cheapshark/state`, and `/srv/cheapshark/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CHEAPSHARK_HOME = "C:\srv\cheapshark"
cheapshark-pp-cli doctor
```

Under `$env:CHEAPSHARK_HOME = "C:\srv\cheapshark"`, the four dirs resolve to `C:\srv\cheapshark\config`, `C:\srv\cheapshark\data`, `C:\srv\cheapshark\state`, and `C:\srv\cheapshark\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "cheapshark": {
      "command": "cheapshark-pp-mcp",
      "env": {
        "CHEAPSHARK_HOME": "/srv/cheapshark"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `CHEAPSHARK_DATA_DIR` overrides an explicit `--home` for that kind. Use `CHEAPSHARK_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CHEAPSHARK_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `cheapshark-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `cheapshark-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `cheapshark-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `CHEAPSHARK_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `CHEAPSHARK_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### deals

Current deals: one entry per game per store (prices in USD)

- **`cheapshark-pp-cli deals get`** - Look up one deal: game info, cheaper stores right now, and the cheapest price ever
- **`cheapshark-pp-cli deals list`** - List current deals with filters for store, price band, ratings, and sort order

### games

Games (the parent of deals, grouped by title)

- **`cheapshark-pp-cli games get`** - Look up one game: every store's current price plus the cheapest price ever
- **`cheapshark-pp-cli games list`** - Search games by title or Steam app ID; each result includes the cheapest current price
- **`cheapshark-pp-cli games multi`** - Look up up to 25 games at once by comma-separated game IDs

### stores

Stores CheapShark tracks

- **`cheapshark-pp-cli stores last-change`** - Map of store ID to the Unix time its prices last changed
- **`cheapshark-pp-cli stores list`** - List tracked stores with their IDs, names, and active flag


### compare


- **`cheapshark-pp-cli compare`** - Compare up to 25 games at once: cheapest store, price, and how far above the all-time low each one is.


### price


- **`cheapshark-pp-cli price`** - See every store's current price for one game, with store names and its all-time low, in one command.


### verdict


- **`cheapshark-pp-cli verdict`** - Judge one deal: at its all-time low, near it, cheaper elsewhere, or above the low.


### watch


- **`cheapshark-pp-cli watch`** - Keep a local list of games with target prices and check them all in one pass, with the change since your last check.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`cheapshark-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`cheapshark-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`cheapshark-pp-cli learnings list`** - Inspect taught rows
- **`cheapshark-pp-cli learnings forget <query>`** - Undo a teach
- **`cheapshark-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`cheapshark-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`cheapshark-pp-cli teach-pattern`** - Install a query/resource template up front
- **`cheapshark-pp-cli teach-lookup`** - Add an entity mapping (e.g. store alias such as GMG) for pattern substitution

Pass `--no-learn` or set `CHEAPSHARK_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `cheapshark-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
cheapshark-pp-cli deals list

# JSON for scripting and agents
cheapshark-pp-cli deals list --json
# Filter to specific fields
cheapshark-pp-cli deals list --json --select dealID,gameID,storeID

# Dry run — show the request without sending
cheapshark-pp-cli deals list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
cheapshark-pp-cli deals list --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - `sync` (stores by default) and `watch` keep local SQLite state; do not sync the deals catalog
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
cheapshark-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `cheapshark-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/cheapshark-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\cheapshark-pp-cli\config.toml` on Windows; `--home`, `CHEAPSHARK_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CHEAPSHARK_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CHEAPSHARK_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 429 Too Many Requests** — Wait for the Retry-After seconds shown in the error, then retry; avoid loops over many games and use 'compare' with game IDs (one request for up to 25)
- **deals get returns nothing for a deal ID** — Pass the deal ID exactly as CheapShark returned it; the CLI accepts both the %2B-encoded and decoded form
- **games list returns HTTP 400** — Pass --title or --steam-app-id; the endpoint needs at least one
