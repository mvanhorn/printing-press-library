# Coinbase Exchange CLI

**Keyless Coinbase Exchange market data with local candle history, market movers, book depth and trade flow in one binary.**

Every public Coinbase Exchange market-data endpoint (products, tickers, stats, order books, trades, candles, currencies, server time) with agent-ready output and no API key. On top of that: backfill keeps candle history in SQLite past the 300-row limit, movers ranks every pair, depth estimates slippage, and flow reads taker pressure from the tape.

## Install

The recommended path installs both the `coinbase-exchange-pp-cli` binary and the `pp-coinbase-exchange` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install coinbase-exchange
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install coinbase-exchange --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install coinbase-exchange --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install coinbase-exchange --agent claude-code
npx -y @mvanhorn/printing-press-library install coinbase-exchange --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/cmd/coinbase-exchange-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/coinbase-exchange-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine coinbase-exchange-pp-cli`. On Unix, mark it executable: `chmod +x coinbase-exchange-pp-cli`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install coinbase-exchange --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-coinbase-exchange --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-coinbase-exchange --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install coinbase-exchange --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/coinbase-exchange-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/payments/coinbase-exchange/cmd/coinbase-exchange-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "coinbase-exchange": {
      "command": "coinbase-exchange-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`coinbase-exchange-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `COINBASE_EXCHANGE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `COINBASE_EXCHANGE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export COINBASE_EXCHANGE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
coinbase-exchange-pp-mcp --transport http
```

Set `COINBASE_EXCHANGE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check config without touching the network
coinbase-exchange-pp-cli doctor --dry-run

# Price check on two pairs
coinbase-exchange-pp-cli quote BTC-USD ETH-USD

# Biggest 24h movers quoted in USD
coinbase-exchange-pp-cli movers --quote USD --limit 10

# Last 300 hourly candles as objects
coinbase-exchange-pp-cli products candles BTC-USD --granularity 3600

# Store daily history locally
coinbase-exchange-pp-cli backfill BTC-USD --granularity 86400 --since 90d

# Return, volatility and drawdown from local history
coinbase-exchange-pp-cli compare BTC-USD --granularity 86400 --window 90d

```

## Unique Features

### Local history
- **`backfill`** — Load months of OHLCV history into a local store past the 300-candle request limit, resuming where the last run stopped.

  _Reach for this before any multi-week price analysis so later queries read local rows instead of re-paging the API._

  ```bash
  coinbase-exchange-pp-cli backfill BTC-USD ETH-USD --granularity 86400 --since 90d --agent
  ```
- **`compare`** — Return, realized volatility, max drawdown and correlation to the first pair from local candle history.

  _Use it for risk and correlation questions across pairs after a backfill._

  ```bash
  coinbase-exchange-pp-cli compare BTC-USD ETH-USD --granularity 86400 --window 90d --agent
  ```
- **`listings`** — Show pairs that were added, removed, or changed trading status since the last check.

  _Use it on a schedule to catch new listings and pairs moved to cancel-only or delisted._

  ```bash
  coinbase-exchange-pp-cli listings --agent
  ```

### Market scans
- **`movers`** — Rank every active trading pair by 24h percent change or quote-currency volume, filtered by quote currency and minimum volume.

  _Use it to answer which pairs moved most without looping over hundreds of tickers._

  ```bash
  coinbase-exchange-pp-cli movers --quote USD --by change --limit 10 --agent
  ```
- **`depth`** — See spread, depth within percentage bands of mid, book imbalance and the estimated slippage of a market order of a given size.

  _Use it to judge liquidity before sizing an order instead of reading raw book levels._

  ```bash
  coinbase-exchange-pp-cli depth BTC-USD --pct 0.1,0.5,1 --notional 50000 --agent
  ```
- **`quote`** — One compact table of last, bid, ask, spread and 24h change for several pairs.

  _Use it for a fast price check on a watchlist in one command._

  ```bash
  coinbase-exchange-pp-cli quote BTC-USD ETH-USD SOL-USD --agent
  ```
- **`flow`** — Taker buy versus sell volume, net flow, VWAP and largest prints over a recent window.

  _Use it to read buy or sell pressure without parsing raw trade rows._

  ```bash
  coinbase-exchange-pp-cli flow BTC-USD --window 15m --top 5 --agent
  ```

## Recipes

### Watchlist quote

```bash
coinbase-exchange-pp-cli quote BTC-USD ETH-USD SOL-USD --agent
```

Last, bid, ask, spread bps and 24h change for three pairs in one command.

### Top USD gainers with liquidity floor

```bash
coinbase-exchange-pp-cli movers --quote USD --by change --min-volume 1000000 --limit 10 --agent --select product_id,change_pct,volume_quote
```

Ranks USD pairs by 24h change, ignoring thin markets, and keeps only three fields.

### Slippage before a large order

```bash
coinbase-exchange-pp-cli depth BTC-USD --notional 250000 --agent
```

Estimated average fill and slippage bps for a 250k USD market buy and sell.

### Buy pressure over the last 15 minutes

```bash
coinbase-exchange-pp-cli flow ETH-USD --window 15m --agent
```

Taker buy versus sell volume, VWAP and the largest prints.

### Load daily history for compare

```bash
coinbase-exchange-pp-cli backfill BTC-USD ETH-USD --granularity 86400 --since 180d
```

Stores 180 days of daily candles so compare can compute volatility and correlation offline.

## Usage

Run `coinbase-exchange-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `COINBASE_EXCHANGE_CONFIG_DIR`, `COINBASE_EXCHANGE_DATA_DIR`, `COINBASE_EXCHANGE_STATE_DIR`, or `COINBASE_EXCHANGE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `COINBASE_EXCHANGE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export COINBASE_EXCHANGE_HOME=/srv/coinbase-exchange
coinbase-exchange-pp-cli doctor
```

Under `COINBASE_EXCHANGE_HOME=/srv/coinbase-exchange`, the four dirs resolve to `/srv/coinbase-exchange/config`, `/srv/coinbase-exchange/data`, `/srv/coinbase-exchange/state`, and `/srv/coinbase-exchange/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:COINBASE_EXCHANGE_HOME = "C:\srv\coinbase-exchange"
coinbase-exchange-pp-cli doctor
```

Under `$env:COINBASE_EXCHANGE_HOME = "C:\srv\coinbase-exchange"`, the four dirs resolve to `C:\srv\coinbase-exchange\config`, `C:\srv\coinbase-exchange\data`, `C:\srv\coinbase-exchange\state`, and `C:\srv\coinbase-exchange\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "coinbase-exchange": {
      "command": "coinbase-exchange-pp-mcp",
      "env": {
        "COINBASE_EXCHANGE_HOME": "/srv/coinbase-exchange"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `COINBASE_EXCHANGE_DATA_DIR` overrides an explicit `--home` for that kind. Use `COINBASE_EXCHANGE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `COINBASE_EXCHANGE_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `coinbase-exchange-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `coinbase-exchange-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `coinbase-exchange-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `COINBASE_EXCHANGE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `COINBASE_EXCHANGE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### currencies

Currencies known to Coinbase Exchange, with networks and limits

- **`coinbase-exchange-pp-cli currencies get`** - Get one currency by ID (for example BTC), including supported networks
- **`coinbase-exchange-pp-cli currencies list`** - List all known currencies. Not all currencies may be in use for trading

### products

Trading pairs (products) and their market data

- **`coinbase-exchange-pp-cli products book`** - Order book for a product. Level 1 is best bid/ask, level 2 is aggregated depth, level 3 is the full non-aggregated book
- **`coinbase-exchange-pp-cli products candles`** - Historic OHLCV candles for a product (max 300 per request). Rows are returned as objects with time, low, high, open, close, volume
- **`coinbase-exchange-pp-cli products get`** - Get one trading pair by product ID (for example BTC-USD)
- **`coinbase-exchange-pp-cli products list`** - List all known trading pairs (products) on Coinbase Exchange
- **`coinbase-exchange-pp-cli products stats`** - 24-hour open/high/low/last/volume and 30-day volume for a product
- **`coinbase-exchange-pp-cli products stats-all`** - 24-hour and 30-day stats for every product in one call (object keyed by product ID)
- **`coinbase-exchange-pp-cli products ticker`** - Snapshot of the last trade, best bid/ask and 24h volume for a product
- **`coinbase-exchange-pp-cli products trades`** - Latest trades for a product, newest first
- **`coinbase-exchange-pp-cli products volume-summary`** - 24-hour and 30-day spot, RFQ and conversion volume for every product

### time

Exchange server time

- **`coinbase-exchange-pp-cli time`** - Get the exchange server time (ISO and epoch seconds)


### backfill


- **`coinbase-exchange-pp-cli backfill`** - Load months of OHLCV history into a local store past the 300-candle request limit, resuming where the last run stopped.


### compare


- **`coinbase-exchange-pp-cli compare`** - Return, realized volatility, max drawdown and correlation to the first pair from local candle history.


### depth


- **`coinbase-exchange-pp-cli depth`** - See spread, depth within percentage bands of mid, book imbalance and the estimated slippage of a market order of a given size.


### flow


- **`coinbase-exchange-pp-cli flow`** - Taker buy versus sell volume, net flow, VWAP and largest prints over a recent window.


### listings


- **`coinbase-exchange-pp-cli listings`** - Show pairs that were added, removed, or changed trading status since the last check.


### movers


- **`coinbase-exchange-pp-cli movers`** - Rank every active trading pair by 24h percent change or quote-currency volume, filtered by quote currency and minimum volume.


### quote


- **`coinbase-exchange-pp-cli quote`** - One compact table of last, bid, ask, spread and 24h change for several pairs.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`coinbase-exchange-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`coinbase-exchange-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`coinbase-exchange-pp-cli learnings list`** - Inspect taught rows
- **`coinbase-exchange-pp-cli learnings forget <query>`** - Undo a teach
- **`coinbase-exchange-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`coinbase-exchange-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`coinbase-exchange-pp-cli teach-pattern`** - Install a query/resource template up front
- **`coinbase-exchange-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `COINBASE_EXCHANGE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `coinbase-exchange-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
coinbase-exchange-pp-cli currencies list

# JSON for scripting and agents
coinbase-exchange-pp-cli currencies list --json
# Filter to specific fields
coinbase-exchange-pp-cli currencies list --json --select id,name,min_size

# Dry run — show the request without sending
coinbase-exchange-pp-cli currencies list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
coinbase-exchange-pp-cli currencies list --agent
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
coinbase-exchange-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `coinbase-exchange-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/coinbase-exchange-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\coinbase-exchange-pp-cli\config.toml` on Windows; `--home`, `COINBASE_EXCHANGE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `COINBASE_EXCHANGE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `COINBASE_EXCHANGE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 429 Too Many Requests** — The public limit is about 10 requests per second per IP; lower concurrency or add --rate-limit 5
- **HTTP 404 NotFound for a product** — Product IDs are BASE-QUOTE in upper case; run coinbase-exchange-pp-cli products list --select id to see valid IDs
- **candles request rejected** — granularity must be 60, 300, 900, 3600, 21600 or 86400 and the range must cover at most 300 candles; use backfill for longer ranges

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**ccxt**](https://github.com/ccxt/ccxt) — JavaScript
- [**coinbasepro-python**](https://github.com/danpaquin/coinbasepro-python) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
