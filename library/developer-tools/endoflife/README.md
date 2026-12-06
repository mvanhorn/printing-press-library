# endoflife.date CLI

**End-of-life dates for hundreds of products, plus stack-wide EOL checks, an upcoming-EOL radar and upgrade planning from one full-dataset request.**

Every endoflife.date endpoint as a command, plus portfolio commands that answer from a single download of the full dataset. Check a whole stack with stack check, see what goes EOL soon with upcoming, and pick a target version with upgrade-path.

Learn more at [endoflife.date](https://github.com/endoflife-date/endoflife.date).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `endoflife-pp-cli` binary and the `pp-endoflife` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install endoflife
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install endoflife --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install endoflife --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install endoflife --agent claude-code
npx -y @mvanhorn/printing-press-library install endoflife --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/endoflife/cmd/endoflife-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/endoflife-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install endoflife --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-endoflife --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-endoflife --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install endoflife --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/endoflife-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/endoflife/cmd/endoflife-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "endoflife": {
      "command": "endoflife-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`endoflife-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `ENDOFLIFE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `ENDOFLIFE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export ENDOFLIFE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
endoflife-pp-mcp --transport http
```

Set `ENDOFLIFE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirm the CLI is installed; no key is needed.
endoflife-pp-cli doctor --dry-run

# Look up one product's release cycles.
endoflife-pp-cli products product python --agent --select result.releases.name,result.releases.eolFrom,result.releases.isMaintained

# Check the versions you run for EOL risk.
endoflife-pp-cli stack check python@3.9 nodejs@18 postgresql@13

# See everything reaching end-of-life in the next six months.
endoflife-pp-cli upcoming --days 180

```

## Unique Features

### Portfolio EOL risk
- **`stack check`** — Check a whole list of product@version pairs for end-of-life risk in one call, with CI-friendly exit codes.

  _Reach for this when asked whether the versions a project runs are still supported._

  ```bash
  endoflife-pp-cli stack check python@3.12 nodejs@22 postgresql@16 --warn-days 90 --agent
  ```
- **`upcoming`** — List every release cycle reaching end-of-life (or end of active or extended support) in the next N days.

  _Use for 'what goes EOL soon' questions across many products at once._

  ```bash
  endoflife-pp-cli upcoming --days 180 --category database --agent
  ```
- **`resolve`** — Turn a purl, CPE or repology id into the endoflife.date product, release cycle and support status.

  _Use when the input comes from an SBOM or package URL rather than a product name._

  ```bash
  endoflife-pp-cli resolve pkg:npm/react@17.0.2 --agent
  ```

### Upgrade planning
- **`upgrade-path`** — Rank the newer supported cycles of a product by remaining support runway, preferring LTS.

  _Use when asked which version to upgrade to._

  ```bash
  endoflife-pp-cli upgrade-path nodejs@18 --lts-only --agent
  ```
- **`compare`** — Show support windows side by side for cycles of one product or across products.

  _Use to contrast support windows rather than reading separate release tables._

  ```bash
  endoflife-pp-cli compare postgresql@13 postgresql@16 mysql@8.0 --agent
  ```
- **`fresh`** — List new release cycles and patch releases from the last N days across every product.

  _Use for 'what shipped recently' questions across many products._

  ```bash
  endoflife-pp-cli fresh --days 14 --category lang --agent
  ```

## Recipes

### Gate CI on EOL runtimes

```bash
endoflife-pp-cli stack check python@3.11 nodejs@20 --warn-days 90 --fail-on warn
```

Exits 1 when any pair is past end-of-life or within 90 days of it; drop --fail-on warn to fail only on end-of-life.

### Narrow a product to its support dates

```bash
endoflife-pp-cli products product nodejs --agent --select result.releases.name,result.releases.eolFrom,result.releases.isLts
```

Keeps only cycle names, EOL dates and LTS flags from a large response.

### Database EOL radar

```bash
endoflife-pp-cli upcoming --days 365 --category database
```

Lists every database cycle reaching end-of-life within a year.

### Pick an upgrade target

```bash
endoflife-pp-cli upgrade-path postgresql@13
```

Ranks newer supported PostgreSQL cycles by remaining runway.

## Usage

Run `endoflife-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `ENDOFLIFE_CONFIG_DIR`, `ENDOFLIFE_DATA_DIR`, `ENDOFLIFE_STATE_DIR`, or `ENDOFLIFE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `ENDOFLIFE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export ENDOFLIFE_HOME=/srv/endoflife
endoflife-pp-cli doctor
```

Under `ENDOFLIFE_HOME=/srv/endoflife`, the four dirs resolve to `/srv/endoflife/config`, `/srv/endoflife/data`, `/srv/endoflife/state`, and `/srv/endoflife/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:ENDOFLIFE_HOME = "C:\srv\endoflife"
endoflife-pp-cli doctor
```

Under `$env:ENDOFLIFE_HOME = "C:\srv\endoflife"`, the four dirs resolve to `C:\srv\endoflife\config`, `C:\srv\endoflife\data`, `C:\srv\endoflife\state`, and `C:\srv\endoflife\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "endoflife": {
      "command": "endoflife-pp-mcp",
      "env": {
        "ENDOFLIFE_HOME": "/srv/endoflife"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `ENDOFLIFE_DATA_DIR` overrides an explicit `--home` for that kind. Use `ENDOFLIFE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `ENDOFLIFE_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `endoflife-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `endoflife-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `endoflife-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `ENDOFLIFE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `ENDOFLIFE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### categories

Query for products by category.

- **`endoflife-pp-cli categories categories`** - List all endoflife.date categories.
- **`endoflife-pp-cli categories products-category`** - List all the products referenced on endoflife.date for the given category. Only a summary of each product is returned by this endpoint.

### identifiers

Query for products by identifiers.

- **`endoflife-pp-cli identifiers by-type`** - List all identifiers referenced on endoflife.date for the given identifier type. Each identifier reference its related product.
- **`endoflife-pp-cli identifiers types`** - List all identifier types, such as a purl, known in endoflife.date.

### products

Query for all products.

- **`endoflife-pp-cli products full`** - List all the products referenced on endoflife.date, with all their details. The full products data is returned by this endpoint, making the result a dump of nearly all endoflife.date data. Preferably, use the /products endpoint to get a summary of the products and reduce the amount of data transferred.
- **`endoflife-pp-cli products product`** - Get the given product data. This endpoint is returning all endoflife.date knows about the product, including release cycles data.
- **`endoflife-pp-cli products releases product`** - Get a single release cycle of a product.
- **`endoflife-pp-cli products releases product-latest`** - Get the latest release cycle of a product.
- **`endoflife-pp-cli products products`** - List all the products referenced on endoflife.date. Only a summary of each product is returned by this endpoint.

### tags

Query for products by tags.

- **`endoflife-pp-cli tags products`** - List all the products referenced on endoflife.date for the given tag. Only a summary of each product is returned by this endpoint.
- **`endoflife-pp-cli tags tags`** - List all endoflife.date tags.


### compare


- **`endoflife-pp-cli compare`** - Show support windows side by side for cycles of one product or across products.


### fresh


- **`endoflife-pp-cli fresh`** - List new release cycles and patch releases from the last N days across every product.


### resolve


- **`endoflife-pp-cli resolve`** - Turn a purl, CPE or repology id into the endoflife.date product, release cycle and support status.


### stack


- **`endoflife-pp-cli stack check`** - Check a whole list of product@version pairs for end-of-life risk in one call, with CI-friendly exit codes.


### upcoming


- **`endoflife-pp-cli upcoming`** - List every release cycle reaching end-of-life (or end of active or extended support) in the next N days.


### upgrade-path


- **`endoflife-pp-cli upgrade-path`** - Rank the newer supported cycles of a product by remaining support runway, preferring LTS.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`endoflife-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`endoflife-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`endoflife-pp-cli learnings list`** - Inspect taught rows
- **`endoflife-pp-cli learnings forget <query>`** - Undo a teach
- **`endoflife-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`endoflife-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`endoflife-pp-cli teach-pattern`** - Install a query/resource template up front
- **`endoflife-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `ENDOFLIFE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `endoflife-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
endoflife-pp-cli categories categories

# JSON for scripting and agents
endoflife-pp-cli categories categories --json
# Filter to specific fields
endoflife-pp-cli categories categories --json --select generated_at,result,schema_version

# Dry run — show the request without sending
endoflife-pp-cli categories categories --dry-run

# Agent mode — JSON + compact + no prompts in one flag
endoflife-pp-cli categories categories --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `1` `stack check` threshold met (`--fail-on`), `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
endoflife-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `endoflife-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/endoflife-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\endoflife-pp-cli\config.toml` on Windows; `--home`, `ENDOFLIFE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `ENDOFLIFE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `ENDOFLIFE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `endoflife-pp-cli products products` to see available product slugs

### API-specific
- **Portfolio commands show slightly old data right after an upstream update** — Responses are cached for 5 minutes; add --no-cache to fetch the dataset again.
- **stack check reports a product as unknown** — Use the endoflife.date product slug from endoflife-pp-cli products products, e.g. nodejs not node.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**norwegianblue**](https://github.com/hugovk/norwegianblue) — Python
- [**endoflife-mcp**](https://github.com/brianprost/endoflife-mcp) — TypeScript
- [**mcp-server-endoflife**](https://github.com/ducthinh993/mcp-server-endoflife) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
