# Figshare CLI

**Search Figshare's public research outputs, resolve DOIs, and audit files, versions and licenses without an account.**

Keyless reads of Figshare's public articles, collections, projects, categories, licenses and item types, plus compound commands the API does not offer: doi resolves a DOI to its files, manifest inventories a whole collection, diff-versions shows what changed, verify checks local md5s, and cite exports citations.

Learn more at [Figshare](https://support.figshare.com/support/home).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `figshare-pp-cli` binary and the `pp-figshare` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install figshare
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install figshare --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install figshare --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install figshare --agent claude-code
npx -y @mvanhorn/printing-press-library install figshare --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/other/figshare/cmd/figshare-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/figshare-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install figshare --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-figshare --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-figshare --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install figshare --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/figshare-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/other/figshare/cmd/figshare-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "figshare": {
      "command": "figshare-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`figshare-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `FIGSHARE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `FIGSHARE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export FIGSHARE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
figshare-pp-mcp --transport http
```

Set `FIGSHARE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or token needed. The CLI only uses Figshare's public read endpoints. Account, upload and download endpoints are intentionally not included.

## Quick Start

```bash
# Confirm the CLI is installed; no credentials are needed.
figshare-pp-cli doctor --dry-run

# Find datasets on a topic by item-type name.
figshare-pp-cli find "climate" --item-type dataset --limit 5

# Resolve a DOI to its record, license and files.
figshare-pp-cli doi 10.6084/m9.figshare.33458047.v1

# List files with sizes and md5 checksums.
figshare-pp-cli manifest article 33458047

```

## Unique Features

### Reproducibility checks
- **`manifest`** — Every file in an article, collection or project with size, md5 and totals in one table.

  _Reach for this before scripting a loop over collection articles to inventory files._

  ```bash
  figshare-pp-cli manifest article 33458047 --agent
  ```
- **`doi`** — Turn a DOI into the Figshare record, its license and its files in one call.

  _Use when a paper or grant report gives you a DOI and you need what is actually deposited._

  ```bash
  figshare-pp-cli doi 10.6084/m9.figshare.33458047.v1 --agent
  ```
- **`diff-versions`** — See which files and metadata changed between two versions of an article.

  _Use when a cited dataset version might differ from the latest deposit._

  ```bash
  figshare-pp-cli diff-versions 33458047 --agent
  ```
- **`verify`** — Check a local folder against the deposit's md5 checksums (CLI-only, not exposed over MCP). Files with no published checksum report unverified and fail `--fail-on-mismatch` unless `--allow-unverified` is set.

  _Use after downloading a dataset to prove the local copy matches the deposit._

  ```bash
  figshare-pp-cli verify 33458047 --dir . --agent
  ```

### Discovery
- **`find`** — Search by category and item-type names instead of numeric IDs.

  _Use for filtered topic sweeps without looking up category IDs first._

  ```bash
  figshare-pp-cli find "soil nitrogen" --item-type dataset --since 2025-01-01 --agent
  ```
- **`reuse-check`** — Audit licenses, embargoes and confidentiality across a collection or project; exits 6 on violations when --fail is set.

  _Use before redistributing data from a collection._

  ```bash
  figshare-pp-cli reuse-check collection 8887841 --require "CC BY 4.0,CC0" --agent
  ```
- **`cite`** — BibTeX, RIS, APA or CSL-JSON citations for one or many articles or DOIs.

  _Use when you need to cite datasets found on Figshare._

  ```bash
  figshare-pp-cli cite 33458047 --format bibtex
  ```

## Recipes

### Narrow a large article record

```bash
figshare-pp-cli articles details 33458047 --agent --select id,title,doi,version,files.name,files.size
```

Article detail is large; --select keeps only the fields an agent needs.

### Inventory a collection

```bash
figshare-pp-cli manifest collection 8887841 --csv
```

One CSV row per file across every article in the collection.

### What changed since the cited version

```bash
figshare-pp-cli diff-versions 33458047 --from 1
```

Compares version 1 with the latest version.

### Cite a dataset

```bash
figshare-pp-cli cite 10.6084/m9.figshare.33458047.v1 --format bibtex
```

A BibTeX entry built from the article metadata (raw text in a terminal; piped or with --agent it is the citation field of a JSON array).

## Usage

Run `figshare-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `FIGSHARE_CONFIG_DIR`, `FIGSHARE_DATA_DIR`, `FIGSHARE_STATE_DIR`, or `FIGSHARE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `FIGSHARE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export FIGSHARE_HOME=/srv/figshare
figshare-pp-cli doctor
```

Under `FIGSHARE_HOME=/srv/figshare`, the four dirs resolve to `/srv/figshare/config`, `/srv/figshare/data`, `/srv/figshare/state`, and `/srv/figshare/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:FIGSHARE_HOME = "C:\srv\figshare"
figshare-pp-cli doctor
```

Under `$env:FIGSHARE_HOME = "C:\srv\figshare"`, the four dirs resolve to `C:\srv\figshare\config`, `C:\srv\figshare\data`, `C:\srv\figshare\state`, and `C:\srv\figshare\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "figshare": {
      "command": "figshare-pp-mcp",
      "env": {
        "FIGSHARE_HOME": "/srv/figshare"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `FIGSHARE_DATA_DIR` overrides an explicit `--home` for that kind. Use `FIGSHARE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `FIGSHARE_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `figshare-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `figshare-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `figshare-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `FIGSHARE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `FIGSHARE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### articles

List and read articles

- **`figshare-pp-cli articles details`** - View article details
- **`figshare-pp-cli articles list`** - Returns a list of public articles
- **`figshare-pp-cli articles search`** - Returns a list of public articles, filtered by the search parameters

### categories

List and read categories

- **`figshare-pp-cli categories`** - Returns a list of public categories

### collections

List and read collections

- **`figshare-pp-cli collections details`** - Collection details
- **`figshare-pp-cli collections list`** - Returns a list of public collections
- **`figshare-pp-cli collections search`** - Returns a list of public collections

### item-types

List and read item types

- **`figshare-pp-cli item-types`** - Returns the list of Item Types of the requested group. Returns the item types available on Figshare.

### licenses

List and read licenses

- **`figshare-pp-cli licenses`** - Returns a list of public licenses

### projects

List and read projects

- **`figshare-pp-cli projects details`** - View a project
- **`figshare-pp-cli projects list`** - Returns a list of public projects
- **`figshare-pp-cli projects search`** - Returns a list of public projects


### cite


- **`figshare-pp-cli cite`** - BibTeX, RIS, APA or CSL-JSON citations for one or many articles or DOIs.


### diff-versions


- **`figshare-pp-cli diff-versions`** - See which files and metadata changed between two versions of an article.


### doi


- **`figshare-pp-cli doi`** - Turn a DOI into the Figshare record, its license and its files in one call.


### find


- **`figshare-pp-cli find`** - Search by category and item-type names instead of numeric IDs.


### manifest


- **`figshare-pp-cli manifest`** - Every file in an article, collection or project with size, md5 and totals in one table.


### reuse-check


- **`figshare-pp-cli reuse-check`** - Audit licenses, embargoes and confidentiality across a collection or project; exits 6 on violations when --fail is set.


### verify


- **`figshare-pp-cli verify`** - Check a local folder against the deposit's md5 checksums (CLI-only, not exposed over MCP).




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`figshare-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`figshare-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`figshare-pp-cli learnings list`** - Inspect taught rows
- **`figshare-pp-cli learnings forget <query>`** - Undo a teach
- **`figshare-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`figshare-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`figshare-pp-cli teach-pattern`** - Install a query/resource template up front
- **`figshare-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `FIGSHARE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `figshare-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
figshare-pp-cli articles list

# JSON for scripting and agents
figshare-pp-cli articles list --json
# Filter to specific fields
figshare-pp-cli articles list --json --select created_date,defined_type,defined_type_name

# Dry run — show the request without sending
figshare-pp-cli articles list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
figshare-pp-cli articles list --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `6` verification or policy failure (`verify --fail-on-mismatch`, `reuse-check --fail`), `7` rate limited or blocked, `10` config error.

## Health Check

```bash
figshare-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `figshare-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/figshare-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\figshare-pp-cli\config.toml` on Windows; `--home`, `FIGSHARE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `FIGSHARE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `FIGSHARE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 404 for an article ID** — The item is private, deleted, or the ID is a file ID; check with figshare-pp-cli doi <doi>.
- **Search titles contain <b> tags** — Use figshare-pp-cli find, which strips highlight markup.
- **Category name is ambiguous** — Run figshare-pp-cli find --list-categories <text> and pass the exact name or numeric ID.
- **License shows unknown or empty** — Figshare's public API currently omits license for many items; check the item page URL from figshare-pp-cli doi <id>.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**pyfigshare**](https://github.com/DingWB/pyfigshare) — Python
- [**figshare-client**](https://github.com/cthoyt/figshare-client) — Python
- [**cognoma/figshare**](https://github.com/cognoma/figshare) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
