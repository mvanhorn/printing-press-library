# Mastodon CLI

**Read the public fediverse from any Mastodon instance with no account, plus cross-instance trends, thread trees and hashtag momentum.**

The main keyless Mastodon read endpoints (trends, hashtag and public timelines, accounts, statuses, instance metadata) against any server you point it at. On top: trends compare and instance compare fan out across servers, thread renders conversations as trees, tags pulse ranks hashtag momentum, and a local store powers tags cooccur and offline search.

## Install

The recommended path installs both the `mastodon-pp-cli` binary and the `pp-mastodon` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install mastodon
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install mastodon --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install mastodon --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install mastodon --agent claude-code
npx -y @mvanhorn/printing-press-library install mastodon --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/cmd/mastodon-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/mastodon-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install mastodon --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-mastodon --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-mastodon --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install mastodon --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/mastodon-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/mastodon/cmd/mastodon-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "mastodon": {
      "command": "mastodon-pp-mcp"
    }
  }
}
```

</details>

## Authentication

No authentication. The CLI only uses Mastodon's public read endpoints, so there is no app registration or OAuth. Point it at any server with the MASTODON_BASE_URL environment variable or base_url in the config file (default https://mastodon.social). Some servers, including mastodon.social, disable the unauthenticated public timeline; use another instance for timelines public.

## Quick Start

```bash
# Check config without touching the network
mastodon-pp-cli doctor --dry-run

# What hashtags are trending on the default instance
mastodon-pp-cli trends tags --limit 10

# Latest posts for a hashtag
mastodon-pp-cli timelines tag mastodon --limit 5

# Resolve an account handle to its profile and id
mastodon-pp-cli accounts lookup --acct Gargron

# Compare what two servers are trending
mastodon-pp-cli trends compare --instance mastodon.social --instance fosstodon.org --kind tags

```

## Unique Features

### Across the federation
- **`trends compare`** — See which hashtags, links or posts are trending on several instances at once, with per-instance rank and shared vs unique flags.

  _Reach for this when asked what the fediverse (not one server) is talking about right now._

  ```bash
  mastodon-pp-cli trends compare --instance mastodon.social --instance fosstodon.org --kind tags --agent
  ```
- **`instance compare`** — Compare instances on users, registrations, rules, weekly activity, languages and public domain blocks in one table.

  _Use this when choosing or vetting a server instead of opening each about page._

  ```bash
  mastodon-pp-cli instance compare --instance mastodon.social --instance fosstodon.org --agent
  ```
- **`spread`** — See which instances boosted or favourited a post and who the biggest amplifiers were.

  _Use this to explain how a post traveled across the fediverse._

  ```bash
  mastodon-pp-cli spread 117424335791768954 --agent
  ```

### Reading conversations
- **`thread`** — Read a whole conversation as an indented reply tree with plain text, content warnings and counts.

  _Use this to summarize or quote a discussion without paging through raw context arrays._

  ```bash
  mastodon-pp-cli thread https://mastodon.social/@Gargron/117424335791768954 --agent
  ```
- **`digest`** — Summarize how an account posts: cadence, original/reply/boost mix, top hashtags, linked domains, languages and content-warning count.

  _Use this to vet a source or understand an account quickly without reading its timeline._

  ```bash
  mastodon-pp-cli digest Gargron@mastodon.social --agent
  ```

### Hashtag intelligence
- **`tags pulse`** — Rank hashtags by momentum using their 7-day usage history: totals, today vs average, slope and peak day.

  _Use this to answer whether a topic is rising or fading on the fediverse this week._

  ```bash
  mastodon-pp-cli tags pulse rustlang golang python --agent
  ```
- **`tags cooccur`** — Find the hashtags, accounts and link domains that show up alongside a tag in posts you have synced.

  _Use this after syncing trends and the public timeline to map the community around a topic._

  ```bash
  mastodon-pp-cli tags cooccur rustlang --agent
  ```

## Recipes

### Trending posts, narrowed for an agent

```bash
mastodon-pp-cli trends statuses --limit 5 --agent --select id,url,account.acct,replies_count,reblogs_count,favourites_count
```

Status objects are large; select only the fields you need.

### Read a thread as a tree

```bash
mastodon-pp-cli thread 117424335791768954 --agent
```

Status plus ancestors and descendants as one indented tree.

### Which tags are gaining momentum

```bash
mastodon-pp-cli tags pulse rustlang golang --agent
```

Ranks tags by 7-day slope and today vs average.

### Map a hashtag community

```bash
MASTODON_BASE_URL=https://fosstodon.org mastodon-pp-cli sync --resources trends,timelines
```

Sync trending and public-timeline statuses from an instance whose public timeline is open (mastodon.social only allows trends without a login), then run tags cooccur <tag> to rank related tags and posters.

## Usage

Run `mastodon-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` (mastodon.social) or `data-<host>.db` (other instances) |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `MASTODON_CONFIG_DIR`, `MASTODON_DATA_DIR`, `MASTODON_STATE_DIR`, or `MASTODON_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `MASTODON_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export MASTODON_HOME=/srv/mastodon
mastodon-pp-cli doctor
```

Under `MASTODON_HOME=/srv/mastodon`, the four dirs resolve to `/srv/mastodon/config`, `/srv/mastodon/data`, `/srv/mastodon/state`, and `/srv/mastodon/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:MASTODON_HOME = "C:\srv\mastodon"
mastodon-pp-cli doctor
```

Under `$env:MASTODON_HOME = "C:\srv\mastodon"`, the four dirs resolve to `C:\srv\mastodon\config`, `C:\srv\mastodon\data`, `C:\srv\mastodon\state`, and `C:\srv\mastodon\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "mastodon": {
      "command": "mastodon-pp-mcp",
      "env": {
        "MASTODON_HOME": "/srv/mastodon"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `MASTODON_DATA_DIR` overrides an explicit `--home` for that kind. Use `MASTODON_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `MASTODON_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `mastodon-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db` for mastodon.social, `data-<host>.db` for any other instance, since Mastodon ids are only unique within one server) in the data directory. `instance get`, `instance peers`, the instance description and policy commands, and `timelines tag` always read live, because `sync` never stores them; `timelines public --instance <host>` uses that host's store. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `mastodon-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `mastodon-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `MASTODON_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `MASTODON_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### accounts

Public account profiles, statuses and social graph

- **`mastodon-pp-cli accounts endorsements`** - Accounts this account endorses on its profile
- **`mastodon-pp-cli accounts featured-tags`** - Hashtags the account features on its profile
- **`mastodon-pp-cli accounts followers`** - Accounts following this account
- **`mastodon-pp-cli accounts following`** - Accounts this account follows
- **`mastodon-pp-cli accounts get`** - Get an account by ID
- **`mastodon-pp-cli accounts lookup`** - Resolve a handle (user or user@domain) to an account
- **`mastodon-pp-cli accounts statuses`** - Public statuses posted by an account

### custom-emojis

Custom emojis available on the instance

- **`mastodon-pp-cli custom-emojis`** - List custom emojis

### directory

Profile directory of discoverable accounts

- **`mastodon-pp-cli directory`** - List accounts in the profile directory

### discover

Search accounts and hashtags (status results need login and are not returned)

- **`mastodon-pp-cli discover`** - Search accounts and hashtags by text

### instance

Instance metadata, rules, policies and activity

- **`mastodon-pp-cli instance activity`** - Weekly statuses, logins and registrations for the last 12 weeks
- **`mastodon-pp-cli instance domain-blocks`** - Domains this instance has publicly moderated
- **`mastodon-pp-cli instance extended-description`** - Extended server description (HTML)
- **`mastodon-pp-cli instance get`** - Instance metadata: domain, version, usage, registrations, contact
- **`mastodon-pp-cli instance peers`** - Domains this instance has federated with
- **`mastodon-pp-cli instance privacy-policy`** - Privacy policy (HTML)
- **`mastodon-pp-cli instance rules`** - Server rules
- **`mastodon-pp-cli instance terms-of-service`** - Current terms of service (HTML)
- **`mastodon-pp-cli instance translation-languages`** - Supported translation language pairs

### oembed

oEmbed metadata for a status URL

- **`mastodon-pp-cli oembed`** - oEmbed embed HTML and metadata for a status URL

### statuses

Single statuses, threads and engagement

- **`mastodon-pp-cli statuses context`** - Ancestors and descendants of a status (raw thread arrays)
- **`mastodon-pp-cli statuses favourited-by`** - Accounts that favourited a status
- **`mastodon-pp-cli statuses get`** - Get a status by ID
- **`mastodon-pp-cli statuses history`** - Edit history of a status
- **`mastodon-pp-cli statuses reblogged-by`** - Accounts that boosted a status

### tags

Hashtag information

- **`mastodon-pp-cli tags <name>`** - Hashtag info with 7-day usage history

### timelines

Public and hashtag timelines

- **`mastodon-pp-cli timelines public`** - Public timeline (some instances, including mastodon.social, require login for this)
- **`mastodon-pp-cli timelines tag`** - Public statuses containing a hashtag

### trends

Trending statuses, hashtags and links on the instance

- **`mastodon-pp-cli trends links`** - Trending links (news articles) shared on this instance
- **`mastodon-pp-cli trends statuses`** - Trending statuses (posts) on this instance
- **`mastodon-pp-cli trends tags`** - Trending hashtags with 7-day usage history


### digest


- **`mastodon-pp-cli digest`** - Summarize how an account posts: cadence, original/reply/boost mix, top hashtags, linked domains, languages and content-warning count.


### instance


- **`mastodon-pp-cli instance compare`** - Compare instances on users, registrations, rules, weekly activity, languages and public domain blocks in one table.


### spread


- **`mastodon-pp-cli spread`** - See which instances boosted or favourited a post and who the biggest amplifiers were.


### tags


- **`mastodon-pp-cli tags pulse`** - Rank hashtags by momentum using their 7-day usage history: totals, today vs average, slope and peak day.

- **`mastodon-pp-cli tags cooccur`** - Find the hashtags, accounts and link domains that show up alongside a tag in posts you have synced.


### thread


- **`mastodon-pp-cli thread`** - Read a whole conversation as an indented reply tree with plain text, content warnings and counts.


### trends


- **`mastodon-pp-cli trends compare`** - See which hashtags, links or posts are trending on several instances at once, with per-instance rank and shared vs unique flags.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`mastodon-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`mastodon-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`mastodon-pp-cli learnings list`** - Inspect taught rows
- **`mastodon-pp-cli learnings forget <query>`** - Undo a teach
- **`mastodon-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`mastodon-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`mastodon-pp-cli teach-pattern`** - Install a query/resource template up front
- **`mastodon-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `MASTODON_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `mastodon-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
mastodon-pp-cli accounts get 1

# JSON for scripting and agents
mastodon-pp-cli accounts get 1 --json
# Filter to specific fields
mastodon-pp-cli accounts get 1 --json --select id,username,acct

# Dry run — show the request without sending
mastodon-pp-cli accounts get 1 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
mastodon-pp-cli accounts get 1 --agent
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
mastodon-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `mastodon-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/mastodon-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\mastodon-pp-cli\config.toml` on Windows; `--home`, `MASTODON_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `MASTODON_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `MASTODON_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct

### API-specific
- **timelines public returns 422 'This method requires an authenticated user'** — That server disables the anonymous public timeline; rerun with MASTODON_BASE_URL=https://fosstodon.org or use timelines tag
- **HTTP 429 Too Many Requests** — Mastodon allows 300 requests per 5 minutes per IP; lower --max-pages or wait for the reset
- **accounts lookup returns 404 for a remote user** — Pass the full handle (user@domain) or query the user's home instance with MASTODON_BASE_URL=https://<their-instance>

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**toot**](https://github.com/ihabunek/toot) — Python (1331 stars)
- [**madonctl**](https://github.com/McKael/madonctl) — Go (201 stars)
- [**mastodon-openapi**](https://github.com/abraham/mastodon-openapi) — TypeScript (20 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
