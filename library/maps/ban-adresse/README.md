# Base Adresse Nationale CLI

**Geocode, reverse-geocode and batch-process French addresses against the official national address base, and turn raw BAN scores into ok, ambiguous or low_score verdicts.**

Talks to the IGN Géoplateforme geocoder that replaced api-adresse.data.gouv.fr, keyless. Beyond search and reverse, validate turns a score into a trust verdict, batch geocode handles large CSV files in chunks, and triage sorts the result into review queues.

Learn more at [Base Adresse Nationale](https://adresse.data.gouv.fr).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `ban-adresse-pp-cli` binary and the `pp-ban-adresse` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install ban-adresse
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install ban-adresse --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install ban-adresse --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install ban-adresse --agent claude-code
npx -y @mvanhorn/printing-press-library install ban-adresse --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/maps/ban-adresse/cmd/ban-adresse-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ban-adresse-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install ban-adresse --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-ban-adresse --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-ban-adresse --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install ban-adresse --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ban-adresse-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/maps/ban-adresse/cmd/ban-adresse-pp-mcp@latest
go install github.com/mvanhorn/printing-press-library/library/maps/ban-adresse/cmd/ban-adresse-pp-cli@latest
```

The novel MCP tools (validate, crosscheck) run the companion `ban-adresse-pp-cli` binary, so keep it on `PATH` or next to `ban-adresse-pp-mcp`.

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "ban-adresse": {
      "command": "ban-adresse-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`ban-adresse-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `BAN_ADRESSE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `BAN_ADRESSE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export BAN_ADRESSE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
ban-adresse-pp-mcp --transport http
```

Set `BAN_ADRESSE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the CLI is wired up; no network needed.
ban-adresse-pp-cli doctor --dry-run

# Geocode one address.
ban-adresse-pp-cli geocode search --q "8 bd du port Pornichet" --limit 1

# Find the nearest address to a point.
ban-adresse-pp-cli reverse reverse --lat 48.8507 --lon 2.3086 --limit 1

# Get a trust verdict before using a match.
ban-adresse-pp-cli validate "20 avenue de Segur 75007 Paris" --want housenumber

```

## Unique Features

### Match quality
- **`validate`** — Get an ok, ambiguous, low_score, imprecise or not_found verdict for one French address instead of a raw score.

  _Reach for this before trusting a geocode: it tells an agent when to ask the user instead of guessing._

  ```bash
  ban-adresse-pp-cli validate "8 boulevard du Port 44380 Pornichet" --want housenumber --json
  ```
- **`triage`** — Split a geocoded CSV into ok, ambiguous, low, street_fallback, postcode_mismatch and not_found buckets with counts.

  _Use after any batch geocode to know which rows need a human._

  ```bash
  ban-adresse-pp-cli triage results.csv --min-score 0.7 --out-dir review
  ```
- **`crosscheck`** — Check whether a stored coordinate really sits at its address, with the distance in meters.

  _Use to audit records that carry both an address and lat/lon._

  ```bash
  ban-adresse-pp-cli crosscheck "20 avenue de Segur 75007 Paris" --lat 48.8507 --lon 2.3086 --max-m 100
  ```

### File workflows
- **`dedupe`** — Find rows in an address file that point to the same BAN address even when spelled differently.

  _Use to collapse duplicate customers or sites before import._

  ```bash
  ban-adresse-pp-cli dedupe customers.csv --columns adresse,ville --postcode-column cp
  ```

## Recipes

### Narrow a geocode to the fields you need

```bash
ban-adresse-pp-cli geocode search --q "8 bd du port Pornichet" --limit 1 --agent --select features.properties.label,features.properties.citycode,features.geometry.coordinates
```

Keeps only the label, INSEE code and coordinates from the GeoJSON.

### Geocode a large CSV in chunks

```bash
ban-adresse-pp-cli batch geocode addresses.csv --columns adresse,ville --postcode-column cp --output results.csv
```

Splits the file, paces requests, and writes one merged enriched CSV.

### Sort a geocoded file into review queues

```bash
ban-adresse-pp-cli triage results.csv --min-score 0.7 --out-dir review
```

Writes ok, ambiguous, low, street_fallback, postcode_mismatch and not_found files.

### Restrict a search to one commune

```bash
ban-adresse-pp-cli geocode search --q "rue de la gare" --citycode 44132 --type street --limit 3
```

Uses the INSEE citycode filter to avoid same-named streets elsewhere.

## Usage

Run `ban-adresse-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `BAN_ADRESSE_CONFIG_DIR`, `BAN_ADRESSE_DATA_DIR`, `BAN_ADRESSE_STATE_DIR`, or `BAN_ADRESSE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `BAN_ADRESSE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export BAN_ADRESSE_HOME=/srv/ban-adresse
ban-adresse-pp-cli doctor
```

Under `BAN_ADRESSE_HOME=/srv/ban-adresse`, the four dirs resolve to `/srv/ban-adresse/config`, `/srv/ban-adresse/data`, `/srv/ban-adresse/state`, and `/srv/ban-adresse/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:BAN_ADRESSE_HOME = "C:\srv\ban-adresse"
ban-adresse-pp-cli doctor
```

Under `$env:BAN_ADRESSE_HOME = "C:\srv\ban-adresse"`, the four dirs resolve to `C:\srv\ban-adresse\config`, `C:\srv\ban-adresse\data`, `C:\srv\ban-adresse\state`, and `C:\srv\ban-adresse\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "ban-adresse": {
      "command": "ban-adresse-pp-mcp",
      "env": {
        "BAN_ADRESSE_HOME": "/srv/ban-adresse"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `BAN_ADRESSE_DATA_DIR` overrides an explicit `--home` for that kind. Use `BAN_ADRESSE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `BAN_ADRESSE_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `ban-adresse-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `ban-adresse-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `ban-adresse-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `BAN_ADRESSE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `BAN_ADRESSE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### capabilities

Describe the geocoding service

- **`ban-adresse-pp-cli capabilities`** - Describe the geocoding service: available operations, indexes (address, poi, parcel), filters and limits.

### geocode

Forward geocoding, address text to coordinates

- **`ban-adresse-pp-cli geocode search`** - Geocode an address or place name (forward geocoding)
- **`ban-adresse-pp-cli geocode search-csv`** - Batch forward-geocode a CSV file (max 50 MB): pick address columns, filters and result columns.

### reverse

Reverse geocoding, coordinates to the nearest address

- **`ban-adresse-pp-cli reverse csv`** - Batch reverse-geocode a CSV file of lat/lon rows (max 50 MB) to the nearest addresses.
- **`ban-adresse-pp-cli reverse reverse`** - Find the nearest addresses to a lat/lon point (reverse geocoding)


### crosscheck


- **`ban-adresse-pp-cli crosscheck`** - Check whether a stored coordinate really sits at its address, with the distance in meters.


### dedupe


- **`ban-adresse-pp-cli dedupe`** - Find rows in an address file that point to the same BAN address even when spelled differently.


### triage


- **`ban-adresse-pp-cli triage`** - Split a geocoded CSV into ok, ambiguous, low, street_fallback, postcode_mismatch and not_found buckets with counts.


### validate


- **`ban-adresse-pp-cli validate`** - Get an ok, ambiguous, low_score, imprecise or not_found verdict for one French address instead of a raw score.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`ban-adresse-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`ban-adresse-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`ban-adresse-pp-cli learnings list`** - Inspect taught rows
- **`ban-adresse-pp-cli learnings forget <query>`** - Undo a teach
- **`ban-adresse-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`ban-adresse-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`ban-adresse-pp-cli teach-pattern`** - Install a query/resource template up front
- **`ban-adresse-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `BAN_ADRESSE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `ban-adresse-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
ban-adresse-pp-cli capabilities

# JSON for scripting and agents
ban-adresse-pp-cli capabilities --json
# Filter to specific fields
ban-adresse-pp-cli capabilities --json --select api,indexes,info

# Dry run — show the request without sending
ban-adresse-pp-cli capabilities --dry-run

# Agent mode — JSON + compact + no prompts in one flag
ban-adresse-pp-cli capabilities --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Read-only** - every API command only reads; the upstream async project endpoints are not exposed
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `1` `--strict` verdict or status not ok (validate, crosscheck), `2` usage error, `3` not found, `5` API error, `6` partial failure, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
ban-adresse-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `ban-adresse-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/ban-adresse-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\ban-adresse-pp-cli\config.toml` on Windows; `--home`, `BAN_ADRESSE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `BAN_ADRESSE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `BAN_ADRESSE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**No match for an address**
- Geocoding misses are not errors: `validate` reports `not_found` and CSV rows get `result_status=not-found`; add a postcode or city to the query

### API-specific
- **HTTP 429 during batch runs** — Lower --chunk-size or --rate-limit on batch geocode; the service allows 50 requests per second per IP.
- **HTTP 400 Parse query failed** — The query is too short or partial; add a postcode or city, or use --autocomplete 0.
- **Need the legacy api-adresse.data.gouv.fr host** — Set BAN_ADRESSE_BASE_URL=https://api-adresse.data.gouv.fr while it still answers; it is deprecated.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**BAN-Geocoder**](https://github.com/atao/BAN-Geocoder) — Python (3 stars)
- [**bulk-geocoding-python-client**](https://github.com/MTES-MCT/bulk-geocoding-python-client) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
