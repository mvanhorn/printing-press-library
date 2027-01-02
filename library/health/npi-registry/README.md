# NPI Registry CLI

**Look up any US provider by NPI, name, specialty, or location, then check whole rosters, rank name matches, and catch record drift from a local cache.**

A single binary for the CMS NPPES NPI Registry that turns its 200-with-errors responses into real exit codes. Beyond search and lookup it validates check digits offline, runs paced roster checks (roster check), ranks name matches (providers match), audits licenses (providers licenses), and diffs cached records against the live registry (providers diff).

Learn more at [NPI Registry](https://npiregistry.cms.hhs.gov/).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `npi-registry-pp-cli` binary and the `pp-npi-registry` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install npi-registry
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install npi-registry --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install npi-registry --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install npi-registry --agent claude-code
npx -y @mvanhorn/printing-press-library install npi-registry --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/npi-registry/cmd/npi-registry-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/npi-registry-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install npi-registry --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-npi-registry --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-npi-registry --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install npi-registry --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/npi-registry-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/npi-registry/cmd/npi-registry-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "npi-registry": {
      "command": "npi-registry-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`npi-registry-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `NPI_REGISTRY_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `NPI_REGISTRY_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export NPI_REGISTRY_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
npi-registry-pp-mcp --transport http
```

Set `NPI_REGISTRY_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or key is needed: the NPI Registry API is public. NPPES limits queries per hour, so the CLI paces itself and batch commands cap how many lookups they make. For bulk work over millions of records, use the monthly NPPES dissemination file instead.

## Quick Start

```bash
# Preview the health check without network access; drop --dry-run to check registry reachability.
npi-registry-pp-cli doctor --dry-run

# Look up one NPI record.
npi-registry-pp-cli providers get 1003000126

# Find cardiologists in Seattle.
npi-registry-pp-cli providers search --taxonomy-description Cardiology --city Seattle --state WA --limit 5

# Check NPI check digits offline before spending API calls.
npi-registry-pp-cli validate 1003000126 1234567890

# Audit taxonomy licenses and states for one provider.
npi-registry-pp-cli providers licenses 1003000126

```

## Unique Features

### Credentialing at scale
- **`roster check`** — Verify a file of NPIs in one pass: check digits, active status, and whether each still matches the expected name and taxonomy.

  _Reach for this when an agent must confirm a list of providers is valid and active before enrollment or claims work._

  ```bash
  npi-registry-pp-cli roster check --npis 1003000126,1234567890 --agent
  ```
- **`providers diff`** — See exactly which fields changed in providers you looked up before: status, names, practice address, phone, taxonomies, licenses.

  _Use it to keep a provider directory current without re-reading every record by hand._

  ```bash
  npi-registry-pp-cli providers diff --older-than 720h --agent
  ```
- **`providers licenses`** — One row per taxonomy with license, state, and primary flag, plus warnings for missing licenses, out-of-state licenses, and bad primary flags.

  _Use it before payer enrollment to catch license and taxonomy problems early._

  ```bash
  npi-registry-pp-cli providers licenses 1003000126 --agent
  ```

### Agent-ready provider resolution
- **`providers match`** — Turn a provider name plus partial context (state, zip, credential, specialty) into a ranked list with a score and the reasons for it.

  _Use it when you need one confident NPI for a person, not a page of near-duplicates._

  ```bash
  npi-registry-pp-cli providers match --name "Ardalan Enkeshafi" --state MD --agent
  ```
- **`officials find`** — Find every organization where a person is the authorized official, with org NPI, AO title, phone, and status.

  _Use it for enrollment, ownership, or fraud checks that start from a person rather than an organization name._

  ```bash
  npi-registry-pp-cli officials find --first Aaron --last Parker --state WA --agent
  ```

## Recipes

### Narrow a big record to what matters

```bash
npi-registry-pp-cli providers get 1003000126 --agent --select number,basic.first_name,basic.last_name,basic.status,taxonomies.desc,taxonomies.primary
```

Records carry nested addresses, taxonomies, and licenses; select only the fields an agent needs.

### Check a list of NPIs

```bash
npi-registry-pp-cli roster check --npis 1003000126,1234567890 --agent
```

Each NPI comes back as match, active, mismatch-name, mismatch-taxonomy, deactivated, not-found, invalid-checkdigit, skipped-max, or error; pass a CSV file instead of --npis to check expected names and taxonomies.

### Resolve a name to one NPI

```bash
npi-registry-pp-cli providers match --name "Ardalan Enkeshafi" --state MD --agent
```

Ranked candidates with a score and reasons; ambiguous is true when the top two tie (add --fail-on-ambiguous to exit 3).

### Find organizations a person is the authorized official for

```bash
npi-registry-pp-cli officials find --first Aaron --last Parker --state WA --agent
```

Lists organizations where this person is the authorized official.

## Usage

Run `npi-registry-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `NPI_REGISTRY_CONFIG_DIR`, `NPI_REGISTRY_DATA_DIR`, `NPI_REGISTRY_STATE_DIR`, or `NPI_REGISTRY_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `NPI_REGISTRY_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export NPI_REGISTRY_HOME=/srv/npi-registry
npi-registry-pp-cli doctor
```

Under `NPI_REGISTRY_HOME=/srv/npi-registry`, the four dirs resolve to `/srv/npi-registry/config`, `/srv/npi-registry/data`, `/srv/npi-registry/state`, and `/srv/npi-registry/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:NPI_REGISTRY_HOME = "C:\srv\npi-registry"
npi-registry-pp-cli doctor
```

Under `$env:NPI_REGISTRY_HOME = "C:\srv\npi-registry"`, the four dirs resolve to `C:\srv\npi-registry\config`, `C:\srv\npi-registry\data`, `C:\srv\npi-registry\state`, and `C:\srv\npi-registry\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "npi-registry": {
      "command": "npi-registry-pp-mcp",
      "env": {
        "NPI_REGISTRY_HOME": "/srv/npi-registry"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `NPI_REGISTRY_DATA_DIR` overrides an explicit `--home` for that kind. Use `NPI_REGISTRY_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `NPI_REGISTRY_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `npi-registry-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `npi-registry-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `npi-registry-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `NPI_REGISTRY_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `NPI_REGISTRY_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### providers

Search and look up NPI records (individual NPI-1 and organization NPI-2 providers)

- **`npi-registry-pp-cli providers get`** - Look up one NPI record by its 10-digit number
- **`npi-registry-pp-cli providers search`** - Search the NPI Registry by name, organization, taxonomy, and location. At least one criterion besides state/enumeration type is required; trailing * wildcards need 2+ characters.
- **`npi-registry-pp-cli providers summary`** - One line per NPI: name, type, status, primary taxonomy, practice location, phone
- **`npi-registry-pp-cli providers flatten`** - Flatten NPI records into rows: one per provider, taxonomy, or address


### officials


- **`npi-registry-pp-cli officials find`** - Find every organization where a person is the authorized official, with org NPI, AO title, phone, and status.


### providers (resolution and audits)


- **`npi-registry-pp-cli providers match`** - Turn a provider name plus partial context (state, zip, credential, specialty) into a ranked list with a score and the reasons for it.

- **`npi-registry-pp-cli providers diff`** - See exactly which fields changed in providers you looked up before: status, names, practice address, phone, taxonomies, licenses.

- **`npi-registry-pp-cli providers licenses`** - One row per taxonomy with license, state, and primary flag, plus warnings for missing licenses, out-of-state licenses, and bad primary flags.


### validate


- **`npi-registry-pp-cli validate`** - Check NPI check digits offline (Luhn over the 80840 prefix); no API call


### roster


- **`npi-registry-pp-cli roster check`** - Verify a file of NPIs in one pass: check digits, active status, and whether each still matches the expected name and taxonomy.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`npi-registry-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`npi-registry-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`npi-registry-pp-cli learnings list`** - Inspect taught rows
- **`npi-registry-pp-cli learnings forget <query>`** - Undo a teach
- **`npi-registry-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`npi-registry-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`npi-registry-pp-cli teach-pattern`** - Install a query/resource template up front
- **`npi-registry-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `NPI_REGISTRY_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `npi-registry-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
npi-registry-pp-cli providers get 1003000126

# JSON for scripting and agents
npi-registry-pp-cli providers get 1003000126 --json
# Filter to specific fields
npi-registry-pp-cli providers get 1003000126 --json --select number,enumeration_type,basic

# Dry run — show the request without sending
npi-registry-pp-cli providers get 1003000126 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
npi-registry-pp-cli providers get 1003000126 --agent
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

Exit codes: `0` success, `1` problems found (`roster check --fail-on-problem`), `2` usage error (also `validate --fail-invalid`), `3` not found or ambiguous match (`providers match --fail-on-ambiguous`), `5` API error (including registry rejections), `7` rate limited or blocked, `10` config error.

## Health Check

```bash
npi-registry-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `npi-registry-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/npi-registry-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\npi-registry-pp-cli\config.toml` on Windows; `--home`, `NPI_REGISTRY_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `NPI_REGISTRY_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `NPI_REGISTRY_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- A nonexistent NPI returns empty `results` and exits 0; use `validate` to rule out a typo

### API-specific
- **Error: Field state requires additional search criteria** — Add a name, organization, taxonomy, city, or postal code filter; state and enumeration type cannot be used alone.
- **Error: NPI must be 10 digits** — Pass the full 10-digit NPI; run npi-registry-pp-cli validate <npi> to check it offline.
- **Search stops returning new rows past about 2100 results** — The registry caps searches; narrow with --city, --postal-code, or --taxonomy-description.
- **HTTP 429 or slow responses during batch work** — Lower the pace with --rate-limit 1, or use the NPPES dissemination file for bulk lookups.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**ropensci/npi**](https://github.com/ropensci/npi) — R (38 stars)
- [**adesigns/nppes-api**](https://github.com/adesigns/nppes-api) — Python (8 stars)
- [**eliotk/npi-registry-mcp-server**](https://github.com/eliotk/npi-registry-mcp-server) — Python (4 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
