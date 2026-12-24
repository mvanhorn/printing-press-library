# DEX Screener CLI

**DEX Screener pairs, tokens, boosts and takeovers from the terminal, with best-pool pricing, red-flag checks and local snapshot history.**

Every public DEX Screener endpoint as a read-only command, paced to one request per second, inside the documented 60 and 300 requests-per-minute limits. On top: best-pool picks the deepest pool for a token, price boards many tokens at once, fresh enriches the promoted-token feeds, vet flags paid promotion and thin liquidity, and snapshot keeps local history.

## Install

The recommended path installs both the `dexscreener-pp-cli` binary and the `pp-dexscreener` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install dexscreener
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install dexscreener --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install dexscreener --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install dexscreener --agent claude-code
npx -y @mvanhorn/printing-press-library install dexscreener --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/payments/dexscreener/cmd/dexscreener-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/dexscreener-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install dexscreener --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-dexscreener --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-dexscreener --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install dexscreener --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/dexscreener-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/payments/dexscreener/cmd/dexscreener-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "dexscreener": {
      "command": "dexscreener-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`dexscreener-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `DEXSCREENER_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `DEXSCREENER_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export DEXSCREENER_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
dexscreener-pp-mcp --transport http
```

Set `DEXSCREENER_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the CLI is installed; no key needed
dexscreener-pp-cli doctor --dry-run

# Find liquid WETH pairs
dexscreener-pp-cli screen WETH --min-liquidity 100000

# Pick the deepest pool for JUP
dexscreener-pp-cli best-pool solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN

# Red flags and paid promotion for one token
dexscreener-pp-cli vet solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN

```

## Unique Features

### Market answers in one call
- **`best-pool`** — Find the deepest pool for a token and see how far other pools' prices drift from it.

  _Reach for this when you need one trustworthy price or pool for a token instead of a dust pool._

  ```bash
  dexscreener-pp-cli best-pool solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --agent
  ```
- **`price`** — Price a list of tokens in one table; up to 10 tokens are priced from their deepest pool.

  _Use it for a watchlist or portfolio price check without writing batching code._

  ```bash
  dexscreener-pp-cli price solana So11111111111111111111111111111111111111112,JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --agent
  ```
- **`vet`** — Get red flags and paid-promotion history for one token in one command.

  _Use it before buying, listing or writing about a token._

  ```bash
  dexscreener-pp-cli vet solana JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --agent
  ```

### Discovery
- **`screen`** — Search pairs and keep only those above liquidity, volume, age or buy-ratio thresholds.

  _Use it to cut a noisy search down to tradeable pairs._

  ```bash
  dexscreener-pp-cli screen WETH --min-liquidity 100000 --sort volume --agent
  ```
- **`fresh`** — See boosted, profiled, takeover and advertised tokens with their liquidity, age and momentum.

  _Use it to triage what DEX Screener is surfacing right now._

  ```bash
  dexscreener-pp-cli fresh --chain solana --min-liquidity 10000 --agent
  ```

### Local history
- **`snapshot`** — Record pair state locally and see what changed since the last snapshot.

  _Use it on a schedule to see price and liquidity moves for pairs you hold._

  ```bash
  dexscreener-pp-cli snapshot solana HktfL7iwGKT5QHjywQkcDnZXScoh811k7akrMZJkCcEF --diff --agent
  ```

## Recipes

### Narrow screen output to a few fields

```bash
dexscreener-pp-cli screen WETH --agent --select pairs.chainId,pairs.pairAddress,pairs.priceUsd,pairs.liquidityUsd
```

Search responses are large; select only the fields you need.

### Price a watchlist

```bash
dexscreener-pp-cli price solana So11111111111111111111111111111111111111112,JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN --agent
```

Each token priced from its deepest pool.

### Triage promoted tokens

```bash
dexscreener-pp-cli fresh --chain solana --min-liquidity 10000 --agent
```

Boosts, profiles, takeovers and ads with market data.

## Usage

Run `dexscreener-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `DEXSCREENER_CONFIG_DIR`, `DEXSCREENER_DATA_DIR`, `DEXSCREENER_STATE_DIR`, or `DEXSCREENER_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `DEXSCREENER_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export DEXSCREENER_HOME=/srv/dexscreener
dexscreener-pp-cli doctor
```

Under `DEXSCREENER_HOME=/srv/dexscreener`, the four dirs resolve to `/srv/dexscreener/config`, `/srv/dexscreener/data`, `/srv/dexscreener/state`, and `/srv/dexscreener/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:DEXSCREENER_HOME = "C:\srv\dexscreener"
dexscreener-pp-cli doctor
```

Under `$env:DEXSCREENER_HOME = "C:\srv\dexscreener"`, the four dirs resolve to `C:\srv\dexscreener\config`, `C:\srv\dexscreener\data`, `C:\srv\dexscreener\state`, and `C:\srv\dexscreener\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "dexscreener": {
      "command": "dexscreener-pp-mcp",
      "env": {
        "DEXSCREENER_HOME": "/srv/dexscreener"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `DEXSCREENER_DATA_DIR` overrides an explicit `--home` for that kind. Use `DEXSCREENER_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `DEXSCREENER_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `dexscreener-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for 60 seconds under `http/` in the cache directory, matching the API's own cache-control max-age. The market commands (best-pool, price, screen, fresh, vet, snapshot) always bypass that cache. The learn journal lives under `learn/` in the state directory. `dexscreener-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `dexscreener-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `DEXSCREENER_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `DEXSCREENER_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### ads

Read the latest ads

- **`dexscreener-pp-cli ads`** - Get the latest ads (rate-limit 60 requests per minute)

### community-takeovers

Read the latest community takeovers

- **`dexscreener-pp-cli community-takeovers`** - Get the latest token community takeovers (rate-limit 60 requests per minute)

### metas

Read trending metas and meta details

- **`dexscreener-pp-cli metas get`** - Get meta information for a given slug (rate-limit 60 requests per minute)
- **`dexscreener-pp-cli metas list-trending`** - Get trending metas (rate-limit 60 requests per minute)

### orders

Read paid orders for a token

- **`dexscreener-pp-cli orders <chainId> <tokenAddress>`** - Check orders paid for of token (rate-limit 60 requests per minute)

### pairs

Get pairs by address and search pairs

- **`dexscreener-pp-cli pairs get`** - Get one or multiple pairs by chain and pair address (rate-limit 300 requests per minute)
- **`dexscreener-pp-cli pairs search`** - Search for pairs matching query (rate-limit 300 requests per minute)

### token-boosts

Read the latest and top token boosts

- **`dexscreener-pp-cli token-boosts list-latest`** - Get the latest boosted tokens (rate-limit 60 requests per minute)
- **`dexscreener-pp-cli token-boosts list-top`** - Get the tokens with most active boosts (rate-limit 60 requests per minute)

### token-pairs

Read every pool for a token

- **`dexscreener-pp-cli token-pairs <chainId> <tokenAddress>`** - Get the pools of a given token address (rate-limit 300 requests per minute)

### token-profiles

Read the latest and recently updated token profiles

- **`dexscreener-pp-cli token-profiles list-latest`** - Get the latest token profiles (rate-limit 60 requests per minute)
- **`dexscreener-pp-cli token-profiles list-recent-updates`** - Get recently updated token profiles (rate-limit 60 requests per minute)

### tokens

Read pairs for up to 30 tokens

- **`dexscreener-pp-cli tokens <chainId> <tokenAddresses>`** - Get one or multiple pairs by token address (rate-limit 300 requests per minute)


### best-pool


- **`dexscreener-pp-cli best-pool`** - Find the deepest pool for a token and see how far other pools' prices drift from it.


### fresh


- **`dexscreener-pp-cli fresh`** - See boosted, profiled, takeover and advertised tokens with their liquidity, age and momentum.


### price


- **`dexscreener-pp-cli price`** - Price any number of tokens in one table, each from its deepest pool.


### screen


- **`dexscreener-pp-cli screen`** - Search pairs and keep only those above liquidity, volume, age or buy-ratio thresholds.


### snapshot


- **`dexscreener-pp-cli snapshot`** - Record pair state locally and see what changed since the last snapshot.


### vet


- **`dexscreener-pp-cli vet`** - Get red flags and paid-promotion history for one token in one command.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`dexscreener-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`dexscreener-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`dexscreener-pp-cli learnings list`** - Inspect taught rows
- **`dexscreener-pp-cli learnings forget <query>`** - Undo a teach
- **`dexscreener-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`dexscreener-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`dexscreener-pp-cli teach-pattern`** - Install a query/resource template up front
- **`dexscreener-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `DEXSCREENER_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `dexscreener-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
dexscreener-pp-cli metas get ai

# JSON for scripting and agents
dexscreener-pp-cli metas get ai --json
# Filter to specific fields
dexscreener-pp-cli metas get ai --json --select name,slug,marketCap,liquidity

# Dry run — show the request without sending
dexscreener-pp-cli metas get ai --dry-run

# Agent mode — JSON + compact + no prompts in one flag
dexscreener-pp-cli metas get ai --agent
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
dexscreener-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `dexscreener-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/dexscreener-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\dexscreener-pp-cli\config.toml` on Windows; `--home`, `DEXSCREENER_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `DEXSCREENER_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `DEXSCREENER_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `dexscreener-pp-cli pairs search --q <term>` or `dexscreener-pp-cli token-pairs <chainId> <tokenAddress>` to find valid addresses

### API-specific
- **HTTP 429 Too Many Requests** — The CLI paces every request to 1 per second (60/min, inside both documented limits) by default; wait a minute, or lower --rate-limit if you raised it.
- **Empty result for a pair address** — Check the chain id (solana, ethereum, base, bsc) matches the address; use token-pairs for token addresses.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**mcp-dexscreener**](https://github.com/janswist/mcp-dexscreener) — JavaScript (17 stars)
- [**dexscreener-mcp-server**](https://github.com/opensvm/dexscreener-mcp-server) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
