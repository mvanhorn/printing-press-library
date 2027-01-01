# Homebrew CLI

**Homebrew package intelligence without brew: compare, audit Brewfiles, size dependency blast radius, and track install trends from the official formulae.brew.sh data.**

Looks up any formula or cask, its dependencies and install analytics from the public Homebrew JSON API, on macOS, Linux or a CI container with no brew installed. Sync the catalog once and get offline search, reverse dependencies, deprecation lists, Brewfile audits and install-weighted impact reports.

Learn more at [Homebrew](https://brew.sh).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `homebrew-pp-cli` binary and the `pp-homebrew` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install homebrew
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install homebrew --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install homebrew --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install homebrew --agent claude-code
npx -y @mvanhorn/printing-press-library install homebrew --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/cmd/homebrew-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/homebrew-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install homebrew --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-homebrew --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-homebrew --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install homebrew --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/homebrew-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/homebrew/cmd/homebrew-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "homebrew": {
      "command": "homebrew-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`homebrew-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `HOMEBREW_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `HOMEBREW_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export HOMEBREW_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
homebrew-pp-mcp --transport http
```

Set `HOMEBREW_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the CLI is wired up without touching the network
homebrew-pp-cli doctor --dry-run

# Fetch one formula with versions, deps and install analytics
homebrew-pp-cli formula get wget --agent

# Download the full formula and cask catalogs into the local store
homebrew-pp-cli sync

# Compare alternatives before recommending an install
homebrew-pp-cli compare ripgrep the_silver_searcher ack --agent

# Flag deprecated, renamed or vulnerable entries in a Brewfile
homebrew-pp-cli audit --brewfile ./Brewfile

```

## Unique Features

### Choose the right package
- **`compare`** — Pick between alternative packages with versions, installs, dependency weight, deprecation and security findings in one table.

  _Reach for this before recommending a brew install so the pick is justified with numbers._

  ```bash
  homebrew-pp-cli compare ripgrep the_silver_searcher ack --agent
  ```
- **`versions`** — List every name@X version of a formula family with stable version, deprecation and installs.

  _Use it to pick which python@, node@ or postgresql@ to pin._

  ```bash
  homebrew-pp-cli versions python --agent
  ```

### Audit and migrate
- **`audit`** — Check a Brewfile or list of names for deprecated, disabled, renamed, conflicting or vulnerable packages.

  _Use it to vet a Brewfile or CI image; it exits non-zero when it finds problems._

  ```bash
  homebrew-pp-cli audit wget jq --agent
  ```
- **`deprecated`** — List deprecated or disabled formulae and casks with reason, date and replacement, ranked by installs.

  _Use it to find popular packages that are going away and what replaces them._

  ```bash
  homebrew-pp-cli deprecated --disabled --sort installs --agent
  ```
- **`impact`** — Size the blast radius of a library change: transitive dependents ranked by install count.

  _Use it before a library migration or CVE response to see how much real usage is affected._

  ```bash
  homebrew-pp-cli impact openssl@3 --agent
  ```

### Popularity and health
- **`build-failures`** — Rank formulae by build errors per install instead of raw error counts.

  _Use it to find fragile formulae without popular ones dominating the list._

  ```bash
  homebrew-pp-cli build-failures --days 30d --min-installs 500 --agent
  ```
- **`trending`** — Find packages whose recent install rate is rising or falling against the longer window.

  _Use it to spot tools gaining or losing adoption._

  ```bash
  homebrew-pp-cli trending --window 30d --vs 365d --min-installs 1000 --agent
  ```

## Recipes

### Pick a grep replacement

```bash
homebrew-pp-cli compare ripgrep the_silver_searcher ack --agent
```

One row per package with version, installs, dependency count and risk flags.

### Narrow a big formula payload

```bash
homebrew-pp-cli formula get ffmpeg --agent --select name,versions.stable,dependencies,analytics.install.30d
```

Formula JSON is large; select only the fields you need.

### Audit a Brewfile in CI

```bash
homebrew-pp-cli audit --brewfile ./Brewfile --agent
```

Exits 1 when any entry is deprecated, disabled, renamed, unknown, conflicting or has open security findings; add --fail-on-findings=false to always exit 0.

### Plan an openssl migration

```bash
homebrew-pp-cli impact openssl@3 --agent
```

Lists transitive dependents with 30d installs; totals cover all, --limit 0 lists every row.

## Usage

Run `homebrew-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `HOMEBREW_CONFIG_DIR`, `HOMEBREW_DATA_DIR`, `HOMEBREW_STATE_DIR`, or `HOMEBREW_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `HOMEBREW_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export HOMEBREW_HOME=/srv/homebrew
homebrew-pp-cli doctor
```

Under `HOMEBREW_HOME=/srv/homebrew`, the four dirs resolve to `/srv/homebrew/config`, `/srv/homebrew/data`, `/srv/homebrew/state`, and `/srv/homebrew/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:HOMEBREW_HOME = "C:\srv\homebrew"
homebrew-pp-cli doctor
```

Under `$env:HOMEBREW_HOME = "C:\srv\homebrew"`, the four dirs resolve to `C:\srv\homebrew\config`, `C:\srv\homebrew\data`, `C:\srv\homebrew\state`, and `C:\srv\homebrew\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "homebrew": {
      "command": "homebrew-pp-mcp",
      "env": {
        "HOMEBREW_HOME": "/srv/homebrew"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `HOMEBREW_DATA_DIR` overrides an explicit `--home` for that kind. Use `HOMEBREW_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `HOMEBREW_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `homebrew-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `homebrew-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `homebrew-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `HOMEBREW_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `HOMEBREW_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### bottles

Bottle download counts for the top formulae

- **`homebrew-pp-cli bottles`** - GitHub Packages download counts (all time and last 30 days) for the bottles of the 1000 most-installed formulae.

### cask

Look up Homebrew/cask casks

- **`homebrew-pp-cli cask get`** - brew info --json=v2 output for a single cask plus install analytics and generation date.
- **`homebrew-pp-cli cask list`** - Full brew info --json=v2 output for every current Homebrew/cask cask (large, about 20 MB).

### formula

Look up Homebrew/core formulae

- **`homebrew-pp-cli formula get`** - brew info --json output for a single Homebrew/core formula plus 30/90/365-day install analytics and generation date.
- **`homebrew-pp-cli formula list`** - Full brew info --json output for every current Homebrew/core formula (large, about 30 MB). Prefer sync then search for offline use.

### rankings

Install, install-on-request, cask-install and build-error analytics rankings

- **`homebrew-pp-cli rankings casks`** - Cask install analytics grouped by cask token
- **`homebrew-pp-cli rankings formulae`** - Homebrew/core formula analytics for a category over a window, grouped by formula name (includes option variants like --HEAD).
- **`homebrew-pp-cli rankings top`** - All analytics events for a category over 30, 90 or 365 days, ordered by count. Data source for brew info --analytics.

### security

Open security findings for current formulae

- **`homebrew-pp-cli security`** - Advisory findings attached to current formula versions, with open/patched/fixed counts and severity breakdown per formula.


### audit


- **`homebrew-pp-cli audit`** - Check a Brewfile or list of names for deprecated, disabled, renamed, conflicting or vulnerable packages.


### build-failures


- **`homebrew-pp-cli build-failures`** - Rank formulae by build errors per install instead of raw error counts.


### compare


- **`homebrew-pp-cli compare`** - Pick between alternative packages with versions, installs, dependency weight, deprecation and security findings in one table.


### deprecated


- **`homebrew-pp-cli deprecated`** - List every deprecated or disabled formula and cask with reason, date and replacement, ranked by installs.


### impact


- **`homebrew-pp-cli impact`** - Size the blast radius of a library change: every transitive dependent with its install count.


### trending


- **`homebrew-pp-cli trending`** - Find packages whose recent install rate is rising or falling against the longer window.


### versions


- **`homebrew-pp-cli versions`** - List every name@X version of a formula family with stable version, deprecation and installs.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`homebrew-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`homebrew-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`homebrew-pp-cli learnings list`** - Inspect taught rows
- **`homebrew-pp-cli learnings forget <query>`** - Undo a teach
- **`homebrew-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`homebrew-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`homebrew-pp-cli teach-pattern`** - Install a query/resource template up front
- **`homebrew-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `HOMEBREW_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `homebrew-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
homebrew-pp-cli cask list

# JSON for scripting and agents
homebrew-pp-cli cask list --json
# Filter to specific fields
homebrew-pp-cli cask list --json --select analytics,auto_updates,caveats

# Dry run — show the request without sending
homebrew-pp-cli cask list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
homebrew-pp-cli cask list --agent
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

Exit codes: `0` success, `1` audit found problems, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
homebrew-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `homebrew-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/homebrew-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\homebrew-pp-cli\config.toml` on Windows; `--home`, `HOMEBREW_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `HOMEBREW_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `HOMEBREW_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Catalog commands are slow on every run** — Run homebrew-pp-cli sync once; later runs read the local copy instead of downloading about 50 MB
- **formula get returns not found** — Use the current name; run homebrew-pp-cli search <term> to find renamed or aliased packages
- **audit exits 1** — Exit 1 means it found problems; read the results, or pass --fail-on-findings=false to always exit 0

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**brew-mcp**](https://github.com/nagypeterjob/brew-mcp) — Go (1 stars)
- [**homebrew-mcp**](https://github.com/ihiteshgupta/homebrew-mcp) — Python
- [**homebrew-package-lookup**](https://github.com/timmKal01/homebrew-package-lookup) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
