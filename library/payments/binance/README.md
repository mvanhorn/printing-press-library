# Binance CLI

**Keyless Binance Spot market data for agents: prices, movers, order-book liquidity, symbol rules, and cached candles.**

Every public Binance Spot market endpoint with no API key and no trading surface. On top of the raw endpoints, movers ranks the whole market, book and pulse turn depth into spread and liquidity numbers, rules validates an order against exchange filters, and candles keeps kline history in a local cache.

## Install

The recommended path installs both the `binance-pp-cli` binary and the `pp-binance` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install binance
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install binance --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install binance --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install binance --agent claude-code
npx -y @mvanhorn/printing-press-library install binance --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/payments/binance/cmd/binance-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/binance-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install binance --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-binance --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-binance --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install binance --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/binance-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/payments/binance/cmd/binance-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "binance": {
      "command": "binance-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`binance-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `BINANCE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `BINANCE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export BINANCE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
binance-pp-mcp --transport http
```

Set `BINANCE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or API key. The CLI reads the market-data-only host data-api.binance.vision, which also works where api.binance.com is geo-restricted. Signed, account, and trading endpoints are not included.

## Quick Start

```bash
# Check the install without touching the network
binance-pp-cli doctor --dry-run

# Current BTC price
binance-pp-cli ticker price --symbol BTCUSDT

# Price, 24h change, spread, and liquidity in one row each
binance-pp-cli pulse BTCUSDT ETHUSDT

# Top USDT gainers today, skipping thin pairs
binance-pp-cli movers --quote USDT --limit 10

# Tick size, step size, and min notional before you size an order
binance-pp-cli rules BTCUSDT

```

## Unique Features

### Market answers in one call
- **`movers`** — Top gainers, losers, or highest-volume pairs for a quote asset, skipping thin and halted markets.

  _Reach for this when asked what is pumping or dumping across the market._

  ```bash
  binance-pp-cli movers --quote USDT --by pct --min-quote-volume 1000000 --limit 10 --agent
  ```
- **`book`** — Spread, mid, liquidity within each percent band of mid, imbalance, and slippage for a given order size.

  _Use before sizing an order to know how much it will move the price._

  ```bash
  binance-pp-cli book BTCUSDT --bands 0.5,1,2 --notional 50000 --agent
  ```
- **`pulse`** — One compact row per symbol with last price, 24h change, volume, range position, spread, and 1% liquidity.

  _Use for quick questions like what is X trading at, is it up today, and how liquid is it._

  ```bash
  binance-pp-cli pulse BTCUSDT ETHUSDT --agent
  ```

### Trading-rule safety
- **`rules`** — Tick size, step size, min/max quantity, and min notional per symbol; rounds and validates a candidate price and quantity.

  _Use to avoid filter-failure rejections before placing an order elsewhere._

  ```bash
  binance-pp-cli rules BTCUSDT --price 67123.456 --qty 0.00012345 --agent
  ```

### Local state that compounds
- **`candles`** — Candle history served from a local cache, fetching only missing bars, with a gap report.

  _Use for backtests or charts that need a complete series without re-downloading history._

  ```bash
  binance-pp-cli candles BTCUSDT --interval 1h --since 7d --csv
  ```

## Recipes

### Top volume pairs, narrow output

```bash
binance-pp-cli movers --quote USDT --by volume --limit 5 --agent --select symbol,lastPrice,priceChangePercent,quoteVolume
```

Ranks all USDT pairs by 24h quote volume and keeps only the fields an agent needs.

### Slippage check before a 50k buy

```bash
binance-pp-cli book ETHUSDT --notional 50000 --agent
```

Walks both sides of the book to estimate average fill price and slippage in basis points for a buy and a sell of that size.

### Validate an order

```bash
binance-pp-cli rules SOLUSDT --price 142.1234 --qty 0.0567 --agent
```

Rounds price and quantity to the symbol's tick and step sizes and reports which filters pass.

### Cached hourly candles to CSV

```bash
binance-pp-cli candles BTCUSDT --interval 1h --since 7d --csv
```

Fills missing bars from the API once, then serves the series from the local cache.

## Usage

Run `binance-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `BINANCE_CONFIG_DIR`, `BINANCE_DATA_DIR`, `BINANCE_STATE_DIR`, or `BINANCE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `BINANCE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export BINANCE_HOME=/srv/binance
binance-pp-cli doctor
```

Under `BINANCE_HOME=/srv/binance`, the four dirs resolve to `/srv/binance/config`, `/srv/binance/data`, `/srv/binance/state`, and `/srv/binance/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:BINANCE_HOME = "C:\srv\binance"
binance-pp-cli doctor
```

Under `$env:BINANCE_HOME = "C:\srv\binance"`, the four dirs resolve to `C:\srv\binance\config`, `C:\srv\binance\data`, `C:\srv\binance\state`, and `C:\srv\binance\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "binance": {
      "command": "binance-pp-mcp",
      "env": {
        "BINANCE_HOME": "/srv/binance"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `BINANCE_DATA_DIR` overrides an explicit `--home` for that kind. Use `BINANCE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `BINANCE_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `binance-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `binance-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `binance-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `BINANCE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `BINANCE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### agg-trades

Manage agg trades

- **`binance-pp-cli agg-trades`** - Compressed trades for a symbol: fills at the same time and price from one order are aggregated. Weight 4.

### avg-price

Manage avg price

- **`binance-pp-cli avg-price`** - Current average price for a symbol over the last few minutes. Weight 2.

### depth

Manage depth

- **`binance-pp-cli depth`** - Order book bids and asks for a symbol. Weight 5 for limit 1-100, 25 for 500, 50 for 1000, 250 for 5000.

### exchange-info

Manage exchange info

- **`binance-pp-cli exchange-info`** - Exchange trading rules and symbol information (status, assets, filters). Weight 20.

### klines

Manage klines

- **`binance-pp-cli klines`** - Kline/candlestick bars for a symbol and interval, identified by open time. Weight 2.

### ping

Manage ping

- **`binance-pp-cli ping`** - Test connectivity to the Binance market-data API. Weight 1.

### ticker

Manage ticker

- **`binance-pp-cli ticker book`** - Best bid and ask price and quantity for one, several, or all symbols. Weight 2, or 4 for multiple or all symbols.
- **`binance-pp-cli ticker price`** - Latest price for one, several, or all symbols. Weight 2, or 4 for multiple or all symbols.
- **`binance-pp-cli ticker rolling`** - Rolling window price change statistics with a custom window size (1m to 7d). Weight 4 per symbol.
- **`binance-pp-cli ticker ticker24hr`** - 24 hour rolling price change statistics for one, several, or all symbols. Weight 2 per symbol, 80 for all.
- **`binance-pp-cli ticker trading-day`** - Price change statistics for the current trading day in a chosen time zone. Weight 4 per symbol.

### time

Manage time

- **`binance-pp-cli time`** - Get the current Binance server time in milliseconds. Weight 1.

### trades

Manage trades

- **`binance-pp-cli trades`** - Most recent trades for a symbol (up to 1000). Weight 25.

### ui-klines

Manage ui klines

- **`binance-pp-cli ui-klines`** - Kline bars tuned for chart display; same parameters and response as klines. Weight 2.


### book


- **`binance-pp-cli book`** - Spread, mid, liquidity within each percent band of mid, imbalance, and slippage for a given order size.


### candles


- **`binance-pp-cli candles`** - Candle history served from a local cache, fetching only missing bars, with a gap report.


### movers


- **`binance-pp-cli movers`** - Top gainers, losers, or highest-volume pairs for a quote asset, skipping thin and halted markets.


### pulse


- **`binance-pp-cli pulse`** - One compact row per symbol with last price, 24h change, volume, range position, spread, and 1% liquidity.


### rules


- **`binance-pp-cli rules`** - Tick size, step size, min/max quantity, and min notional per symbol; rounds and validates a candidate price and quantity.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`binance-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`binance-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`binance-pp-cli learnings list`** - Inspect taught rows
- **`binance-pp-cli learnings forget <query>`** - Undo a teach
- **`binance-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`binance-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`binance-pp-cli teach-pattern`** - Install a query/resource template up front
- **`binance-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `BINANCE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `binance-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
binance-pp-cli agg-trades --symbol BNBUSDT

# JSON for scripting and agents
binance-pp-cli agg-trades --symbol BNBUSDT --json
# Filter to specific fields
binance-pp-cli agg-trades --symbol BNBUSDT --json --select a,p,q,T

# Dry run — show the request without sending
binance-pp-cli agg-trades --symbol BNBUSDT --dry-run

# Agent mode — JSON + compact + no prompts in one flag
binance-pp-cli agg-trades --symbol BNBUSDT --agent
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
binance-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `binance-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/binance-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\binance-pp-cli\config.toml` on Windows; `--home`, `BINANCE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `BINANCE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `BINANCE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Invalid symbol (exit code 3, Binance code -1121)**
- Use the upper-case pair name, for example `BTCUSDT`, and check it with `binance-pp-cli rules BTCUSDT`

### API-specific
- **HTTP 451 or 403 from Binance** — Keep the default base URL https://data-api.binance.vision; api.binance.com is geo-restricted in some regions
- **HTTP 429 or 418 (rate limited or IP banned)** — Slow down: all-symbol ticker calls cost 80 weight and depth --limit 5000 costs 250 of the 6000 per minute budget
- **Invalid symbol error (-1121)** — Use the concatenated pair name in upper case, for example BTCUSDT, and check it with binance-pp-cli rules BTCUSDT

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**binance-connector-js (@binance/binance-cli)**](https://github.com/binance/binance-connector-js) — JavaScript
- [**python-binance**](https://github.com/sammchardy/python-binance) — Python
- [**ccxt**](https://github.com/ccxt/ccxt) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
