# Kraken CLI

**Keyless Kraken market data with order-book math, tape summaries, and local candle history.**

The public Kraken Spot market-data endpoints (ticker, OHLC, order book, trades, spreads, assets, pairs, status) from one Go binary with no account or API key. On top: book depth and book impact for liquidity and slippage, tape for buy/sell flow, movers for ranked overviews, health as a deploy gate, and candles for local history past the 720-bar limit.

## Install

The recommended path installs both the `kraken-pp-cli` binary and the `pp-kraken` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install kraken
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install kraken --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install kraken --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install kraken --agent claude-code
npx -y @mvanhorn/printing-press-library install kraken --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/payments/kraken/cmd/kraken-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/kraken-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install kraken --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-kraken --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-kraken --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install kraken --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/kraken-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/payments/kraken/cmd/kraken-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "kraken": {
      "command": "kraken-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`kraken-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `KRAKEN_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `KRAKEN_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export KRAKEN_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
kraken-pp-mcp --transport http
```

Set `KRAKEN_MCP_READ_ONLY=1` (exactly `1`) to leave only the tools marked read-only. Everything else is dropped, including the learning commands (`teach`, `teach-playbook` and the like) that write this CLI's own learn store, and the raw execute tool refuses state-changing calls.

## Authentication

No authentication. This CLI only calls Kraken's public market-data endpoints, so there is nothing to configure. Private account and trading endpoints are intentionally not included.

## Quick Start

```bash
# Confirm the binary runs; no key needed
kraken-pp-cli doctor --dry-run

# Check the exchange is online and no maintenance is close
kraken-pp-cli health --pairs BTC/USD

# See what is moving across USD pairs
kraken-pp-cli movers --quote USD --top 10

# Estimate slippage for a 1 BTC buy
kraken-pp-cli book impact BTC/USD --side buy --size 1

# Store recent hourly candles locally
kraken-pp-cli candles pull BTC/USD --interval 60

# Resample local history to 4h bars
kraken-pp-cli candles BTC/USD --interval 4h

```

## Unique Features

### Order book and tape analytics
- **`book depth`** — See spread, mid, and how much liquidity sits within 0.1%, 0.5%, and 1% of mid on each side, plus bid/ask imbalance.

  _Reach for this before sizing an order or judging how thin a market is._

  ```bash
  kraken-pp-cli book depth BTC/USD --bands 0.1,0.5,1 --agent
  ```
- **`book impact`** — Estimate average fill price and slippage for a buy or sell of a given size without placing any order.

  _Use it to answer 'what would a 2 BTC market buy cost me' with real book data._

  ```bash
  kraken-pp-cli book impact BTC/USD --side buy --size 2 --agent
  ```
- **`tape`** — Summarize recent trades over a window: buy vs sell volume, market vs limit, VWAP, and the largest prints.

  _Use it to tell whether buyers or sellers are in control right now._

  ```bash
  kraken-pp-cli tape BTC/USD --window 1h --agent
  ```

### Market overview
- **`movers`** — Rank pairs by 24h change, quote volume, or spread, filtered to a quote currency or your watchlist.

  _One compact answer to 'what is moving on Kraken' instead of hundreds of raw ticker entries._

  ```bash
  kraken-pp-cli movers --quote USD --top 10 --by change --agent
  ```
- **`health`** — One verdict and exit code covering exchange status, scheduled maintenance, and whether your pairs are trading normally.

  _Run it before deploying or starting a bot so you never trade into maintenance or cancel-only mode._

  ```bash
  kraken-pp-cli health --pairs BTC/USD,ETH/USD --within 24h --agent
  ```

### Local history
- **`candles`** — Resample locally stored candle history (filled by candles pull) to any interval such as 2h, 4h, or 12h, past Kraken's 720-bar limit.

  _Use it when you need longer candle history or an interval Kraken does not offer; run candles pull first, since candles reads only local data._

  ```bash
  kraken-pp-cli candles BTC/USD --interval 4h --agent
  ```

## Recipes

### Slippage check before a buy

```bash
kraken-pp-cli book impact ETH/USD --side buy --notional 50000 --agent
```

Walks the live ask ladder to estimate the average fill and slippage for a $50k buy.

### Liquidity near mid

```bash
kraken-pp-cli book depth BTC/USD --bands 0.1,0.5,1 --agent
```

Shows cumulative bid and ask depth inside each band plus imbalance.

### Narrow a big ticker payload

```bash
kraken-pp-cli movers --quote USD --top 5 --by volume --agent --select pair,last,change_pct,quote_volume
```

Keeps only the fields an agent needs from the ranked rows; pair uses Kraken's names, so BTC shows as XBT/USD.

### Deploy gate

```bash
kraken-pp-cli health --pairs BTC/USD,ETH/USD --within 24h
```

Exits 1 (no-go) when the exchange is not online, a blocking maintenance window overlaps the next 24 hours, a status-page incident is open, or a listed pair is not trading normally.

### Who is in control

```bash
kraken-pp-cli tape BTC/USD --window 30m --agent
```

Buy versus sell volume, VWAP, and the largest prints over the last 30 minutes.

## Usage

Run `kraken-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `KRAKEN_CONFIG_DIR`, `KRAKEN_DATA_DIR`, `KRAKEN_STATE_DIR`, or `KRAKEN_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `KRAKEN_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export KRAKEN_HOME=/srv/kraken
kraken-pp-cli doctor
```

Under `KRAKEN_HOME=/srv/kraken`, the four dirs resolve to `/srv/kraken/config`, `/srv/kraken/data`, `/srv/kraken/state`, and `/srv/kraken/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:KRAKEN_HOME = "C:\srv\kraken"
kraken-pp-cli doctor
```

Under `$env:KRAKEN_HOME = "C:\srv\kraken"`, the four dirs resolve to `C:\srv\kraken\config`, `C:\srv\kraken\data`, `C:\srv\kraken\state`, and `C:\srv\kraken\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "kraken": {
      "command": "kraken-pp-mcp",
      "env": {
        "KRAKEN_HOME": "/srv/kraken"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `KRAKEN_DATA_DIR` overrides an explicit `--home` for that kind. Use `KRAKEN_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `KRAKEN_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `kraken-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `kraken-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `kraken-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `KRAKEN_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `candles pull` refuses to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `KRAKEN_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### public

Manage public

- **`kraken-pp-cli public get-asset-info`** - Get information about the assets that are available for deposit, withdrawal, trading and earn.
- **`kraken-pp-cli public get-grouped-order-book`** - The GroupedBook endpoint aggregates the volume in the order book over a specified tick range. 
It provides a summary of liquidity deep into the book, useful for user interface display.

Bids and asks between grouped price levels are accumulated to the nearest passive level (asks rounded up, bids down).
- **`kraken-pp-cli public get-maintenance-schedule`** - Get all scheduled maintenance events in the next 7-day window, ordered by
`expected_start_utc` ascending.

This is the planning view. It differs from the `upcoming_maintenance` array
on [Get System Status](/api/spot/rest/operation/operation-get-system-status),
which covers only the next 72 hours.

Each entry carries the same fields as an `upcoming_maintenance` entry,
including the derived `phase` and the `order_submission` /
`recommended_action` guidance for that phase.

Emergency incidents are not scheduled and therefore never appear here — read
the `emergency` array on Get System Status instead.
- **`kraken-pp-cli public get-ohlcdata`** - Retrieve OHLC market data.
The last entry in the OHLC array is for the current, not-yet-committed timeframe, and will always be present, regardless of the value of `since`.
Returns up to 720 of the most recent committed entries, plus the current entry (up to 721 entries in all). Older data cannot be retrieved, regardless of the value of `since`. A market with a shorter history returns fewer entries. An interval with no trades is returned as an entry with a `count` of 0: its open, high, low and close equal the previous close, and its `vwap` and `volume` are 0.
- **`kraken-pp-cli public get-order-book`** - Returns level 2 (L2) order book, which describes the individual price levels in the book with aggregated order quantities at each level.
- **`kraken-pp-cli public get-post-trade`** - Returns a list of trades on the spot exchange. 
`--symbol` is required: Kraken rejects a request without it.
- **`kraken-pp-cli public get-pre-trade`** - Returns the price levels in the order book with aggregated order quantities at each price level. 
The top 10 levels are returned for each trading pair.
- **`kraken-pp-cli public get-recent-spreads`** - Returns the last ~200 top-of-book spreads for a given pair
- **`kraken-pp-cli public get-recent-trades`** - Returns the last 1000 trades by default
- **`kraken-pp-cli public get-server-time`** - Get the server's time.
- **`kraken-pp-cli public get-system-status`** - Get the current system status or trading mode, along with any scheduled
maintenance or ongoing emergency advisories.

The `upcoming_maintenance` and `emergency` fields are additive — clients that do not read them are unaffected. Both are arrays; empty or absent when no advisory is active.

* `upcoming_maintenance` carries scheduled events that are within 72 hours. An event is removed once its maintenance window starts.
* `emergency` carries unresolved status page incidents. An incident is removed when it reaches `resolved`.

The top-level `status` field remains driven by the trading engine and is
independent of both arrays: an advisory describes *why* a state is happening
or coming — it does not dictate engine state.
- **`kraken-pp-cli public get-ticker-information`** - Get ticker information for all or requested markets. To clarify usage, note that 
* Today's prices start at midnight UTC
* Leaving the pair parameter blank will return tickers for all tradeable assets on Kraken
- **`kraken-pp-cli public get-tradable-asset-pairs`** - Get tradable asset pairs


### book


- **`kraken-pp-cli book depth`** - See spread, mid, and how much liquidity sits within 0.1%, 0.5%, and 1% of mid on each side, plus bid/ask imbalance.

- **`kraken-pp-cli book impact`** - Estimate average fill price and slippage for a buy or sell of a given size without placing any order.


### candles


- **`kraken-pp-cli candles`** - Resample locally stored candle history (filled by candles pull) to any interval such as 2h, 4h, or 12h, past Kraken's 720-bar limit.


### health


- **`kraken-pp-cli health`** - One verdict and exit code covering exchange status, scheduled maintenance, and whether your pairs are trading normally.


### movers


- **`kraken-pp-cli movers`** - Rank pairs by 24h change, quote volume, or spread, filtered to a quote currency or your watchlist.


### tape


- **`kraken-pp-cli tape`** - Summarize recent trades over a window: buy vs sell volume, market vs limit, VWAP, and the largest prints.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`kraken-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`kraken-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`kraken-pp-cli learnings list`** - Inspect taught rows
- **`kraken-pp-cli learnings forget <query>`** - Undo a teach
- **`kraken-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`kraken-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`kraken-pp-cli teach-pattern`** - Install a query/resource template up front
- **`kraken-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `KRAKEN_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `kraken-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
kraken-pp-cli public get-asset-info

# JSON for scripting and agents
kraken-pp-cli public get-asset-info --json
# Filter to specific fields by name
kraken-pp-cli public get-asset-info --json --select <field>[,<field>...]

# Dry run — show the request without sending
kraken-pp-cli public get-asset-info --dry-run

# Agent mode — JSON + compact + no prompts in one flag
kraken-pp-cli public get-asset-info --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - `candles` reads locally stored candle history; fill it with `candles pull`
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `1` `health` no-go verdict, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
kraken-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `kraken-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/kraken-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\kraken-pp-cli\config.toml` on Windows; `--home`, `KRAKEN_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `KRAKEN_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `KRAKEN_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **EGeneral:Too many requests or EAPI:Rate limit exceeded** — Slow down: public endpoints allow about 1 request per second per IP; reduce tape --max-pages or wait a minute
- **EQuery:Unknown asset pair** — Use Kraken names like XBTUSD or BTC/USD; list valid pairs with kraken-pp-cli public get-tradable-asset-pairs --agent
- **candles returns no rows** — Run kraken-pp-cli candles pull <pair> --interval <minutes> first; candles only reads local history

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**kraken-cli**](https://github.com/krakenfx/kraken-cli) — Rust (848 stars)
- [**my-token**](https://github.com/polyrabbit/my-token) — Go (193 stars)
- [**clikraken**](https://github.com/zertrin/clikraken) — Python (77 stars)
- [**ccxt**](https://github.com/ccxt/ccxt) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
