# Bluesky CLI

**Read Bluesky without logging in: profiles, feeds, threads, search, and social graphs, plus follower diffs, amplifier rankings, and thread unrolling.**

Every keyless Bluesky AppView read in one agent-native CLI. post flatten turns threads into citable rows, graph diff tracks follower changes across runs, fresh turns a saved search into a new-posts-only alert, and the other analysis commands take bsky.app URLs, handles, or DIDs directly.

Learn more at [Bluesky](https://bsky.app).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `bluesky-pp-cli` binary and the `pp-bluesky` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install bluesky
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install bluesky --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install bluesky --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install bluesky --agent claude-code
npx -y @mvanhorn/printing-press-library install bluesky --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/cmd/bluesky-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/bluesky-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install bluesky --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-bluesky --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-bluesky --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install bluesky --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/bluesky-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/bluesky/cmd/bluesky-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "bluesky": {
      "command": "bluesky-pp-mcp"
    }
  }
}
```

</details>

## Authentication

No account, app password, or API key is needed. Every command reads the public Bluesky AppView (public.api.bsky.app); post search goes to api.bsky.app because the public cache host rejects it. Without auth, post search returns only the first page of results.

## Quick Start

```bash
# Check the CLI is installed and configured.
bluesky-pp-cli doctor --dry-run

# Look up a profile by handle.
bluesky-pp-cli actor get --actor bsky.app

# Read an account's latest posts.
bluesky-pp-cli feed author --actor bsky.app --limit 5

# Search posts by keyword.
bluesky-pp-cli post search --q atproto --limit 10

# Turn a thread into flat rows.
bluesky-pp-cli post flatten https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l

```

## Unique Features

### Agent-shaped reads
- **`post flatten`** — Turn any Bluesky thread URL into flat, ordered, citable rows, or unroll just the author's self-thread.

  _Reach for this when an agent needs a thread's text without parsing nested replies._

  ```bash
  bluesky-pp-cli post flatten https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l --author-only --agent
  ```
- **`activity`** — See an account's posting mix, posts per day, top posts, hashtags, and link domains over a time window.

  _Use it to profile an account's recent behavior in one call instead of paging feeds._

  ```bash
  bluesky-pp-cli activity bsky.app --since 30d --agent
  ```

### Local state that compounds
- **`graph diff`** — Find out who followed or unfollowed an account since the last time you checked (unfollows are reported only when both runs read the full list).

  _Use it for recurring follower-change reports without a login._

  ```bash
  bluesky-pp-cli graph diff bsky.app --edge follows --agent
  ```
- **`fresh`** — Re-run a post search (first page, up to 100 posts) and get only posts that earlier runs of the same query did not return.

  _Use it for monitoring a keyword over time without re-reading old results._

  ```bash
  bluesky-pp-cli fresh "atproto" --agent
  ```

### Cross-call joins
- **`post amplifiers`** — Rank a post's reposters and quoters by follower count (first 100 of each by default; raise --max-pages for more).

  _Use it to see who actually spread a post, by reach._

  ```bash
  bluesky-pp-cli post amplifiers https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l --limit 20 --agent
  ```
- **`graph overlap`** — Compare two accounts' followers or follows: shared accounts, counts, and Jaccard similarity over the pages read (check the complete flags before treating them as totals).

  _Use it to measure how much two accounts' audiences overlap._

  ```bash
  bluesky-pp-cli graph overlap bsky.app did:plc:oky5czdrnfjpqslsw2a5iclo --edge follows --max-pages 3 --agent
  ```
- **`starterpack members`** — Get the full member roster of a starter pack, enriched with follower and post counts.

  _Use it to audit who is in a starter pack and how big their audiences are._

  ```bash
  bluesky-pp-cli starterpack members at://did:plc:z72i7hdynmk6r22z27h6tvur/app.bsky.graph.starterpack/3mzdvli2fkq23 --agent
  ```

## Recipes

### Unroll an author's thread

```bash
bluesky-pp-cli post flatten https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l --author-only --agent
```

Returns the root author's self-reply chain as ordered rows.

### Compact profile fields

```bash
bluesky-pp-cli actor get --actor bsky.app --agent --select handle,displayName,followersCount,postsCount
```

Narrows a large profile payload to the fields an agent needs.

### Who spread a post

```bash
bluesky-pp-cli post amplifiers https://bsky.app/profile/bsky.app/post/3l6oveex3ii2l --limit 20 --agent
```

Ranks reposters and quoters by follower count.

### Weekly follower changes

```bash
bluesky-pp-cli graph diff bsky.app --edge follows --agent
```

First run records a baseline; later runs list accounts added and removed. Removals appear only when both runs read the full list (removed_tracked true), so pick an edge small enough to scan or raise --max-pages.

## Usage

Run `bluesky-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `BLUESKY_CONFIG_DIR`, `BLUESKY_DATA_DIR`, `BLUESKY_STATE_DIR`, or `BLUESKY_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `BLUESKY_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export BLUESKY_HOME=/srv/bluesky
bluesky-pp-cli doctor
```

Under `BLUESKY_HOME=/srv/bluesky`, the four dirs resolve to `/srv/bluesky/config`, `/srv/bluesky/data`, `/srv/bluesky/state`, and `/srv/bluesky/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:BLUESKY_HOME = "C:\srv\bluesky"
bluesky-pp-cli doctor
```

Under `$env:BLUESKY_HOME = "C:\srv\bluesky"`, the four dirs resolve to `C:\srv\bluesky\config`, `C:\srv\bluesky\data`, `C:\srv\bluesky\state`, and `C:\srv\bluesky\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "bluesky": {
      "command": "bluesky-pp-mcp",
      "env": {
        "BLUESKY_HOME": "/srv/bluesky"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `BLUESKY_DATA_DIR` overrides an explicit `--home` for that kind. Use `BLUESKY_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `BLUESKY_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `bluesky-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `bluesky-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `bluesky-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `BLUESKY_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync`, `workflow archive`, `fresh`, and `graph diff` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `BLUESKY_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### actor

Look up and search Bluesky profiles

- **`bluesky-pp-cli actor get`** - Get detailed profile view of an actor.
- **`bluesky-pp-cli actor get-many`** - Get detailed profile views of multiple actors.
- **`bluesky-pp-cli actor search`** - Find actors (profiles) matching search criteria.
- **`bluesky-pp-cli actor typeahead`** - Find actor suggestions for a prefix search term.

### feed

Read author feeds, custom feeds, and feed generators

- **`bluesky-pp-cli feed actor`** - Get a list of feeds (feed generator records) created by the actor (in the actor's repo).
- **`bluesky-pp-cli feed author`** - Get a view of an actor's 'author feed' (post and reposts by the author).
- **`bluesky-pp-cli feed generator`** - Get information about a feed generator.
- **`bluesky-pp-cli feed generators`** - Get information about a list of feed generators.
- **`bluesky-pp-cli feed get`** - Get a hydrated feed from an actor's selected feed generator.
- **`bluesky-pp-cli feed list`** - Get a feed of recent posts from a list (posts and reposts from any actors on the list).
- **`bluesky-pp-cli feed suggested`** - Get a list of suggested feeds (feed generators) for the requesting account.

### graph

Read followers, follows, and relationships

- **`bluesky-pp-cli graph followers`** - Enumerates accounts which follow a specified account (actor).
- **`bluesky-pp-cli graph follows`** - Enumerates accounts which a specified account (actor) follows.
- **`bluesky-pp-cli graph relationships`** - Enumerates public relationships between one account, and a list of other accounts.
- **`bluesky-pp-cli graph suggested-follows`** - Enumerates follows similar to a given account (actor).

### identity

Resolve handles to DIDs

- **`bluesky-pp-cli identity`** - Resolves an atproto handle (hostname) to a DID.

### labeler

Read labeler (moderation service) declarations

- **`bluesky-pp-cli labeler`** - Get information about a list of labeler services.

### list

Read user-curated lists

- **`bluesky-pp-cli list by-actor`** - Enumerates the lists created by a specified account (actor).
- **`bluesky-pp-cli list get`** - Gets a 'view' (with additional context) of a specified list.

### post

Read posts, threads, likes, reposts, quotes, and search posts

- **`bluesky-pp-cli post get`** - Gets post views for a specified list of posts (by AT-URI).
- **`bluesky-pp-cli post likes`** - Get like records which reference a subject (by AT-URI and CID).
- **`bluesky-pp-cli post quotes`** - Get a list of quotes for a given post.
- **`bluesky-pp-cli post reposted-by`** - Get a list of reposts for a given post.
- **`bluesky-pp-cli post search`** - Find posts matching search criteria, returning views of those posts.
- **`bluesky-pp-cli post thread`** - Get posts in a thread.

### record

Read a raw AT Protocol record

- **`bluesky-pp-cli record`** - Get a single record from a repository.

### starterpack

Read and search starter packs

- **`bluesky-pp-cli starterpack by-actor`** - Get a list of starter packs created by the actor.
- **`bluesky-pp-cli starterpack get`** - Gets a view of a starter pack.
- **`bluesky-pp-cli starterpack get-many`** - Get views for a list of starter packs.
- **`bluesky-pp-cli starterpack search`** - Find starter packs matching search criteria.

### trends

Read trending topics and popular feeds

- **`bluesky-pp-cli trends list`** - Get the current trends on the network.
- **`bluesky-pp-cli trends popular-feeds`** - An unspecced view of globally popular feed generators.
- **`bluesky-pp-cli trends topics`** - Get a list of trending topics.


### activity


- **`bluesky-pp-cli activity`** - See an account's posting mix, posts per day, top posts, hashtags, and link domains over a time window.


### fresh


- **`bluesky-pp-cli fresh`** - Re-run a post search (first page, up to 100 posts) and get only posts that earlier runs of the same query did not return.


### graph


- **`bluesky-pp-cli graph diff`** - Find out who followed or unfollowed an account since the last time you checked (unfollows are reported only when both runs read the full list).

- **`bluesky-pp-cli graph overlap`** - Compare two accounts' followers or follows: shared accounts, counts, and Jaccard similarity over the pages read (check the complete flags before treating them as totals).


### post


- **`bluesky-pp-cli post flatten`** - Turn any Bluesky thread URL into flat, ordered, citable rows, or unroll just the author's self-thread.

- **`bluesky-pp-cli post amplifiers`** - Rank a post's reposters and quoters by follower count (first 100 of each by default; raise --max-pages for more).


### starterpack


- **`bluesky-pp-cli starterpack members`** - Get the full member roster of a starter pack, enriched with follower and post counts.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`bluesky-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`bluesky-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`bluesky-pp-cli learnings list`** - Inspect taught rows
- **`bluesky-pp-cli learnings forget <query>`** - Undo a teach
- **`bluesky-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`bluesky-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`bluesky-pp-cli teach-pattern`** - Install a query/resource template up front
- **`bluesky-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `BLUESKY_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `bluesky-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
bluesky-pp-cli actor get --actor example-value

# JSON for scripting and agents
bluesky-pp-cli actor get --actor example-value --json
# Filter to specific fields
bluesky-pp-cli actor get --actor example-value --json --select associated,avatar,banner

# Dry run — show the request without sending
bluesky-pp-cli actor get --actor example-value --dry-run

# Agent mode — JSON + compact + no prompts in one flag
bluesky-pp-cli actor get --actor example-value --agent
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
bluesky-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `bluesky-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/bluesky-appview-public-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\bluesky-pp-cli\config.toml` on Windows; `--home`, `BLUESKY_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `BLUESKY_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `BLUESKY_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **post search returns HTTP 403** — Drop --cursor; unauthenticated search only serves the first page.
- **Profile not found for a handle** — Check the handle with `bluesky-pp-cli identity --handle <handle>`.
- **HTTP 429 rate limited** — Lower request pace with --rate-limit 2 and retry.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**bsky-mcp-server**](https://github.com/brianellin/bsky-mcp-server) — TypeScript (51 stars)
- [**mattn/bsky**](https://github.com/mattn/bsky) — Go
- [**goat**](https://github.com/bluesky-social/goat) — Go
- [**atproto (TypeScript SDK)**](https://github.com/bluesky-social/atproto) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
