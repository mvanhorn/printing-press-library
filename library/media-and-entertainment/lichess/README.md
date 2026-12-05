# Lichess CLI

**Keyless, read-only Lichess for agents: player scouting, opening and form stats, and what's on now, from one binary.**

Covers the public Lichess read API (profiles, rating history, game exports, tournaments, puzzles, TV, leaderboards, broadcasts, FIDE) with no token. On top it computes things Lichess does not show: scout, openings, form, versus, now and arena-recap.

Learn more at [Lichess](https://lichess.org/api).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `lichess-pp-cli` binary and the `pp-lichess` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install lichess
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install lichess --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install lichess --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install lichess --agent claude-code
npx -y @mvanhorn/printing-press-library install lichess --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/cmd/lichess-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/lichess-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install lichess --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-lichess --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-lichess --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install lichess --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/lichess-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/cmd/lichess-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "lichess": {
      "command": "lichess-pp-mcp"
    }
  }
}
```

</details>

## Authentication

No authentication. Every command uses the public, keyless Lichess API. Endpoints that need an OAuth token are not included. Lichess asks clients to make one request at a time and to wait a full minute after HTTP 429; the CLI does this for you.

## Quick Start

```bash
# Check the CLI is installed and configured
lichess-pp-cli doctor --dry-run

# Fetch a public profile
lichess-pp-cli user DrNykterstein --agent

# One-call scouting report
lichess-pp-cli scout DrNykterstein --perf blitz --agent

# What is live on Lichess right now
lichess-pp-cli now --agent

```

## Unique Features

### Player insight
- **`scout`** — One answer with a player's ratings, 7/30/90-day rating change, peak, recent W/D/L form and online status.

  _Reach for this first when asked how a player is doing; it replaces 4 serialized calls._

  ```bash
  lichess-pp-cli scout DrNykterstein --perf blitz --agent
  ```
- **`openings`** — See a player's score by opening and color across recent games.

  _Use for repertoire questions and opponent prep by color._

  ```bash
  lichess-pp-cli openings DrNykterstein --color black --perf blitz --max 100 --agent
  ```
- **`form`** — Wins, draws and losses split by color, speed, how games ended, and opponent strength.

  _Use for questions like how often a player loses on time or against stronger opponents._

  ```bash
  lichess-pp-cli form DrNykterstein --perf blitz --max 100 --agent
  ```
- **`versus`** — Lifetime score between two players, their current ratings side by side, and their recent games.

  _Use when asked whether one player beats another._

  ```bash
  lichess-pp-cli versus DrNykterstein penguingim1 --max 10 --agent
  ```

### Live Lichess
- **`now`** — Featured TV games, live streamers, running arenas and top broadcasts in one payload.

  _Use when asked what is happening on Lichess right now._

  ```bash
  lichess-pp-cli now --agent
  ```
- **`arena-recap`** — Top finishers of an arena plus berserk rate and berserk win rate per player.

  _Use to summarize a finished arena tournament._

  ```bash
  lichess-pp-cli arena-recap 7Dh4UC56 --top 3 --agent
  ```

## Recipes

### Scout a player

```bash
lichess-pp-cli scout DrNykterstein --perf blitz --agent
```

Ratings, recent rating change and form in one call.

### Opening prep against an opponent as Black

```bash
lichess-pp-cli openings penguingim1 --color black --max 100 --agent
```

What the opponent plays with Black and how it scores.

### Top blitz players, names and ratings only

```bash
lichess-pp-cli player top-nb-perf-type 10 --perf-type blitz --agent --select username,perfs.blitz.rating
```

Leaderboard trimmed with --select.

### Who won the arena

```bash
lichess-pp-cli arena-recap 7Dh4UC56 --top 3 --agent
```

Top three finishers with berserk stats.

## Usage

Run `lichess-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `LICHESS_CONFIG_DIR`, `LICHESS_DATA_DIR`, `LICHESS_STATE_DIR`, or `LICHESS_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `LICHESS_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export LICHESS_HOME=/srv/lichess
lichess-pp-cli doctor
```

Under `LICHESS_HOME=/srv/lichess`, the four dirs resolve to `/srv/lichess/config`, `/srv/lichess/data`, `/srv/lichess/state`, and `/srv/lichess/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:LICHESS_HOME = "C:\srv\lichess"
lichess-pp-cli doctor
```

Under `$env:LICHESS_HOME = "C:\srv\lichess"`, the four dirs resolve to `C:\srv\lichess\config`, `C:\srv\lichess\data`, `C:\srv\lichess\state`, and `C:\srv\lichess\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "lichess": {
      "command": "lichess-pp-mcp",
      "env": {
        "LICHESS_HOME": "/srv/lichess"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `LICHESS_DATA_DIR` overrides an explicit `--home` for that kind. Use `LICHESS_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `LICHESS_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `lichess-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `lichess-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `lichess-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `LICHESS_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `LICHESS_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### bot

List bot accounts that are online right now (read-only).

- **`lichess-pp-cli bot`** - Stream the online bot users (https://lichess.org/player/bots) as NDJSON.

### broadcast

Official and top Lichess broadcasts, players and team standings (read-only, no token).

- **`lichess-pp-cli broadcast official`** - Returns active (a round is scheduled or ongoing) official broadcasts sorted by tier. 
After that, returns finished broadcasts sorted by most recent sync time.
Broadcasts are streamed as NDJSON.
- **`lichess-pp-cli broadcast top`** - The same data, in the same order, as can be seen on [https://lichess.org/broadcast](/broadcast).

### cloud-eval

Manage cloud eval

- **`lichess-pp-cli cloud-eval`** - Get the cached evaluation of a position, if available.
Opening positions have more chances of being available. There are about 320 million positions in the database.
Up to 5 variations may be available. Variants are supported.
Use this endpoint to fetch a few positions here and there.
If you want to download a lot of positions, [get the full list](https://database.lichess.org/#evals) from our exported database.

### crosstable

Manage crosstable

- **`lichess-pp-cli crosstable <user1> <user2>`** - Get total number of games, and current score, of any two users.
If the `matchup` flag is provided, and the users are currently playing, also gets the current match game number and scores.

### fide

FIDE players and federations from [their public download](https://ratings.fide.com/download_lists.phtml).

<https://lichess.org/fide>

- **`lichess-pp-cli fide player-get`** - Get information about a FIDE player.
- **`lichess-pp-cli fide player-ratings`** - Historical standard, rapid and blitz ratings of a FIDE player
- **`lichess-pp-cli fide player-search`** - List of FIDE players search results for a query.

### game

Access games played on Lichess.
<https://lichess.org/games>

- **`lichess-pp-cli game <gameId>`** - Download one game in either PGN or JSON format.
Ongoing games are delayed by 3 moves, as to prevent cheat bots from using this API.

### games

Access games played on Lichess.
<https://lichess.org/games>

- **`lichess-pp-cli games <username>`** - Download all games of any user in PGN or NDJSON format.
Games are sorted by reverse chronological order (most recent first).
We recommend streaming the response, for it can be very long.
<https://lichess.org/@/german11> for instance has more than 500,000 games.
The game stream is throttled, depending on who is making the request:
  - Anonymous request: 20 games per second

### player

Manage player

- **`lichess-pp-cli player autocomplete`** - Provides autocompletion options for an incomplete username.
- **`lichess-pp-cli player player`** - Get the top 10 players for each speed and variant.
See <https://lichess.org/player>.
- **`lichess-pp-cli player top-nb-perf-type`** - Get the leaderboard for a single speed or variant (a.k.a. `perfType`).
There is no leaderboard for correspondence or puzzles.
See <https://lichess.org/player/top/bullet>.

### puzzle

The daily puzzle or a single puzzle by ID (public, read-only).

Our collection of puzzles is in the public domain, you can [download it here](https://database.lichess.org/#puzzles).
For a list of our [puzzle themes](https://lichess.org/training/themes) with their description, check out the [theme translation file](https://github.com/ornicar/lila/blob/master/translation/source/puzzleTheme.xml).

- **`lichess-pp-cli puzzle daily`** - Get the daily Lichess puzzle in JSON format.
- **`lichess-pp-cli puzzle id`** - Get a single Lichess puzzle in JSON format.

### simul

Access simuls played on Lichess.
<https://lichess.org/simul>

- **`lichess-pp-cli simul`** - Get recently created, started, finished, simuls.
Created and finished simul lists are not exhaustives, only those with
strong enough host will be listed, the same filter is used to display simuls on https://lichess.org/simul.

### storm

Manage storm

- **`lichess-pp-cli storm <username>`** - Download the Puzzle Storm dashboard of any player as JSON.
Contains the aggregated highscores, and the history of storm runs aggregated by days.
Use `?days=0` if you only care about the highscores.

### streamer

Manage streamer

- **`lichess-pp-cli streamer`** - Get basic info about currently streaming users.
This API is very fast and cheap on lichess side.
So you can call it quite often (like once every 5 seconds).

### swiss

Manage swiss

- **`lichess-pp-cli swiss <id>`** - Get detailed info about a Swiss tournament.

### team

Access and manage Lichess teams and their members.
<https://lichess.org/team>

- **`lichess-pp-cli team all`** - Paginator of the most popular teams.
- **`lichess-pp-cli team search`** - Paginator of team search results for a keyword.
- **`lichess-pp-cli team show`** - Public info about a team. Includes the list of publicly visible leaders.

### tournament

Manage tournament

- **`lichess-pp-cli tournament api-tournament`** - Get recently active and finished tournaments.
This API is used to display the [Lichess tournament schedule](https://lichess.org/tournament).
- **`lichess-pp-cli tournament tournament`** - Get detailed info about recently finished, current, or upcoming tournament's duels, player standings, and other info.

### tv

Access Lichess TV channels and games.
<https://lichess.org/tv> & <https://lichess.org/games>

- **`lichess-pp-cli tv channel-games`** - Get a list of ongoing games for a given TV channel. Similar to [lichess.org/games](https://lichess.org/games).
Available in PGN or NDJSON format, depending on the request `Accept` header.
- **`lichess-pp-cli tv channels`** - Get basic info about the best games being played for each speed and variant,
but also computer games and bot games.
See [lichess.org/tv](https://lichess.org/tv).

### user

Access registered users on Lichess.
<https://lichess.org/player>

- Each user blog exposes an atom (RSS) feed, like <https://lichess.org/@/thibault/blog.atom>
- User blogs mashup feed: https://lichess.org/blog/community.atom
- User blogs mashup feed for a language: https://lichess.org/blog/community/fr.atom

- **`lichess-pp-cli user <username>`** - Read public data of a user.

### users

Access registered users on Lichess.
<https://lichess.org/player>

- Each user blog exposes an atom (RSS) feed, like <https://lichess.org/@/thibault/blog.atom>
- User blogs mashup feed: https://lichess.org/blog/community.atom
- User blogs mashup feed for a language: https://lichess.org/blog/community/fr.atom

- **`lichess-pp-cli users`** - Read the `online`, `playing` and `streaming` flags of several users.
This API is very fast and cheap on lichess side.
So you can call it quite often (like once every 5 seconds).
Use it to track players and know when they're connected on lichess and playing games.


### arena-recap


- **`lichess-pp-cli arena-recap`** - Top finishers of an arena plus berserk rate and berserk win rate per player.


### form


- **`lichess-pp-cli form`** - Wins, draws and losses split by color, speed, how games ended, and opponent strength.


### now


- **`lichess-pp-cli now`** - Featured TV games, live streamers, running arenas and top broadcasts in one payload.


### openings


- **`lichess-pp-cli openings`** - See a player's score by opening and color across recent games.


### scout


- **`lichess-pp-cli scout`** - One answer with a player's ratings, 7/30/90-day rating change, peak, recent W/D/L form and online status.


### versus


- **`lichess-pp-cli versus`** - Lifetime score between two players, their current ratings side by side, and their recent games.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`lichess-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`lichess-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`lichess-pp-cli learnings list`** - Inspect taught rows
- **`lichess-pp-cli learnings forget <query>`** - Undo a teach
- **`lichess-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`lichess-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`lichess-pp-cli teach-pattern`** - Install a query/resource template up front
- **`lichess-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `LICHESS_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `lichess-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
lichess-pp-cli team search

# JSON for scripting and agents
lichess-pp-cli team search --json
# Filter to specific fields
lichess-pp-cli team search --json --select currentPage,currentPageResults,maxPerPage

# Dry run — show the request without sending
lichess-pp-cli team search --dry-run

# Agent mode — JSON + compact + no prompts in one flag
lichess-pp-cli team search --agent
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
lichess-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `lichess-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/lichess-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\lichess-pp-cli\config.toml` on Windows; `--home`, `LICHESS_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `LICHESS_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `LICHESS_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the username or ID with `lichess-pp-cli user <name>` or the matching show command.

### API-specific
- **HTTP 429 Too Many Requests** — Wait 60 seconds; the CLI retries after a full minute. Avoid running several lichess-pp-cli processes in parallel.
- **Game export returns nothing for a user** — Check the username with lichess-pp-cli user <name>; closed or private accounts return no games.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**lichess-mcp**](https://github.com/karayaman/lichess-mcp) — JavaScript (21 stars)
- [**lichess-client**](https://github.com/krmannix/lichess-client) — JavaScript (10 stars)
- [**berserk**](https://github.com/lichess-org/berserk) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
