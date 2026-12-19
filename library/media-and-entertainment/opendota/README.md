# OpenDota CLI

**Dota 2 players, matches, hero meta and the pro scene from one keyless CLI, with a local store that answers meta and team-form questions offline.**

Every read endpoint of the OpenDota API except the raw-SQL explorer and parse-job status, throttled to 1 request/second by default to stay inside the free tier (60/min, 2000/day). Sync heroes, hero stats, pro matches, pro players and leagues once; meta and team-form then answer with zero API calls, while whois, draft and pool make a few live calls each.

## Install

The recommended path installs both the `opendota-pp-cli` binary and the `pp-opendota` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install opendota
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install opendota --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install opendota --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install opendota --agent claude-code
npx -y @mvanhorn/printing-press-library install opendota --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/cmd/opendota-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/opendota-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine opendota-pp-cli`. On Unix, mark it executable: `chmod +x opendota-pp-cli`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install opendota --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-opendota --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-opendota --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install opendota --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/opendota-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/opendota/cmd/opendota-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "opendota": {
      "command": "opendota-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`opendota-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `OPENDOTA_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `OPENDOTA_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export OPENDOTA_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
opendota-pp-mcp --transport http
```

Set `OPENDOTA_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check config, paths and API reachability
opendota-pp-cli doctor

# Cache heroes and hero stats so names resolve offline
opendota-pp-cli sync --resources heroes,hero-stats

# Hero tier list for Legend bracket from the local store
opendota-pp-cli meta --bracket 5

# Player overview by account ID
opendota-pp-cli whois 87278757

# Compact digest of one match
opendota-pp-cli matches summary 9119576104

```

## Unique Features

### Answers in one command
- **`whois`** — One view of a player: profile, rank, win/loss, most-played heroes and last matches, by name or account ID.

  _Reach for this first when asked about a Dota 2 player; it costs 4-5 API calls (5-6 with a name lookup, depending on whether heroes are synced locally) instead of separate profile, win/loss, heroes and recent-match calls._

  ```bash
  opendota-pp-cli whois 87278757 --agent
  ```
- **`matches summary`** — Compact digest of one match: winner, score, duration and each player's hero, K/D/A, net worth, GPM/XPM.

  _Use instead of 'matches <match_id>' when you want a readable result, not hundreds of KB of JSON._

  ```bash
  opendota-pp-cli matches summary 9119576104 --agent
  ```

### Meta and matchup analysis
- **`meta`** — Hero tier list for a rank bracket or the pro scene from synced hero stats, sorted by win rate with a minimum-picks floor (run sync first; bracket 8 has no data upstream).

  _Use for which-heroes-are-strong questions without spending rate limit._

  ```bash
  opendota-pp-cli meta --bracket 5 --min-picks 1000 --agent
  ```
- **`draft`** — Rank hero picks against a full enemy lineup using matchup win rates.

  _Use for counter-pick questions about several enemy heroes at once._

  ```bash
  opendota-pp-cli draft --enemy pudge,axe,lion --agent
  ```
- **`pool`** — Compare a player's win rate on each hero against the bracket average.

  _Use to find which heroes a player over- or under-performs on._

  ```bash
  opendota-pp-cli pool 87278757 --bracket 7 --agent
  ```

### Pro scene prep
- **`team-form`** — Recent pro results, streak and head-to-head for a team, covering only the synced pro-match window.

  _Use for pro team prep questions without paging the API._

  ```bash
  opendota-pp-cli team-form "Team Liquid" --last 10 --agent
  ```

## Recipes

### Legend bracket tier list

```bash
opendota-pp-cli meta --bracket 5 --min-picks 1000
```

Win rate ranking computed from hero stats synced with 'sync --resources heroes,hero-stats'.

### Counter a lineup

```bash
opendota-pp-cli draft --enemy pudge,axe,lion
```

Ranks heroes by average matchup advantage against the three enemies.

### Trim a match payload for an agent

```bash
opendota-pp-cli matches 9119576104 --agent --select match_id,radiant_win,duration,players.hero_id,players.kills
```

Pulls only the fields you need from a large match response.

### Prep a pro team

```bash
opendota-pp-cli team-form "Team Liquid" --last 10
```

Recent results and streak from synced pro matches; older matches are not synced; page back with 'pro-matches --less-than-match-id <oldest match id>', which stores each page locally.

## Usage

Run `opendota-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `OPENDOTA_CONFIG_DIR`, `OPENDOTA_DATA_DIR`, `OPENDOTA_STATE_DIR`, or `OPENDOTA_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `OPENDOTA_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export OPENDOTA_HOME=/srv/opendota
opendota-pp-cli doctor
```

Under `OPENDOTA_HOME=/srv/opendota`, the four dirs resolve to `/srv/opendota/config`, `/srv/opendota/data`, `/srv/opendota/state`, and `/srv/opendota/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:OPENDOTA_HOME = "C:\srv\opendota"
opendota-pp-cli doctor
```

Under `$env:OPENDOTA_HOME = "C:\srv\opendota"`, the four dirs resolve to `C:\srv\opendota\config`, `C:\srv\opendota\data`, `C:\srv\opendota\state`, and `C:\srv\opendota\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "opendota": {
      "command": "opendota-pp-mcp",
      "env": {
        "OPENDOTA_HOME": "/srv/opendota"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `OPENDOTA_DATA_DIR` overrides an explicit `--home` for that kind. Use `OPENDOTA_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `OPENDOTA_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `opendota-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Live and sampled endpoints (live, health, public-matches, parsed-matches, find-matches, top-players) skip both the cache and the store. The learn journal lives under `learn/` in the state directory. `opendota-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `opendota-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `OPENDOTA_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `OPENDOTA_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### benchmarks

Manage benchmarks

- **`opendota-pp-cli benchmarks`** - Benchmarks of average stat values for a hero

### constants

Manage constants

- **`opendota-pp-cli constants <resource>`** - Get static game data mirrored from the dotaconstants repository.

### distributions

Manage distributions

- **`opendota-pp-cli distributions`** - Distributions of MMR data by bracket and country

### find-matches

Manage find matches

- **`opendota-pp-cli find-matches`** - Finds recent matches by heroes played

### health

Manage health

- **`opendota-pp-cli health`** - Get service health data

### hero-stats

Manage hero stats

- **`opendota-pp-cli hero-stats`** - Get stats about hero performance in recent matches

### heroes

Manage heroes

- **`opendota-pp-cli heroes`** - Get hero data

### leagues

Manage leagues

- **`opendota-pp-cli leagues get`** - Get data for a league
- **`opendota-pp-cli leagues list`** - Get league data

### live

Manage live

- **`opendota-pp-cli live`** - Get top currently ongoing live games

### matches

Manage matches

- **`opendota-pp-cli matches <match_id>`** - Get full match data by match ID (large payload; see matches summary)

### metadata

Manage metadata

- **`opendota-pp-cli metadata`** - Site metadata

### parsed-matches

Manage parsed matches

- **`opendota-pp-cli parsed-matches`** - Get list of parsed match IDs

### players

Manage players

- **`opendota-pp-cli players <account_id>`** - Get a player profile, rank tier and computed MMR by account ID

### pro-matches

Manage pro matches

- **`opendota-pp-cli pro-matches`** - Get list of pro matches

### pro-players

Manage pro players

- **`opendota-pp-cli pro-players`** - Get list of pro players

### public-matches

Manage public matches

- **`opendota-pp-cli public-matches`** - Get list of randomly sampled public matches

### rankings

Manage rankings

- **`opendota-pp-cli rankings`** - Top players by hero

### records

Manage records

- **`opendota-pp-cli records <field>`** - Get top performances in a stat

### scenarios

Manage scenarios

- **`opendota-pp-cli scenarios get-item-timings`** - Win rates for certain item timings on a hero for items that cost at least 1400 gold
- **`opendota-pp-cli scenarios get-lane-roles`** - Win rates for heroes in certain lane roles
- **`opendota-pp-cli scenarios get-misc`** - Miscellaneous team scenarios

### schema

Manage schema

- **`opendota-pp-cli schema`** - Get database schema

### search-players

Search players by persona name

- **`opendota-pp-cli search-players`** - Search players by personaname.

### teams

Manage teams

- **`opendota-pp-cli teams get`** - Get data for a team
- **`opendota-pp-cli teams list`** - Get team data

### top-players

Manage top players

- **`opendota-pp-cli top-players`** - Get list of highly ranked players


### draft


- **`opendota-pp-cli draft`** - Rank hero picks against a full enemy lineup using matchup win rates.


### matches


- **`opendota-pp-cli matches summary`** - Compact digest of one match: winner, score, duration and each player's hero, K/D/A, net worth, GPM/XPM.


### meta


- **`opendota-pp-cli meta`** - Hero tier list for a rank bracket or the pro scene from synced hero stats, sorted by win rate with a minimum-picks floor (run sync first; bracket 8 has no data upstream).


### pool


- **`opendota-pp-cli pool`** - Compare a player's win rate on each hero against the bracket average.


### team-form


- **`opendota-pp-cli team-form`** - Recent pro results, streak and head-to-head for a team, covering only the synced pro-match window.


### whois


- **`opendota-pp-cli whois`** - One view of a player: profile, rank, win/loss, most-played heroes and last matches, by name or account ID.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`opendota-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`opendota-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`opendota-pp-cli learnings list`** - Inspect taught rows
- **`opendota-pp-cli learnings forget <query>`** - Undo a teach
- **`opendota-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`opendota-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`opendota-pp-cli teach-pattern`** - Install a query/resource template up front
- **`opendota-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `OPENDOTA_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `opendota-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
opendota-pp-cli benchmarks --hero-id 1

# JSON for scripting and agents
opendota-pp-cli benchmarks --hero-id 1 --json
# Filter to specific fields
opendota-pp-cli benchmarks --hero-id 1 --json --select hero_id,result

# Dry run — show the request without sending
opendota-pp-cli benchmarks --hero-id 1 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
opendota-pp-cli benchmarks --hero-id 1 --agent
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
opendota-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `opendota-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/opendota-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\opendota-pp-cli\config.toml` on Windows; `--home`, `OPENDOTA_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `OPENDOTA_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `OPENDOTA_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 429 or daily limit reached** — The free tier allows 60 requests/min and 2000/day; wait, or rely on synced data with meta and team-form
- **Hero names show as numbers** — Run opendota-pp-cli sync --resources heroes
- **team-form shows few matches** — Sync only fetches the latest ~100 pro matches. Page back with opendota-pp-cli pro-matches --less-than-match-id <oldest match id> (repeat with the new oldest id); each page is stored locally and team-form reads it
- **Bracket 8 (Immortal) returns nothing** — OpenDota's hero stats leave the Immortal bracket empty; use --bracket 7 (Divine) or meta --pro

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**pyopendota**](https://github.com/hrishikeshrt/pyopendota) — Python (11 stars)
- [**asusevski/opendota-mcp-server**](https://github.com/asusevski/opendota-mcp-server) — Python (9 stars)
- [**hkaanengin/opendota-mcp-server**](https://github.com/hkaanengin/opendota-mcp-server) — Python (4 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
