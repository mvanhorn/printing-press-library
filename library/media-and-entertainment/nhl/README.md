# NHL CLI

**Every NHL standings, schedule, score, boxscore, roster, and player stat in one keyless CLI, plus playoff-race math and matchup answers the raw API can't give.**

nhl-pp-cli wraps the NHL's public web and stats endpoints with agent-friendly JSON. On top of the raw surface it computes the wildcard race, a team's next game, head-to-head series, player form, and fantasy schedule density. The API is unofficial and undocumented, so shapes can change without notice.

## Install

The recommended path installs both the `nhl-pp-cli` binary and the `pp-nhl` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install nhl
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install nhl --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install nhl --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install nhl --agent claude-code
npx -y @mvanhorn/printing-press-library install nhl --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/nhl/cmd/nhl-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/nhl-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install nhl --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-nhl --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-nhl --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install nhl --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/nhl-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/nhl/cmd/nhl-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "nhl": {
      "command": "nhl-pp-mcp"
    }
  }
}
```

</details>

## Authentication

No authentication. The NHL web API is public and keyless. It is unofficial and undocumented and can change without notice.

## Quick Start

```bash
# Check the CLI is wired up without touching the network
nhl-pp-cli doctor --dry-run

# Today's games and scores
nhl-pp-cli scores now

# Western Conference playoff race with points back and games in hand
nhl-pp-cli standings race --conference W

# Oilers' next game and recent results
nhl-pp-cli team next EDM

# Find a player ID by name
nhl-pp-cli players search --q matthews --active

```

## Unique Features

### Answers the raw API can't give in one call
- **`team next`** — See a team's next game, start time, broadcasts, and its last few results with the current streak in one call.

  _Answers 'when do they play next and how have they been doing' without two raw calls and a join._

  ```bash
  nhl-pp-cli team next TOR --last 5 --agent
  ```
- **`standings race`** — Playoff positions with points above or below the playoff cutline, games in hand, and 82-game points pace.

  _Use for any 'are they in a playoff spot / how far back' question._

  ```bash
  nhl-pp-cli standings race --conference E --agent
  ```
- **`h2h`** — Completed meetings, series record, and remaining games between two teams this season.

  _Use before rivalry games or matchup questions instead of scanning a schedule._

  ```bash
  nhl-pp-cli h2h TOR MTL --agent
  ```

### Fantasy and player research
- **`players form`** — A player's last N games against his season per-game averages, for skaters and goalies.

  _Use for 'is he hot or cold' and fantasy start/sit questions._

  ```bash
  nhl-pp-cli players form mcdavid --last 5 --agent
  ```
- **`players compare`** — Two players' season and career totals side by side, looked up by name.

  _Use for 'who is better this year' or trade questions in one call._

  ```bash
  nhl-pp-cli players compare mcdavid matthews --agent
  ```
- **`schedule density`** — Games per team over the next 7 days, games on light nights, and back-to-backs, sorted for fantasy streaming.

  _Use when picking fantasy streamers by schedule._

  ```bash
  nhl-pp-cli schedule density --agent
  ```

## Recipes

### Narrow a big boxscore

```bash
nhl-pp-cli games boxscore 2026020460 --agent --select awayTeam.abbrev,awayTeam.score,homeTeam.abbrev,homeTeam.score,gameState
```

Boxscores are tens of KB; --select keeps just the final score fields.

### Top scorers this season

```bash
nhl-pp-cli leaders skaters --categories points --limit 10 --agent
```

Current points leaders from the league leaders endpoint.

### Season series before a rivalry game

```bash
nhl-pp-cli h2h TOR MTL --agent
```

Completed meetings, series record, and remaining games.

### Fantasy streamers this week

```bash
nhl-pp-cli schedule density --agent
```

Teams with the most games and light-night games this week.

## Usage

Run `nhl-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `NHL_CONFIG_DIR`, `NHL_DATA_DIR`, `NHL_STATE_DIR`, or `NHL_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `NHL_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export NHL_HOME=/srv/nhl
nhl-pp-cli doctor
```

Under `NHL_HOME=/srv/nhl`, the four dirs resolve to `/srv/nhl/config`, `/srv/nhl/data`, `/srv/nhl/state`, and `/srv/nhl/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:NHL_HOME = "C:\srv\nhl"
nhl-pp-cli doctor
```

Under `$env:NHL_HOME = "C:\srv\nhl"`, the four dirs resolve to `C:\srv\nhl\config`, `C:\srv\nhl\data`, `C:\srv\nhl\state`, and `C:\srv\nhl\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "nhl": {
      "command": "nhl-pp-mcp",
      "env": {
        "NHL_HOME": "/srv/nhl"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `NHL_DATA_DIR` overrides an explicit `--home` for that kind. Use `NHL_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `NHL_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `nhl-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory, except live data (scores, scoreboard, game center, schedules, and current standings), which always comes from the API. The learn journal lives under `learn/` in the state directory. `nhl-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `nhl-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `NHL_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `NHL_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### club-schedule

A single team's schedule

- **`nhl-pp-cli club-schedule month`** - A team's games in a month (YYYY-MM)
- **`nhl-pp-cli club-schedule season`** - A team's full schedule for a season
- **`nhl-pp-cli club-schedule week`** - A team's games this week

### club-stats

Team skater and goalie stats

- **`nhl-pp-cli club-stats get`** - A team's skater and goalie stats for a season and game type
- **`nhl-pp-cli club-stats now`** - A team's current-season skater and goalie stats
- **`nhl-pp-cli club-stats seasons`** - Seasons and game types a team has stats for

### draft

Draft rankings and picks

- **`nhl-pp-cli draft picks`** - Draft picks for a year and round (or 'all')
- **`nhl-pp-cli draft rankings`** - Current draft prospect rankings

### games

Game center: boxscore, play-by-play, summary

- **`nhl-pp-cli games boxscore`** - Boxscore with team totals and per-player stats
- **`nhl-pp-cli games landing`** - Game summary: scoring by period, three stars, penalties
- **`nhl-pp-cli games play-by-play`** - Every play in a game with time, type, and coordinates
- **`nhl-pp-cli games right-rail`** - Game side panel: season series, team stats, last-10 records
- **`nhl-pp-cli games story`** - Game story with summary text and highlights metadata

### leaders

League stat leaders

- **`nhl-pp-cli leaders goalies`** - Current goalie leaders by category
- **`nhl-pp-cli leaders goalies-season`** - Goalie leaders for a season and game type
- **`nhl-pp-cli leaders skaters`** - Current skater leaders by category
- **`nhl-pp-cli leaders skaters-season`** - Skater leaders for a season and game type

### players

Player profiles, game logs, and search

- **`nhl-pp-cli players game-log`** - Player's game-by-game log for the current season
- **`nhl-pp-cli players get`** - Player profile: bio, career totals, last 5 games, awards
- **`nhl-pp-cli players search`** - Search players by name (active and retired)
- **`nhl-pp-cli players season-log`** - Player's game log for a season and game type
- **`nhl-pp-cli players spotlight`** - Players featured by the NHL right now
- **`nhl-pp-cli players form`** - A player's last N games against his season per-game averages, for skaters and goalies.
- **`nhl-pp-cli players compare`** - Two players' season and career totals side by side, looked up by name.

### playoffs

Playoff bracket and series

- **`nhl-pp-cli playoffs bracket`** - Playoff bracket for the year the playoffs ended in
- **`nhl-pp-cli playoffs carousel`** - Playoff series overview for a season

### roster

Team rosters and prospects

- **`nhl-pp-cli roster current`** - A team's current roster (forwards, defensemen, goalies)
- **`nhl-pp-cli roster prospects`** - A team's prospects
- **`nhl-pp-cli roster season`** - A team's roster for a season
- **`nhl-pp-cli roster seasons`** - Seasons a team has roster data for

### schedule

League-wide game schedule

- **`nhl-pp-cli schedule calendar`** - Teams playing and season context for a date
- **`nhl-pp-cli schedule get`** - League schedule for the week starting on a date
- **`nhl-pp-cli schedule now`** - This week's league schedule starting today
- **`nhl-pp-cli schedule density`** - Games per team over the next 7 days, games on light nights, and back-to-backs, sorted for fantasy streaming.

### scores

Game scores (live data; never cached for long)

- **`nhl-pp-cli scores get`** - Scores for every game on a date
- **`nhl-pp-cli scores now`** - Today's scores, game states, and goals
- **`nhl-pp-cli scores scoreboard`** - Compact scoreboard for games around today

### standings

League standings

- **`nhl-pp-cli standings get`** - League standings as of a date
- **`nhl-pp-cli standings now`** - Current league standings (all 32 teams with division, conference, and wildcard rank)
- **`nhl-pp-cli standings seasons`** - Seasons with standings data and their date ranges and rules
- **`nhl-pp-cli standings race`** - Playoff positions with points above or below the playoff cutline, games in hand, and 82-game points pace.

### stats

NHL stats REST tables (api.nhle.com/stats/rest)

- **`nhl-pp-cli stats franchises`** - All franchises with first/last season
- **`nhl-pp-cli stats glossary`** - Stat abbreviation glossary
- **`nhl-pp-cli stats goalie-summary`** - Goalie summary stats table with Cayenne filtering and sorting
- **`nhl-pp-cli stats seasons`** - Every NHL season with start/end dates and game counts
- **`nhl-pp-cli stats skater-summary`** - Skater summary stats table with Cayenne filtering and sorting
- **`nhl-pp-cli stats team-summary`** - Team summary stats table with Cayenne filtering and sorting
- **`nhl-pp-cli stats teams`** - All NHL teams with IDs, names, and abbreviations

### tv

TV schedule

- **`nhl-pp-cli tv <date>`** - NHL Network TV schedule for a date


### h2h


- **`nhl-pp-cli h2h`** - Completed meetings, series record, and remaining games between two teams this season.


### team


- **`nhl-pp-cli team next`** - See a team's next game, start time, broadcasts, and its last few results with the current streak in one call.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`nhl-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`nhl-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`nhl-pp-cli learnings list`** - Inspect taught rows
- **`nhl-pp-cli learnings forget <query>`** - Undo a teach
- **`nhl-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`nhl-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`nhl-pp-cli teach-pattern`** - Install a query/resource template up front
- **`nhl-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `NHL_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `nhl-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
nhl-pp-cli club-stats get TOR 20252026 2

# JSON for scripting and agents
nhl-pp-cli club-stats get TOR 20252026 2 --json
# Filter to specific fields by name
nhl-pp-cli club-stats get TOR 20252026 2 --json --select <field>[,<field>...]

# Dry run — show the request without sending
nhl-pp-cli club-stats get TOR 20252026 2 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
nhl-pp-cli club-stats get TOR 20252026 2 --agent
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
nhl-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `nhl-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/nhl-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\nhl-pp-cli\config.toml` on Windows; `--home`, `NHL_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `NHL_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `NHL_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check team abbreviations with `nhl-pp-cli stats teams` and player IDs with `nhl-pp-cli players search --q <name>`

### API-specific
- **HTTP 404 on a team command** — Use the three-letter abbreviation from 'nhl-pp-cli stats teams --select triCode' (e.g. TOR, not LEAFS)
- **Live scores look stale** — Score and game-center reads are not cached; rerun the command or pass --no-cache for other reads
- **Empty game log or leaders in the offseason** — Pass a season explicitly, e.g. 'nhl-pp-cli players season-log 8478402 20252026 2'

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**nhl-api-py**](https://github.com/coreyjs/nhl-api-py) — Python
- [**NHL-API-Reference**](https://github.com/Zmalski/NHL-API-Reference) — Markdown

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
