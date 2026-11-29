# Reddit CLI

**Every Reddit user and subreddit-moderator action from the command line, with a local mirror, offline search, and multi-account OAuth.**

Browse, post, vote, and message as a user; run the full moderator workflow — queue, remove/approve, ban, modmail, modlog, wiki — as a mod. A local SQLite mirror powers offline search and cross-subreddit views (triage, rapsheet, mod-audit) that no single Reddit API call can produce. Multiple accounts are first-class via named --account profiles.

## Install

The recommended path installs both the `reddit-pp-cli` binary and the `pp-reddit` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install reddit
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install reddit --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install reddit --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install reddit --agent claude-code
npx -y @mvanhorn/printing-press-library install reddit --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/cmd/reddit-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/reddit-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install reddit --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-reddit --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-reddit --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install reddit --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/reddit/cmd/reddit-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "reddit": {
      "command": "reddit-pp-mcp",
      "env": {
        "REDDIT_REFRESH_TOKEN": "<your-key>"
      }
    }
  }
}
```

## Authentication

Reddit requires [approved Data API access](https://support.reddithelp.com/hc/en-us/articles/42728983564564-Responsible-Builder-Policy) before use.

Reddit uses OAuth. Register an installed app at reddit.com/prefs/apps, then run 'reddit-pp-cli auth login --account <name>' once per account to capture a refresh token through the browser consent screen. Tokens are stored per named profile and auto-refreshed before each call; switch accounts with --account <name>.

The default scope set includes `mysubreddits`, which `mod-sync`, `triage`, and `rapsheet` need to auto-discover the subreddits you moderate. A refresh token minted by an older build of this CLI will not carry that scope — re-run `auth login` once to re-consent, or pass `--sub <name>` explicitly to skip discovery.

## Quick Start

```bash
# Confirm config and auth wiring before doing anything else.
reddit-pp-cli doctor --dry-run

# Read a subreddit — the most common first action.
reddit-pp-cli subreddit listing programming hot --limit 10

# Populate the local mirror (mod queue, mod log, ban roster, hot posts) so the moderation views work offline.
reddit-pp-cli mod-sync --sub mysubreddit

# One aged queue across every subreddit you moderate.
reddit-pp-cli triage --agent

```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Moderation intelligence from the local mirror
- **`rapsheet`** — See a user's full moderation history across every subreddit you moderate before deciding to ban.

  _Reach for this when weighing a ban and you need one user's cross-sub track record, not their public karma._

  ```bash
  reddit-pp-cli rapsheet spammer_account --agent
  ```
- **`mod-audit`** — Aggregate each moderator's removes, approves, and bans over a window to review workload and consistency.

  _Use this to review co-moderator activity and spot uneven workload; not for actioning items._

  ```bash
  reddit-pp-cli mod-audit --sub mysubreddit --weeks 4 --agent
  ```
- **`queue-age`** — Show how long each unactioned modqueue item has been waiting so nothing rots.

  _Use this to triage the oldest pending items first and enforce a review SLA._

  ```bash
  reddit-pp-cli queue-age --sub mysubreddit --agent
  ```
- **`bans expiring`** — List temporary bans nearing expiry across the subreddits you moderate.

  _Use this to catch temp bans about to lift so you can decide whether to re-ban._

  ```bash
  reddit-pp-cli bans expiring --days 3 --agent
  ```
- **`sub-digest`** — Posts per day, top authors, removal rate, and modqueue depth for a subreddit from the local mirror.

  _Use this for a quick health read on a subreddit you moderate._

  ```bash
  reddit-pp-cli sub-digest mysubreddit --agent
  ```
- **`triage`** — Merge the modqueue across every subreddit you moderate (and across --account profiles) into one aged, sortable view.

  _Use this as the one-stop queue when you moderate several subs; use 'modqueue' for a single sub._

  ```bash
  reddit-pp-cli triage --all-accounts --agent
  ```

### Local search and footprint
- **`watch`** — Regex/keyword scan over synced new posts and comments to catch policy terms across subs.

  _Use this to catch policy or spam terms across synced content; sync first, it is not a live stream._

  ```bash
  reddit-pp-cli watch 'buy now|discord\.gg' --agent
  ```
- **`since`** — Time-windowed diff of your own posts, comments, and karma from local snapshots.

  _Use this to see what changed on your own account recently; use 'user overview' for others._

  ```bash
  reddit-pp-cli since 24h --agent
  ```

## Recipes

### Decide a ban from full history

```bash
reddit-pp-cli rapsheet spammer_account --agent
```

Cross-sub mod history for one user, assembled from the local mirror.

### Triage everything you moderate

```bash
reddit-pp-cli triage --all-accounts --agent --select items.subreddit,items.age_hours,items.title
```

One aged queue across subs and accounts, narrowed to the fields an agent needs.

### Remove a rule-breaking post

```bash
reddit-pp-cli moderate remove --id t3_abc123 --dry-run
```

Preview the removal request before sending; drop --dry-run to act.

### Weekly mod-team review

```bash
reddit-pp-cli mod-audit --sub mysubreddit --weeks 4 --agent
```

Per-moderator removes/approves/bans over the last four weeks.

## Usage

Run `reddit-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `REDDIT_CONFIG_DIR`, `REDDIT_DATA_DIR`, `REDDIT_STATE_DIR`, or `REDDIT_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `REDDIT_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export REDDIT_HOME=/srv/reddit
reddit-pp-cli doctor
```

Under `REDDIT_HOME=/srv/reddit`, the four dirs resolve to `/srv/reddit/config`, `/srv/reddit/data`, `/srv/reddit/state`, and `/srv/reddit/cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "reddit": {
      "command": "reddit-pp-mcp",
      "env": {
        "REDDIT_HOME": "/srv/reddit"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `REDDIT_DATA_DIR` overrides an explicit `--home` for that kind. Use `REDDIT_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `REDDIT_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `reddit-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

## Commands

### access

Bans, mutes, contributors, and moderator invites

- **`reddit-pp-cli access ban`** - Ban a user from a subreddit
- **`reddit-pp-cli access contributor-add`** - Add an approved contributor
- **`reddit-pp-cli access contributor-remove`** - Remove an approved contributor
- **`reddit-pp-cli access moderator-invite`** - Invite a user to moderate
- **`reddit-pp-cli access moderator-remove`** - Remove a moderator
- **`reddit-pp-cli access mute`** - Mute a user in modmail
- **`reddit-pp-cli access unban`** - Unban a user
- **`reddit-pp-cli access unmute`** - Unmute a user

### comment

Reply to a post or comment

- **`reddit-pp-cli comment`** - Post a comment reply to a thing (post or comment fullname)

### delete

Delete your own post or comment

- **`reddit-pp-cli delete`** - Delete a thing you authored

### edit

Edit your own post or comment text

- **`reddit-pp-cli edit`** - Edit the body of your own self-post or comment

### find

Search posts, subreddits, and users

- **`reddit-pp-cli find in-subreddit`** - Search posts within one subreddit
- **`reddit-pp-cli find posts`** - Search posts site-wide
- **`reddit-pp-cli find subreddits`** - Search for subreddits by name/topic
- **`reddit-pp-cli find users`** - Search for users

### flair

Manage user and post flair (moderator)

- **`reddit-pp-cli flair assign`** - Assign flair to a user or post
- **`reddit-pp-cli flair clear`** - Clear all flair templates of a type
- **`reddit-pp-cli flair template-create`** - Create or update a flair template
- **`reddit-pp-cli flair templates`** - List available flair templates

### front

The authenticated user's front page / best listing

- **`reddit-pp-cli front`** - Best posts from the user's subscriptions

### hide

Hide or unhide a post

- **`reddit-pp-cli hide add`** - Hide a post
- **`reddit-pp-cli hide remove`** - Unhide a post

### inbox

Private messages and notifications

- **`reddit-pp-cli inbox list`** - All inbox messages
- **`reddit-pp-cli inbox sent`** - Sent messages
- **`reddit-pp-cli inbox unread`** - Unread inbox messages

### me

The authenticated account

- **`reddit-pp-cli me get`** - Who am I: the current authenticated user
- **`reddit-pp-cli me karma`** - Per-subreddit karma breakdown for the current user
- **`reddit-pp-cli me prefs`** - Account preferences

### me_saved

The authenticated user's saved/voted/hidden history

- **`reddit-pp-cli me-saved downvoted`** - Posts the user downvoted
- **`reddit-pp-cli me-saved hidden`** - Posts the user hid
- **`reddit-pp-cli me-saved saved`** - Posts and comments the user saved
- **`reddit-pp-cli me-saved upvoted`** - Posts the user upvoted

### message

Send and manage private messages

- **`reddit-pp-cli message mark-read`** - Mark an inbox message as read
- **`reddit-pp-cli message send`** - Send a private message to a user

### mine

Subreddits the authenticated user relates to

- **`reddit-pp-cli mine moderator`** - Subreddits the user moderates
- **`reddit-pp-cli mine subscriber`** - Subreddits the user is subscribed to

### moderate

Core moderator actions on posts and comments

- **`reddit-pp-cli moderate approve`** - Approve a post or comment
- **`reddit-pp-cli moderate distinguish`** - Distinguish or sticky a moderator comment
- **`reddit-pp-cli moderate lock`** - Lock a post or comment
- **`reddit-pp-cli moderate marknsfw`** - Mark a post NSFW
- **`reddit-pp-cli moderate remove`** - Remove a post or comment (optionally as spam)
- **`reddit-pp-cli moderate sticky`** - Sticky or unsticky a post in its subreddit
- **`reddit-pp-cli moderate unlock`** - Unlock a post or comment
- **`reddit-pp-cli moderate unmarknsfw`** - Unmark a post NSFW

### modlog

Subreddit moderation log

- **`reddit-pp-cli modlog <subreddit>`** - Moderation actions taken in a subreddit

### modmail

New modmail conversations

- **`reddit-pp-cli modmail archive`** - Archive a modmail conversation
- **`reddit-pp-cli modmail get`** - Read one modmail conversation
- **`reddit-pp-cli modmail list`** - List modmail conversations
- **`reddit-pp-cli modmail reply`** - Reply to a modmail conversation

### modqueue

Moderator review queues for a subreddit

- **`reddit-pp-cli modqueue edited`** - Items edited after posting
- **`reddit-pp-cli modqueue list`** - Items awaiting moderator action
- **`reddit-pp-cli modqueue reports`** - Reported items
- **`reddit-pp-cli modqueue spam`** - Items marked as spam
- **`reddit-pp-cli modqueue unmoderated`** - Items no moderator has reviewed

### post

A single post and its comment tree

- **`reddit-pp-cli post <subreddit> <article>`** - A post with its full comment tree

### roster

List a subreddit's banned, muted, contributor, and moderator users

- **`reddit-pp-cli roster banned`** - Banned users
- **`reddit-pp-cli roster contributors`** - Approved contributors
- **`reddit-pp-cli roster moderators`** - Subreddit moderators
- **`reddit-pp-cli roster muted`** - Muted users

### save

Save or unsave a thing

- **`reddit-pp-cli save add`** - Save a post or comment
- **`reddit-pp-cli save remove`** - Unsave a post or comment

### siteadmin

Subreddit settings (modconfig)

- **`reddit-pp-cli siteadmin`** - Update subreddit settings

### submit

Submit a new post

- **`reddit-pp-cli submit`** - Submit a self (text) or link post to a subreddit

### subreddit

A subreddit: listings, about, rules, and settings

- **`reddit-pp-cli subreddit about`** - Subreddit metadata (subscribers, description, type)
- **`reddit-pp-cli subreddit listing`** - Posts in a subreddit by sort (hot, new, top, rising, controversial)
- **`reddit-pp-cli subreddit rules`** - Subreddit rules (used for moderation context)
- **`reddit-pp-cli subreddit settings`** - Current subreddit settings (modconfig)

### subscribe

Subscribe to or leave a subreddit

- **`reddit-pp-cli subscribe`** - Subscribe (sub) or unsubscribe (unsub) from subreddits

### user

A Reddit user's public profile and history

- **`reddit-pp-cli user about`** - A user's public profile
- **`reddit-pp-cli user comments`** - Comments posted by a user
- **`reddit-pp-cli user overview`** - Combined posts and comments for a user
- **`reddit-pp-cli user submitted`** - Posts submitted by a user

### vote

Vote on a post or comment

- **`reddit-pp-cli vote`** - Upvote (1), downvote (-1), or clear (0) a thing

### wiki

Subreddit wiki (modwiki)

- **`reddit-pp-cli wiki edit`** - Create or edit a wiki page
- **`reddit-pp-cli wiki get`** - Read a wiki page


### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`reddit-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`reddit-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`reddit-pp-cli learnings list`** - Inspect taught rows
- **`reddit-pp-cli learnings forget <query>`** - Undo a teach
- **`reddit-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`reddit-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`reddit-pp-cli teach-pattern`** - Install a query/resource template up front
- **`reddit-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `REDDIT_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `reddit-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
reddit-pp-cli inbox list

# JSON for scripting and agents
reddit-pp-cli inbox list --json

# Filter to specific fields
reddit-pp-cli inbox list --json --select id,name,status

# Dry run — show the request without sending
reddit-pp-cli inbox list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
reddit-pp-cli inbox list --agent
```

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select id,name` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries when a no-op success is acceptable
- **Confirmable** - `--yes` for explicit confirmation of destructive actions
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Freshness

This CLI owns bounded freshness for registered store-backed read command paths. In `--data-source auto` mode, covered commands check the local SQLite store before serving results; stale or missing resources trigger a bounded refresh, and refresh failures fall back to the existing local data with a warning. `--data-source local` never refreshes, and `--data-source live` reads the API without mutating the local store.

Set `REDDIT_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths:
- `reddit-pp-cli inbox`
- `reddit-pp-cli inbox get`
- `reddit-pp-cli inbox list`
- `reddit-pp-cli inbox search`
- `reddit-pp-cli modmail`
- `reddit-pp-cli modmail get`
- `reddit-pp-cli modmail list`
- `reddit-pp-cli modmail search`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
reddit-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `reddit-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/reddit-pp-cli/config.toml`; `--home`, `REDDIT_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `REDDIT_REFRESH_TOKEN` | auth_flow_input | Yes | Set during initial auth setup. |
| `REDDIT_CLIENT_ID` | auth_flow_input | Yes |  |
| `REDDIT_CLIENT_SECRET` | auth_flow_input | No | Set during initial auth setup. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `reddit-pp-cli doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `reddit-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $REDDIT_REFRESH_TOKEN`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401 on every call** — Run 'reddit-pp-cli auth login --account <name>' to mint a fresh refresh token; the access token auto-refreshes from it.
- **429 Too Many Requests** — Reddit's OAuth limit is 100 requests/minute; the client rate-limits automatically — lower --limit or add --after paging for large pulls.
- **Moderation command returns empty** — Run 'reddit-pp-cli mod-sync --sub <sub>' first (flat 'sync' cannot fetch subreddit-scoped mod resources); the cross-sub views read the local mirror. A bare `mod-sync` (no --sub) needs the `mysubreddits` scope — see Authentication if it returns 403.
- **Offline moderation reads** — After `mod-sync`, `modlog <sub>`, `modqueue list <sub>`, `roster banned <sub>`, and `subreddit listing <sub> <sort>` can be re-read with `--data-source local` (no API call). `roster moderators` stays live-only — mod-sync mirrors the ban roster, not the moderator list.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**praw**](https://github.com/praw-dev/praw) — Python (3600 stars)
- [**snoowrap**](https://github.com/not-an-aardvark/snoowrap) — JavaScript (1100 stars)
- [**prawtools**](https://github.com/praw-dev/prawtools) — Python (200 stars)
- [**reddit-cli**](https://github.com/gupsammy/reddit-cli) — Python (20 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
