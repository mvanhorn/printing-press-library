# Facebook CLI

**Review group rules, posts and visible discussions**

Separate linked posts from cards without a permalink and deduplicate links for follow-up

## Install

This is an unpublished source build. In this directory run
`go build -o facebook-pp-cli ./cmd/facebook-pp-cli` with Go 1.26.12 or newer.
The binary embeds its page reader and requires Node.js 24.2 or newer at runtime.
Use a dedicated Chrome profile signed in to facebook in English with its debugging
endpoint on 127.0.0.1:9223. Keep the endpoint private. No account credentials
are copied into the CLI. Commands only inspect visible content. Results can be
incomplete when the page filters replies or hides links. Stop on verification.

The spec describes local reader operations. Its paths are not public HTTP APIs.
Use `--json` for scripts. Do not put private results in issue reports.

## Authentication

Requires Node.js 24.2+ and a dedicated Chrome signed in to Facebook in English on loopback port 9223. No API token. Stop at verification prompts.

## Quick Start

```bash
# Find groups matching a topic and return their names and group links
facebook-pp-cli groups find --query wordpress --json

# Read the group description and visible rules
facebook-pp-cli groups get --group wpnontech --json

# Read recent group posts with available links
facebook-pp-cli groups feed --group wpbeginnershelp --json

# Search recent posts by topic and preserve cards without a direct link
facebook-pp-cli posts find --query wordpress --json

# Read a post and its visible comments, including replies Facebook has expanded
facebook-pp-cli posts thread --post wpbeginnershelp/29796644726619126 --json

```

## Unique Features

### Review results
- **`digest`** — Separate linked posts from cards without a permalink and deduplicate links for follow-up

  _Keep unknowns explicit when deciding which results to inspect._

  ```bash
  facebook-pp-cli digest --json
  ```
- **`questions`** — Separate visible questions from other comments and preserve reply labels

  ```bash
  facebook-pp-cli questions --post wpbeginnershelp/29796644726619126 --json
  ```
- **`restrictions`** — Highlight promotion and contact restrictions alongside the full visible rules

  ```bash
  facebook-pp-cli restrictions --group wpnontech --json
  ```
- **`requests`** — Find requests for help and label the matching words

  ```bash
  facebook-pp-cli requests --query wordpress --json
  ```
- **`audience`** — Compare public and private group discovery results and unknown visibility

  ```bash
  facebook-pp-cli audience --query wordpress --json
  ```
- **`recurring`** — Count recurring support topics across distinct linked posts

  ```bash
  facebook-pp-cli recurring --group wpbeginnershelp --json
  ```

## Recipes

### Digest

```bash
facebook-pp-cli digest --json
```

Separate linked posts from cards without a permalink and deduplicate links for follow-up

### Questions

```bash
facebook-pp-cli questions --post wpbeginnershelp/29796644726619126 --json
```

Separate visible questions from other comments and preserve reply labels

### Restrictions

```bash
facebook-pp-cli restrictions --group wpnontech --json
```

Highlight promotion and contact restrictions alongside the full visible rules

### Requests

```bash
facebook-pp-cli requests --query wordpress --json
```

Find requests for help and label the matching words

### Audience

```bash
facebook-pp-cli audience --query wordpress --json
```

Compare public and private group discovery results and unknown visibility

### Recurring

```bash
facebook-pp-cli recurring --group wpbeginnershelp --json
```

Count recurring support topics across distinct linked posts

## Usage

Run `facebook-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `FACEBOOK_CONFIG_DIR`, `FACEBOOK_DATA_DIR`, `FACEBOOK_STATE_DIR`, or `FACEBOOK_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `FACEBOOK_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export FACEBOOK_HOME=/srv/facebook
facebook-pp-cli doctor
```

Under `FACEBOOK_HOME=/srv/facebook`, the four dirs resolve to `/srv/facebook/config`, `/srv/facebook/data`, `/srv/facebook/state`, and `/srv/facebook/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:FACEBOOK_HOME = "C:\srv\facebook"
facebook-pp-cli doctor
```

Under `$env:FACEBOOK_HOME = "C:\srv\facebook"`, the four dirs resolve to `C:\srv\facebook\config`, `C:\srv\facebook\data`, `C:\srv\facebook\state`, and `C:\srv\facebook\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "facebook": {
      "command": "facebook-pp-mcp",
      "env": {
        "FACEBOOK_HOME": "/srv/facebook"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `FACEBOOK_DATA_DIR` overrides an explicit `--home` for that kind. Use `FACEBOOK_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `FACEBOOK_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `facebook-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Use `sync` to index WordPress discovery results and `search wordpress --data-source local`
to search saved titles. Watchlist reads in auto mode can refresh that index.
Only titles or group names and links are indexed. Results can outlive a listing.
Use live commands for current details. Invitations, buyer information, comments
and group posts bypass the index. Keep the index, browser history and output private.

## Commands

### groups

Read Facebook groups

- **`facebook-pp-cli groups feed`** - Read recent group posts with available links
- **`facebook-pp-cli groups find`** - Find groups matching a topic and return their names and group links
- **`facebook-pp-cli groups get`** - Read the group description and visible rules

### posts

Read Facebook posts

- **`facebook-pp-cli posts find`** - Search recent posts by topic and preserve cards without a direct link
- **`facebook-pp-cli posts thread`** - Read a post and its visible comments, including replies Facebook has expanded

### watchlist

WordPress discovery index of names and links only

- **`facebook-pp-cli watchlist`** - List WordPress search titles and links for local indexing

### audience

- **`facebook-pp-cli audience`** - Compare public and private group discovery results and unknown visibility

### digest

- **`facebook-pp-cli digest`** - Separate linked posts from cards without a permalink and deduplicate links for follow-up

### questions

- **`facebook-pp-cli questions`** - Separate visible questions from other comments and preserve reply labels

### recurring

- **`facebook-pp-cli recurring`** - Count recurring support topics across distinct linked posts

### requests

- **`facebook-pp-cli requests`** - Find requests for help and label the matching words

### restrictions

- **`facebook-pp-cli restrictions`** - Highlight promotion and contact restrictions alongside the full visible rules

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
facebook-pp-cli watchlist

# JSON for scripting and agents
facebook-pp-cli watchlist --json
# Filter to specific fields by name
facebook-pp-cli watchlist --json --select <field>[,<field>...]

# Dry run — show the request without sending
facebook-pp-cli watchlist --dry-run

# Agent mode — JSON + compact + no prompts in one flag
facebook-pp-cli watchlist --agent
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

Only `facebook-pp-cli watchlist` has an automatic index refresh. Use
`--data-source live` to read without refreshing the index, or set
`FACEBOOK_NO_AUTO_REFRESH=1` to skip automatic refresh.
Use `sync` for a deliberate refresh. `search wordpress --data-source local`
reads previously indexed titles. It can include old results.

## Health Check

```bash
facebook-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `facebook-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/facebook-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\facebook-pp-cli\config.toml` on Windows; `--home`, `FACEBOOK_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `FACEBOOK_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `FACEBOOK_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Page could not be verified** — Inspect the dedicated browser for a sign-in prompt or changed page labels.

## More comments

Use `facebook-pp-cli posts thread --post GROUP/POST_ID --expand --timeout 3m`
to open up to 20 visible English comment and reply controls. Expansion is CLI-only. Check
`expansion.stopped` and `expansion.controlsLeft` before interpreting the count.
Facebook can hide comments, truncate text or load more on scroll.
