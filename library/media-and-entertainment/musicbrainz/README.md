# MusicBrainz CLI

**The open music graph for agents: search, discographies, tracklists, credits and identifier resolution, with the 1 req/s rule built in.**

Search, lookup and browse endpoints for every core MusicBrainz entity, plus compound commands like discography, tracklist, credits and resolve that answer common music questions in one call. Requests are paced at MusicBrainz's 1 request/second limit (shared across processes on one machine) and carry a descriptive User-Agent, which keeps agents clear of 503 throttling.

## Install

The recommended path installs both the `musicbrainz-pp-cli` binary and the `pp-musicbrainz` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install musicbrainz
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install musicbrainz --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install musicbrainz --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install musicbrainz --agent claude-code
npx -y @mvanhorn/printing-press-library install musicbrainz --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/cmd/musicbrainz-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/musicbrainz-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install musicbrainz --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-musicbrainz --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-musicbrainz --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install musicbrainz --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/musicbrainz-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/cmd/musicbrainz-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "musicbrainz": {
      "command": "musicbrainz-pp-mcp"
    }
  }
}
```

</details>

## Quick Start

```bash
# Check config without touching the network
musicbrainz-pp-cli doctor --dry-run

# Find the artist MBID
musicbrainz-pp-cli artist search radiohead --limit 3

# Studio albums in release order
musicbrainz-pp-cli discography radiohead --type album

# Full tracklist with ISRCs for one edition
musicbrainz-pp-cli tracklist 52709206-8816-3c12-9ff6-f957f2f1eecf

# Turn an ISRC into recordings
musicbrainz-pp-cli resolve GBAYE9701376

```

## Unique Features

### Answers in one command
- **`discography`** — Get an artist's albums, EPs and singles the way the website shows them, sorted by first release date.

  _Reach for this whenever someone asks for an artist's discography instead of chaining search and browse calls._

  ```bash
  musicbrainz-pp-cli discography radiohead --type album --secondary none --agent
  ```
- **`tracklist`** — Get the full disc/track listing of an album edition with lengths and ISRCs.

  _Use it for tagging or verifying an album's tracks without remembering inc= values._

  ```bash
  musicbrainz-pp-cli tracklist 52709206-8816-3c12-9ff6-f957f2f1eecf --agent
  ```

### Relationship graph
- **`credits`** — See who performed on, produced, engineered or wrote a recording or release.

  _Answers 'who played on / produced this' in one call instead of three relationship lookups._

  ```bash
  musicbrainz-pp-cli credits 9f9cf187-d6f9-437f-9d98-d59cdbd52757 --agent
  ```
- **`members`** — List a band's members over time with instruments and active dates.

  _Answers 'who is in this band' without parsing dozens of unrelated relationships._

  ```bash
  musicbrainz-pp-cli members radiohead --agent
  ```
- **`versions`** — Find covers, live takes and other recordings of the same song.

  _Use it for 'who covered this song' questions._

  ```bash
  musicbrainz-pp-cli versions 9f9cf187-d6f9-437f-9d98-d59cdbd52757 --agent
  ```

### Identifier resolution
- **`match`** — Find the right recording MBID from just an artist and title, optionally a duration.

  _Use it to join free-text catalogs to MusicBrainz without writing ranking code._

  ```bash
  musicbrainz-pp-cli match "Radiohead" "Paranoid Android" --duration 6:23 --agent
  ```
- **`resolve`** — Turn any ISRC, ISWC, disc ID, MBID or external URL into MusicBrainz entities.

  _Use it whenever you already hold an identifier and need the MusicBrainz entity._

  ```bash
  musicbrainz-pp-cli resolve GBAYE9701376 --agent
  ```
- **`xref`** — Get Wikidata, Discogs, Spotify, AllMusic, Bandcamp and official-site IDs for an entity.

  _Use it to build crosswalks between MusicBrainz and other catalogs._

  ```bash
  musicbrainz-pp-cli xref artist a74b1b7f-71a5-4011-9441-d0b5e4122711 --agent
  ```

## Recipes

### Album discography

```bash
musicbrainz-pp-cli discography radiohead --type album --secondary none --agent
```

Studio albums only (no live, compilation or remix groups), sorted by first release date.

### Narrow a big lookup

```bash
musicbrainz-pp-cli release get 52709206-8816-3c12-9ff6-f957f2f1eecf --inc recordings+labels --agent --select title,date,country,label-info.label.name
```

Release lookups are large; --select keeps only the fields you need.

### Who played on it

```bash
musicbrainz-pp-cli credits 9f9cf187-d6f9-437f-9d98-d59cdbd52757 --agent
```

Performer, producer and writer credits for one recording.

### Map a link

```bash
musicbrainz-pp-cli resolve https://www.radiohead.com/ --agent
```

Find which MusicBrainz entities link to an external URL.

## Usage

Run `musicbrainz-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `MUSICBRAINZ_CONFIG_DIR`, `MUSICBRAINZ_DATA_DIR`, `MUSICBRAINZ_STATE_DIR`, or `MUSICBRAINZ_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `MUSICBRAINZ_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export MUSICBRAINZ_HOME=/srv/musicbrainz
musicbrainz-pp-cli doctor
```

Under `MUSICBRAINZ_HOME=/srv/musicbrainz`, the four dirs resolve to `/srv/musicbrainz/config`, `/srv/musicbrainz/data`, `/srv/musicbrainz/state`, and `/srv/musicbrainz/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:MUSICBRAINZ_HOME = "C:\srv\musicbrainz"
musicbrainz-pp-cli doctor
```

Under `$env:MUSICBRAINZ_HOME = "C:\srv\musicbrainz"`, the four dirs resolve to `C:\srv\musicbrainz\config`, `C:\srv\musicbrainz\data`, `C:\srv\musicbrainz\state`, and `C:\srv\musicbrainz\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "musicbrainz": {
      "command": "musicbrainz-pp-mcp",
      "env": {
        "MUSICBRAINZ_HOME": "/srv/musicbrainz"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `MUSICBRAINZ_DATA_DIR` overrides an explicit `--home` for that kind. Use `MUSICBRAINZ_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `MUSICBRAINZ_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `musicbrainz-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `musicbrainz-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `musicbrainz-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `MUSICBRAINZ_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `MUSICBRAINZ_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### area

Search, look up, and browse MusicBrainz areas

- **`musicbrainz-pp-cli area get`** - Look up one area by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli area search`** - Search areas with Lucene query syntax

### artist

Search, look up, and browse MusicBrainz artists

- **`musicbrainz-pp-cli artist get`** - Look up one artist by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli artist list`** - Browse artists directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli artist search`** - Search artists with Lucene query syntax

### discid

Resolve CD disc IDs and TOCs to releases

- **`musicbrainz-pp-cli discid <discid>`** - Find releases for a CD disc ID, or fuzzy-match a TOC (pass '-' as disc ID with --toc)

### event

Search, look up, and browse MusicBrainz events

- **`musicbrainz-pp-cli event get`** - Look up one event by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli event list`** - Browse events directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli event search`** - Search events with Lucene query syntax

### genre

MusicBrainz genre vocabulary

- **`musicbrainz-pp-cli genre all`** - List every genre MusicBrainz recognizes (paged)
- **`musicbrainz-pp-cli genre get`** - Look up a genre by MBID

### instrument

Search, look up, and browse MusicBrainz instruments

- **`musicbrainz-pp-cli instrument get`** - Look up one instrument by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli instrument search`** - Search instruments with Lucene query syntax

### isrc

Resolve ISRC codes to recordings

- **`musicbrainz-pp-cli isrc <isrc>`** - List every recording carrying an ISRC (International Standard Recording Code)

### iswc

Resolve ISWC codes to works

- **`musicbrainz-pp-cli iswc <iswc>`** - List every work carrying an ISWC (International Standard Musical Work Code)

### label

Search, look up, and browse MusicBrainz labels

- **`musicbrainz-pp-cli label get`** - Look up one label by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli label list`** - Browse labels directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli label search`** - Search labels with Lucene query syntax

### place

Search, look up, and browse MusicBrainz places

- **`musicbrainz-pp-cli place get`** - Look up one place by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli place list`** - Browse places directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli place search`** - Search places with Lucene query syntax

### recording

Search, look up, and browse MusicBrainz recordings

- **`musicbrainz-pp-cli recording get`** - Look up one recording by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli recording list`** - Browse recordings directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli recording search`** - Search recordings with Lucene query syntax

### release

Search, look up, and browse MusicBrainz releases

- **`musicbrainz-pp-cli release get`** - Look up one release by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli release list`** - Browse releases directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli release search`** - Search releases with Lucene query syntax

### release-group

Search, look up, and browse MusicBrainz release groups

- **`musicbrainz-pp-cli release-group get`** - Look up one release group by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli release-group list`** - Browse release groups directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli release-group search`** - Search release groups with Lucene query syntax

### series

Search, look up, and browse MusicBrainz series

- **`musicbrainz-pp-cli series get`** - Look up one series by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli series search`** - Search series with Lucene query syntax

### url

Resolve external URLs (Spotify, Discogs, Wikidata, official sites) to MusicBrainz URL entities and their relationships

- **`musicbrainz-pp-cli url get`** - Look up a URL entity by MBID
- **`musicbrainz-pp-cli url lookup`** - Find the MusicBrainz URL entity for a literal web address and see which artists/releases link to it

### work

Search, look up, and browse MusicBrainz works

- **`musicbrainz-pp-cli work get`** - Look up one work by MBID, with optional inc= subqueries and relationships
- **`musicbrainz-pp-cli work list`** - Browse works directly linked to another entity (pass one linked-entity MBID flag)
- **`musicbrainz-pp-cli work search`** - Search works with Lucene query syntax


### credits


- **`musicbrainz-pp-cli credits`** - See who performed on, produced, engineered or wrote a recording or release.


### discography


- **`musicbrainz-pp-cli discography`** - Get an artist's albums, EPs and singles the way the website shows them, sorted by first release date.


### match


- **`musicbrainz-pp-cli match`** - Find the right recording MBID from just an artist and title, optionally a duration.


### members


- **`musicbrainz-pp-cli members`** - List a band's members over time with instruments and active dates.


### resolve


- **`musicbrainz-pp-cli resolve`** - Turn any ISRC, ISWC, disc ID, MBID or external URL into MusicBrainz entities.


### tracklist


- **`musicbrainz-pp-cli tracklist`** - Get the full disc/track listing of an album edition with lengths and ISRCs.


### versions


- **`musicbrainz-pp-cli versions`** - Find covers, live takes and other recordings of the same song.


### cover

Cover Art Archive images for a release or release group

- **`musicbrainz-pp-cli cover <mbid>`** - List front, back and booklet images; `--group` for a release-group MBID, `--front` for the front cover only

### xref


- **`musicbrainz-pp-cli xref`** - Get Wikidata, Discogs, Spotify, AllMusic, Bandcamp and official-site IDs for an entity.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`musicbrainz-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`musicbrainz-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`musicbrainz-pp-cli learnings list`** - Inspect taught rows
- **`musicbrainz-pp-cli learnings forget <query>`** - Undo a teach
- **`musicbrainz-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`musicbrainz-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`musicbrainz-pp-cli teach-pattern`** - Install a query/resource template up front
- **`musicbrainz-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `MUSICBRAINZ_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `musicbrainz-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
musicbrainz-pp-cli area get f03d09b3-39dc-4083-afd6-159e3f0d462f

# JSON for scripting and agents
musicbrainz-pp-cli area get f03d09b3-39dc-4083-afd6-159e3f0d462f --json
# Filter to specific fields
musicbrainz-pp-cli area get f03d09b3-39dc-4083-afd6-159e3f0d462f --json --select id,name,title

# Dry run — show the request without sending
musicbrainz-pp-cli area get f03d09b3-39dc-4083-afd6-159e3f0d462f --dry-run

# Agent mode — JSON + compact + no prompts in one flag
musicbrainz-pp-cli area get f03d09b3-39dc-4083-afd6-159e3f0d462f --agent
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

MusicBrainz lists entities only for a search query or a linked-entity browse, so a bare `sync` copies the genre vocabulary only. Scope any other resource: `musicbrainz-pp-cli sync --resources artist --resource-param artist:query=radiohead` or `musicbrainz-pp-cli sync --resources release-group --resource-param release-group:artist=a74b1b7f-71a5-4011-9441-d0b5e4122711`. An unscoped resource is refused with exit 2.

- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
musicbrainz-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `musicbrainz-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/musicbrainz-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\musicbrainz-pp-cli\config.toml` on Windows; `--home`, `MUSICBRAINZ_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `MUSICBRAINZ_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `MUSICBRAINZ_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Use `<entity> search` to find an MBID, then `<entity> get <mbid>`

### API-specific
- **HTTP 503 'server is currently busy'** — You exceeded MusicBrainz's 1 request/second limit; the CLI retries automatically, so avoid running several copies in parallel
- **A lookup returns Not Found** — Check that you passed an MBID for the right entity type, e.g. a release-group MBID to 'release-group get', not 'release get'

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**musicbrainz-api**](https://github.com/Borewit/musicbrainz-api) — TypeScript
- [**mcp-musicbrainz**](https://github.com/zas/mcp-musicbrainz) — Python
- [**musicbrainz-mcp-server**](https://github.com/cyanheads/musicbrainz-mcp-server) — TypeScript
- [**musicbrainzngs**](https://github.com/alastair/python-musicbrainzngs) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
