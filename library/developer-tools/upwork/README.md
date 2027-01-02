# Upwork CLI

**Compare new jobs, proposal activity, Connects and invitations**

Rank jobs by the upper end of their proposal range and separate unknown competition

## Install

This is an unpublished source build. In this directory run
`go build -o upwork-pp-cli ./cmd/upwork-pp-cli` with Go 1.26.12 or newer.
The binary embeds its page reader and requires Node.js 24.2 or newer at runtime.
Use a dedicated Chrome profile signed in to upwork in English with its debugging
endpoint on 127.0.0.1:9223. Keep the endpoint private. No account credentials
are copied into the CLI. Commands only inspect visible content. Results can be
incomplete when the page filters replies or hides links. Stop on verification.

The spec describes local reader operations. Its paths are not public HTTP APIs.
Use `--json` for scripts. Do not put private results in issue reports.

## Authentication

Requires Node.js 24.2+ and a dedicated Chrome signed in to Upwork in English on loopback port 9223. No API token. Stop at verification prompts.

## Quick Start

```bash
# Search recent jobs with buyer and proposal details
upwork-pp-cli listings find --query wordpress --json

# Inspect one job, its buyer, activity and proposal cost
upwork-pp-cli listings detail --id ~022138013448138754940 --json

# Read pending job invitations for the signed-in freelancer, including an explicit empty inbox
upwork-pp-cli invitations --json

```

## Unique Features

### Review results
- **`shortlist`** — Rank jobs by the upper end of their proposal range and separate unknown competition

  _Keep unknowns explicit when deciding which results to inspect._

  ```bash
  upwork-pp-cli shortlist --json
  ```
- **`verification`** — Separate verified payments, unverified buyers and missing evidence

  ```bash
  upwork-pp-cli verification --query wordpress --json
  ```
- **`contracts`** — Split hourly and fixed price jobs without mixing their budgets

  ```bash
  upwork-pp-cli contracts --query wordpress --json
  ```
- **`competition`** — Compare proposal bands and report the median bounded ceiling

  ```bash
  upwork-pp-cli competition --query wordpress --json
  ```
- **`repairs`** — Identify maintenance work and show the exact signals in each listing

  ```bash
  upwork-pp-cli repairs --query wordpress --json
  ```
- **`connects`** — Calculate the Connects shortfall for a job without applying

  ```bash
  upwork-pp-cli connects --id ~022138013448138754940 --json
  ```

## Recipes

### Shortlist

```bash
upwork-pp-cli shortlist --json
```

Rank jobs by the upper end of their proposal range and separate unknown competition

### Verification

```bash
upwork-pp-cli verification --query wordpress --json
```

Separate verified payments, unverified buyers and missing evidence

### Contracts

```bash
upwork-pp-cli contracts --query wordpress --json
```

Split hourly and fixed price jobs without mixing their budgets

### Competition

```bash
upwork-pp-cli competition --query wordpress --json
```

Compare proposal bands and report the median bounded ceiling

### Repairs

```bash
upwork-pp-cli repairs --query wordpress --json
```

Identify maintenance work and show the exact signals in each listing

### Connects

```bash
upwork-pp-cli connects --id ~022138013448138754940 --json
```

Calculate the Connects shortfall for a job without applying

## Usage

Run `upwork-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `UPWORK_CONFIG_DIR`, `UPWORK_DATA_DIR`, `UPWORK_STATE_DIR`, or `UPWORK_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `UPWORK_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export UPWORK_HOME=/srv/upwork
upwork-pp-cli doctor
```

Under `UPWORK_HOME=/srv/upwork`, the four dirs resolve to `/srv/upwork/config`, `/srv/upwork/data`, `/srv/upwork/state`, and `/srv/upwork/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:UPWORK_HOME = "C:\srv\upwork"
upwork-pp-cli doctor
```

Under `$env:UPWORK_HOME = "C:\srv\upwork"`, the four dirs resolve to `C:\srv\upwork\config`, `C:\srv\upwork\data`, `C:\srv\upwork\state`, and `C:\srv\upwork\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "upwork": {
      "command": "upwork-pp-mcp",
      "env": {
        "UPWORK_HOME": "/srv/upwork"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `UPWORK_DATA_DIR` overrides an explicit `--home` for that kind. Use `UPWORK_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `UPWORK_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `upwork-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Use `sync` to index WordPress discovery results and `search wordpress --data-source local`
to search saved titles. Watchlist reads in auto mode can refresh that index.
Only titles or group names and links are indexed. Results can outlive a listing.
Use live commands for current details. Invitations, buyer information, comments
and group posts bypass the index. Keep the index, browser history and output private.

## Commands

### invitations

Read Upwork invitations

- **`upwork-pp-cli invitations`** - Read pending job invitations for the signed-in freelancer, including an explicit empty inbox

### listings

Read Upwork listings

- **`upwork-pp-cli listings detail`** - Inspect one job, its buyer, activity and proposal cost
- **`upwork-pp-cli listings find`** - Search recent jobs with buyer and proposal details

### watchlist

WordPress discovery index of names and links only

- **`upwork-pp-cli watchlist`** - List WordPress search titles and links for local indexing

### competition

- **`upwork-pp-cli competition`** - Compare proposal bands and report the median bounded ceiling

### connects

- **`upwork-pp-cli connects`** - Calculate the Connects shortfall for a job without applying

### contracts

- **`upwork-pp-cli contracts`** - Split hourly and fixed price jobs without mixing their budgets

### repairs

- **`upwork-pp-cli repairs`** - Identify maintenance work and show the exact signals in each listing

### shortlist

- **`upwork-pp-cli shortlist`** - Rank jobs by the upper end of their proposal range and separate unknown competition

### verification

- **`upwork-pp-cli verification`** - Separate verified payments, unverified buyers and missing evidence

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
upwork-pp-cli watchlist

# JSON for scripting and agents
upwork-pp-cli watchlist --json
# Filter to specific fields by name
upwork-pp-cli watchlist --json --select <field>[,<field>...]

# Dry run — show the request without sending
upwork-pp-cli watchlist --dry-run

# Agent mode — JSON + compact + no prompts in one flag
upwork-pp-cli watchlist --agent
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

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Freshness

Only `upwork-pp-cli watchlist` has an automatic index refresh. Use
`--data-source live` to read without refreshing the index, or set
`UPWORK_NO_AUTO_REFRESH=1` to skip automatic refresh.
Use `sync` for a deliberate refresh. `search wordpress --data-source local`
reads previously indexed titles. It can include old results.

## Health Check

```bash
upwork-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `upwork-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/upwork-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\upwork-pp-cli\config.toml` on Windows; `--home`, `UPWORK_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `UPWORK_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `UPWORK_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Page could not be verified** — Inspect the dedicated browser for a sign-in prompt or changed page labels.
