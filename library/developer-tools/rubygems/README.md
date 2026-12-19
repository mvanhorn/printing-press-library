# RubyGems CLI

**Every public RubyGems.org read in one keyless CLI, plus gem health, version diffs, lockfile audits and dependent ranking.**

Look up gems, versions, owners, downloads and activity feeds with JSON output and MCP tools, throttled to RubyGems.org's 10 requests per second. On top of the raw API, health, compare, lockfile check and blast-radius answer the questions you would otherwise piece together from five browser tabs.

## Install

The recommended path installs both the `rubygems-pp-cli` binary and the `pp-rubygems` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install rubygems
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install rubygems --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install rubygems --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install rubygems --agent claude-code
npx -y @mvanhorn/printing-press-library install rubygems --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/cmd/rubygems-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/rubygems-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install rubygems --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-rubygems --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-rubygems --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install rubygems --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/rubygems-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/cmd/rubygems-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "rubygems": {
      "command": "rubygems-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`rubygems-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `RUBYGEMS_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `RUBYGEMS_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export RUBYGEMS_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
rubygems-pp-mcp --transport http
```

Set `RUBYGEMS_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or API key is needed. Only the public read endpoints are exposed; publishing, yanking and owner management are left to the official gem CLI.

## Quick Start

```bash
# Confirm the CLI is installed and configured
rubygems-pp-cli doctor --dry-run

# Fetch a gem's current version, downloads and links
rubygems-pp-cli gems get rails

# Version history trimmed to the fields you need
rubygems-pp-cli versions list rack --agent --select number,created_at,downloads_count

# One-shot health verdict for a gem
rubygems-pp-cli health rack

# Audit a project's locked gems
rubygems-pp-cli lockfile check Gemfile.lock --limit 50

```

## Unique Features

### Dependency due diligence
- **`health`** — A health summary for one gem: release age, release cadence, downloads, owners, dependents, license, source link and attestation, with risk flags.

  _Reach for this when asked whether a gem is healthy, maintained or risky to adopt._

  ```bash
  rubygems-pp-cli health rack --agent
  ```
- **`compare`** — Diff two versions of a gem: dependency changes, added and removed files, license and Ruby requirement changes, days between releases.

  _Use before an upgrade to see what actually changed between the locked and target versions._

  ```bash
  rubygems-pp-cli compare rack 3.1.8 3.2.0 --agent
  ```
- **`lockfile check`** — Audit every gem in a Gemfile.lock: locked vs latest version, release ages, majors behind and yanked versions.

  _Use to audit a whole Ruby project's dependencies in one call._

  ```bash
  rubygems-pp-cli lockfile check Gemfile.lock --limit 50 --agent
  ```

### Maintainer insight
- **`blast-radius`** — Rank a gem's dependents by downloads (the first --max-scan dependents, default 50) to see who a breaking change or compromise would hit.

  _Use when judging the impact of a release or a security issue in a gem._

  ```bash
  rubygems-pp-cli blast-radius rack --limit 10 --agent
  ```
- **`portfolio`** — A maintainer's gems ranked by staleness or downloads, with portfolio totals.

  _Use to review a maintainer's footprint or find their neglected gems._

  ```bash
  rubygems-pp-cli portfolio qrush --sort downloads --agent
  ```
- **`adoption`** — Share of lifetime downloads per version, minor or major line.

  _Use to decide when a version line can be dropped._

  ```bash
  rubygems-pp-cli adoption rails --by major --agent
  ```

## Recipes

### Is this gem safe to adopt

```bash
rubygems-pp-cli health devise --agent
```

Release age, owners, dependents, attestation and risk flags in one call.

### What changed between two versions

```bash
rubygems-pp-cli compare rack 3.1.8 3.2.0
```

Dependency, file and requirement changes without downloading either gem.

### Slim version history

```bash
rubygems-pp-cli versions list rails --agent --select number,created_at,prerelease
```

Narrow a large version list to the fields an agent needs.

### Who would a breaking change hit

```bash
rubygems-pp-cli blast-radius rack --limit 10
```

Dependents ranked by downloads.

## Usage

Run `rubygems-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `RUBYGEMS_CONFIG_DIR`, `RUBYGEMS_DATA_DIR`, `RUBYGEMS_STATE_DIR`, or `RUBYGEMS_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `RUBYGEMS_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export RUBYGEMS_HOME=/srv/rubygems
rubygems-pp-cli doctor
```

Under `RUBYGEMS_HOME=/srv/rubygems`, the four dirs resolve to `/srv/rubygems/config`, `/srv/rubygems/data`, `/srv/rubygems/state`, and `/srv/rubygems/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:RUBYGEMS_HOME = "C:\srv\rubygems"
rubygems-pp-cli doctor
```

Under `$env:RUBYGEMS_HOME = "C:\srv\rubygems"`, the four dirs resolve to `C:\srv\rubygems\config`, `C:\srv\rubygems\data`, `C:\srv\rubygems\state`, and `C:\srv\rubygems\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "rubygems": {
      "command": "rubygems-pp-mcp",
      "env": {
        "RUBYGEMS_HOME": "/srv/rubygems"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `RUBYGEMS_DATA_DIR` overrides an explicit `--home` for that kind. Use `RUBYGEMS_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `RUBYGEMS_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `rubygems-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `rubygems-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `rubygems-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `RUBYGEMS_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `RUBYGEMS_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### activity

Registry activity feeds: newest gems and just-updated gems

- **`rubygems-pp-cli activity just-updated`** - The 50 most recently updated gems
- **`rubygems-pp-cli activity latest`** - The 50 gems most recently added to RubyGems.org

### attestations

Sigstore attestations published for a gem version

- **`rubygems-pp-cli attestations <gem> <number>`** - Get the attestations recorded for one gem version (empty list when none)

### downloads

Download counters for the whole registry and for single gem versions

- **`rubygems-pp-cli downloads total`** - Total downloads across every gem on RubyGems.org
- **`rubygems-pp-cli downloads version`** - Download counts for one gem version and for the gem overall

### gems

Look up gems: metadata, search, autocomplete, reverse dependencies and owners

- **`rubygems-pp-cli gems autocomplete`** - Autocomplete gem names from a prefix
- **`rubygems-pp-cli gems get`** - Get metadata for a gem (latest version, downloads, licenses, links, dependencies)
- **`rubygems-pp-cli gems owners`** - List the owners of a gem
- **`rubygems-pp-cli gems reverse-dependencies`** - List names of gems that depend on this gem
- **`rubygems-pp-cli gems search`** - Search gems by name or summary (30 results per page)

### owners

Gems published by a RubyGems.org user

- **`rubygems-pp-cli owners <handle>`** - List gems owned by a user handle or numeric user id

### profiles

Public RubyGems.org user profiles

- **`rubygems-pp-cli profiles <handle>`** - Get a user's public profile by handle or numeric id

### versions

Gem versions: history, latest, single-version detail, file contents and release windows

- **`rubygems-pp-cli versions contents`** - List the files packaged in one version of a gem
- **`rubygems-pp-cli versions get`** - Get full metadata for one version of a gem
- **`rubygems-pp-cli versions latest`** - Get the latest version number of a gem
- **`rubygems-pp-cli versions list`** - List every published version of a gem, newest first
- **`rubygems-pp-cli versions timeframe`** - List gem versions released between two timestamps (window up to 7 days)


### adoption


- **`rubygems-pp-cli adoption`** - Share of lifetime downloads per version, minor or major line.


### blast-radius


- **`rubygems-pp-cli blast-radius`** - Rank a gem's dependents by downloads (the first --max-scan dependents, default 50) to see who a breaking change or compromise would hit.


### compare


- **`rubygems-pp-cli compare`** - Diff two versions of a gem: dependency changes, added and removed files, license and Ruby requirement changes, days between releases.


### health


- **`rubygems-pp-cli health`** - A health summary for one gem: release age, release cadence, downloads, owners, dependents, license, source link and attestation, with risk flags.


### lockfile


- **`rubygems-pp-cli lockfile check`** - Audit every gem in a Gemfile.lock: locked vs latest version, release ages, majors behind and yanked versions.


### portfolio


- **`rubygems-pp-cli portfolio`** - A maintainer's gems ranked by staleness or downloads, with portfolio totals.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`rubygems-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`rubygems-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`rubygems-pp-cli learnings list`** - Inspect taught rows
- **`rubygems-pp-cli learnings forget <query>`** - Undo a teach
- **`rubygems-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`rubygems-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`rubygems-pp-cli teach-pattern`** - Install a query/resource template up front
- **`rubygems-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `RUBYGEMS_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `rubygems-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
rubygems-pp-cli versions list rack

# JSON for scripting and agents
rubygems-pp-cli versions list rack --json
# Filter to specific fields
rubygems-pp-cli versions list rack --json --select number,created_at

# Dry run — show the request without sending
rubygems-pp-cli versions list rack --dry-run

# Agent mode — JSON + compact + no prompts in one flag
rubygems-pp-cli versions list rack --agent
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

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
rubygems-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `rubygems-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/rubygems-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\rubygems-pp-cli\config.toml` on Windows; `--home`, `RUBYGEMS_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `RUBYGEMS_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `RUBYGEMS_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the gem name with `rubygems-pp-cli gems autocomplete <prefix>` or the versions with `rubygems-pp-cli versions list <gem>`

### API-specific
- **HTTP 429 Too Many Requests** — RubyGems.org allows 10 requests per second; lower --limit on lockfile check or --max-scan on blast-radius and retry
- **HTTP 404 for a gem or version** — Check the exact gem name with rubygems-pp-cli gems autocomplete <prefix> and the version with rubygems-pp-cli versions list <gem>

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**gems**](https://github.com/rubygems/gems) — Ruby
- [**rubygems (gem CLI)**](https://github.com/rubygems/rubygems) — Ruby

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
