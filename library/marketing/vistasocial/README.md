# Vista Social CLI

**Vista Social from the terminal through official OAuth, with scoped local history and publishing checks.**

Use the official MCP connection without an API add-on, or use REST when a workspace API key is available. Inspect typed platform operations and compare retained local snapshots with explicit freshness and completeness.

Learn more at [Vista Social](https://vistasocial.com).

Created by [@bobeglz](https://github.com/bobeglz) (bobe).

## Install

The recommended path installs both the `vistasocial-pp-cli` binary and the `pp-vistasocial` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install vistasocial
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install vistasocial --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install vistasocial --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install vistasocial --agent claude-code
npx -y @mvanhorn/printing-press-library install vistasocial --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/cmd/vistasocial-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/vistasocial-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install vistasocial --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-vistasocial --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-vistasocial --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install vistasocial --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/vistasocial-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Authenticate the local CLI with `vistasocial-pp-cli auth login` for OAuth. Use `VISTA_SOCIAL_API_KEY` only when the workspace has API-key access and REST is required.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

Install the MCP server binary via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/cmd/vistasocial-pp-mcp@latest
```

Authenticate the CLI with OAuth first; the MCP process reads the same private local credential files. Add this to the Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "vistasocial": {
      "command": "vistasocial-pp-mcp"
    }
  }
}
```

</details>

## Authentication

Live operations require OAuth login or a workspace API key. Run vistasocial-pp-cli auth login for the official hosted MCP using PKCE and a loopback callback, then auth status --agent. Optional REST reads VISTA_SOCIAL_API_KEY or auth set-token; the workspace plan must include API-key access. A configured REST key takes precedence; REST errors do not silently switch accounts or transports. OAuth credentials are stored privately next to config.toml in config.toml.oauth.json, separately from code, SQLite and manuscripts.

## Quick Start

```bash
# Check setup safely before credentials.
vistasocial-pp-cli doctor --dry-run

# Discover the capabilities available to the authenticated account.
vistasocial-pp-cli remote tools --agent

# Confirm the active account without changing data.
vistasocial-pp-cli api call me --agent

```

## Unique Features

### Publishing checks
- **`ops coverage`** — Find profile/day publishing shortfalls against an explicit target.

  _Weekly planning_

  ```bash
  vistasocial-pp-cli ops coverage --from 2026-11-02 --to 2026-11-08 --timezone America/Monterrey --minimum 1 --agent
  ```
- **`ops collisions`** — Find distinct scheduled posts sharing a profile and instant.

  _Before calendar approval_

  ```bash
  vistasocial-pp-cli ops collisions --agent
  ```
- **`ops readiness`** — Find scheduled posts exposed to unhealthy or unknown profile connection status.

  _Before publishing handoff_

  ```bash
  vistasocial-pp-cli ops readiness --agent
  ```

### Account follow-up
- **`ops waiting`** — List oldest unanswered inbound items with profile and evidence links.

  _Daily community triage_

  ```bash
  vistasocial-pp-cli ops waiting --older-than 24h --agent
  ```
- **`ops changes`** — Compare two compatible observations without confusing scope departure with deletion.

  _Review follow-up after two matching snapshots_

  ```bash
  vistasocial-pp-cli ops changes --agent
  ```

## Recipes

### Inspect a compact profile response

```bash
vistasocial-pp-cli api call profilesSearch --input '{}' --agent --select data
```

Narrow the live response before further analysis.

### Find matching time slots

```bash
vistasocial-pp-cli ops collisions --agent
```

Inspect only observed distinct scheduled publications on the same profile.

### Read an old unanswered queue

```bash
vistasocial-pp-cli ops waiting --older-than 24h --agent
```

Require a snapshot explicitly filtered to unanswered inbound items.

## Usage

Run `vistasocial-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | Settings such as `config.toml`, saved profiles and private OAuth credentials in `config.toml.oauth.json` |
| `data` | Optional REST `credentials.toml` and account-scoped SQLite mirrors used by snapshot, search, query and ops |
| `state` | Runtime state such as local learning logs in `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `VISTASOCIAL_CONFIG_DIR`, `VISTASOCIAL_DATA_DIR`, `VISTASOCIAL_STATE_DIR`, or `VISTASOCIAL_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `VISTASOCIAL_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export VISTASOCIAL_HOME=/srv/vistasocial
vistasocial-pp-cli doctor
```

Under `VISTASOCIAL_HOME=/srv/vistasocial`, the four dirs resolve to `/srv/vistasocial/config`, `/srv/vistasocial/data`, `/srv/vistasocial/state`, and `/srv/vistasocial/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:VISTASOCIAL_HOME = "C:\srv\vistasocial"
vistasocial-pp-cli doctor
```

Under `$env:VISTASOCIAL_HOME = "C:\srv\vistasocial"`, the four dirs resolve to `C:\srv\vistasocial\config`, `C:\srv\vistasocial\data`, `C:\srv\vistasocial\state`, and `C:\srv\vistasocial\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "vistasocial": {
      "command": "vistasocial-pp-mcp",
      "env": {
        "VISTASOCIAL_HOME": "/srv/vistasocial"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `VISTASOCIAL_DATA_DIR` overrides an explicit `--home` for that kind. Use `VISTASOCIAL_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `VISTASOCIAL_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first REST auth write, legacy REST secrets leave `config.toml` for `credentials.toml` under the data directory. OAuth access/refresh credentials stay separately in private `config.toml.oauth.json` next to the selected config. Run `vistasocial-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

## Commands

### audit-log

Manage audit log

- **`vistasocial-pp-cli audit-log`** - Shows who did what in your account: team changes, sign-ins, posts, settings and exports, with before and after values.

### automations

Manage automations

- **`vistasocial-pp-cli automations get`** - Gets a single DM automation's full configuration (triggers, actions, schedule).
- **`vistasocial-pp-cli automations results`** - Reads a DM automation's performance: runs, DMs and comments sent, clicks, contacts, and a daily timeline.
- **`vistasocial-pp-cli automations save`** - Creates or updates a DM automation that auto-replies to comments, DMs, story replies, mentions, or reviews.
- **`vistasocial-pp-cli automations search`** - Lists DM automations with summary stats (runs, DMs, comments, clicks, contacts).
- **`vistasocial-pp-cli automations status`** - Activates, pauses, or deletes one or more DM automations.

### boosts

Manage boosts

- **`vistasocial-pp-cli boosts`** - Lists paid-promotion (boost) configurations available for a profile.

### calendar

Manage calendar

- **`vistasocial-pp-cli calendar notes-delete`** - Deletes a note from your content calendar, or a repeating note and every later one.
- **`vistasocial-pp-cli calendar notes-save`** - Adds a note or event marker on your content calendar for a specific date, or changes an existing one.

### calendars

Manage calendars

- **`vistasocial-pp-cli calendars list`** - Lists external calendars (Google Calendar, ICS feeds) linked to your Vista Social content calendar.
- **`vistasocial-pp-cli calendars manage`** - Connects or removes external calendar feeds (Google Calendar, ICS) so their events appear in your content calendar.

### devices

Manage devices

- **`vistasocial-pp-cli devices`** - Lists mobile devices registered to your workspace for publishing with the Vista Social app.

### ideas

Manage ideas

- **`vistasocial-pp-cli ideas save`** - Saves a new post idea to your idea board or updates an existing one.
- **`vistasocial-pp-cli ideas search`** - Browses saved post ideas and filters them by tag, folder, or id.

### inbox

Manage inbox

- **`vistasocial-pp-cli inbox actions`** - Tags, stars, completes, reports spam, replies to, or adjusts sentiment on inbox messages, comments, and reviews.
- **`vistasocial-pp-cli inbox search`** - Browses inbox messages, comments, reviews, or mentions with filters for sender, tag, sentiment, or status.
- **`vistasocial-pp-cli inbox stats`** - Counts inbox items (messages, comments, reviews, mentions) grouped by type, profile, or status.

### knowledge

Manage knowledge

- **`vistasocial-pp-cli knowledge content-delete`** - Deletes one piece of content, guidance, or escalation from an AI Training & Knowledge repo.
- **`vistasocial-pp-cli knowledge content-save`** - Adds or replaces content in an AI Training & Knowledge repo: text, a webpage, a sitemap, documents or Zendesk articles, plus guidance and escalation rules.
- **`vistasocial-pp-cli knowledge delete`** - Deletes an AI Training & Knowledge repo and everything in it.
- **`vistasocial-pp-cli knowledge list`** - Lists your AI Training & Knowledge repos, and the content, guidance and escalation rules inside one of them.
- **`vistasocial-pp-cli knowledge save`** - Creates or updates an AI Training & Knowledge repo: its name, description, and which profile groups can use it.

### macros

Manage macros

- **`vistasocial-pp-cli macros apply`** - Applies a saved inbox macro to a conversation or inbox item.
- **`vistasocial-pp-cli macros create`** - Creates a new inbox macro (canned reply or workflow action).
- **`vistasocial-pp-cli macros list`** - Lists saved inbox macros (canned actions and replies).

### me

Manage me

- **`vistasocial-pp-cli me`** - Returns the name and email of the user whose API key is in use, so callers can confirm they are connected to the expected Vista Social account before performing actions.

### media

Manage media

- **`vistasocial-pp-cli media create`** - Uploads media (image, video, GIF) into your Vista Social media library, with optional video thumbnail_url or thumb_offset.
- **`vistasocial-pp-cli media search`** - Searches your media library and stock libraries (Unsplash, Pexels, GIFs) for images or videos to use in posts.
- **`vistasocial-pp-cli media update`** - Updates an existing media library item's title, description, alt text, tags, or video thumbnail.

### networks

Manage networks

- **`vistasocial-pp-cli networks`** - Lists social networks supported by Vista Social.

### pages

Manage pages

- **`vistasocial-pp-cli pages import`** - Imports an existing link-in-bio page (Linktree, Buffer Start Page, Bitly, etc.) into Vista Social, or generates a starter page with AI.
- **`vistasocial-pp-cli pages list`** - Lists your Vista Pages (link-in-bio landing pages).

### posts

Manage posts

- **`vistasocial-pp-cli posts comments-add`** - Leaves an internal collaboration comment on a post or inbox item.
- **`vistasocial-pp-cli posts comments-list`** - Lists comments and replies on a published post.
- **`vistasocial-pp-cli posts delete`** - Delete one or more posts by `publication_id`. Pass a single id or an array of ids. Works for drafts, scheduled posts, and published posts: a published post is also removed from the social network on networks that support deletion, while a draft or scheduled post is cancelled so it never publishes. Deletion is permanent and cannot be undone. The caller must have authored the post or hold manage access to the target profile. Optionally include a `reason` that is stored in the post history and shared in deletion notifications.
- **`vistasocial-pp-cli posts get`** - Retrieves the full details of a specific post by id.
- **`vistasocial-pp-cli posts optimal-times`** - Suggests the best times to publish to a profile based on historical audience activity.
- **`vistasocial-pp-cli posts review`** - Approves or rejects a post that's waiting in an approval workflow.
- **`vistasocial-pp-cli posts save`** - Drafts, schedules, or edits a social post across one or more connected profiles.
- **`vistasocial-pp-cli posts search`** - Retrieve posts from your publishing calendar. Select posts either by filters — one or more `status` values plus `profile_ids`, optionally narrowed by a `dateFrom`/`dateTo` range — or look up specific posts directly with `publication_ids`. Each row includes the post id, type, status, publish time, text, attached media, labels, author, and (when `include_insights` is true) performance metrics for published posts. Use `limit` to cap results, and `include_media_urls` / `include_full_message` to control payload size.

### profile-groups

Manage profile groups

- **`vistasocial-pp-cli profile-groups create`** - Creates a new profile group to organize connected profiles.
- **`vistasocial-pp-cli profile-groups list`** - Lists or searches profile groups in your workspace.
- **`vistasocial-pp-cli profile-groups search`** - Searches profile groups by name.
- **`vistasocial-pp-cli profile-groups update`** - Updates a profile group's settings: name, timezone, brand voice (max 2,000 characters), limits (max users/profiles, disabled networks), publishing controls, and AI features.

### profiles

Manage profiles

- **`vistasocial-pp-cli profiles`** - Finds social profiles connected to your workspace by name, network, or profile group.

### projects

Manage projects

- **`vistasocial-pp-cli projects duplicate`** - Duplicates a Vista Work project and its tasks in the same profile group.
- **`vistasocial-pp-cli projects list`** - Lists your Vista Work projects (task boards) with each project's statuses and members.
- **`vistasocial-pp-cli projects save`** - Creates a Vista Work project (task board) or updates an existing one.
- **`vistasocial-pp-cli projects statuses`** - Customizes the status columns on a Vista Work project board.

### queues

Manage queues

- **`vistasocial-pp-cli queues clear`** - Clears a profile's publishing queue, removing its posting times, queue labels and evergreen slots. One time slot is always kept.
- **`vistasocial-pp-cli queues duplicate`** - Copies one profile's publishing queue, including time slots, queue labels and evergreen slots, onto other profiles.
- **`vistasocial-pp-cli queues list`** - Lists a profile's publishing queue: the weekly posting days, time slots, queue labels, evergreen slots, and the next available slot times.
- **`vistasocial-pp-cli queues save`** - Sets a profile's weekly publishing queue: posting days and times, per-slot queue labels, and evergreen slots. Replaces the whole schedule.

### reports

Manage reports

- **`vistasocial-pp-cli reports inbox-performance`** - Reports on inbox response time, action rate, and community management performance over a period.
- **`vistasocial-pp-cli reports industry-benchmark`** - Compares your profile's posting cadence, engagement, and growth to industry peers with percentile rankings.
- **`vistasocial-pp-cli reports post-performance`** - Ranks published posts by impressions, engagement, or other metrics, or totals them by day, week, month, profile, network, or post type.
- **`vistasocial-pp-cli reports profile-metrics`** - Returns daily follower, reach, impression, and engagement metrics for a profile or profile group, including Instagram organic, paid, and combined impression and engagement values when an ad account is connected.
- **`vistasocial-pp-cli reports sentiment`** - Reports on positive, neutral, and negative sentiment across inbox interactions.

### shared-calendars

Create and manage public share links so clients and reviewers can view a filtered slice of your publishing calendar.

- **`vistasocial-pp-cli shared-calendars delete`** - Revokes a shared calendar link so its public URL stops working.
- **`vistasocial-pp-cli shared-calendars list`** - Lists the public share links people use to view a filtered slice of your Vista Social publishing calendar.
- **`vistasocial-pp-cli shared-calendars save`** - Creates or edits a public share link so clients and reviewers can view a filtered slice of your publishing calendar.

### tags

Manage tags

- **`vistasocial-pp-cli tags get`** - Returns one tag in detail: where it sits in the hierarchy, its children, and how often it is used on each surface.
- **`vistasocial-pp-cli tags manage`** - Re-nests a tag, merges duplicate tags into one, or deletes tags.
- **`vistasocial-pp-cli tags save`** - Creates a tag or updates its name, color, description, aliases, visibility, or archived state.
- **`vistasocial-pp-cli tags search`** - Browses your tag vocabulary, including how tags are nested and how often each one is used.

### task-fields

Manage task fields

- **`vistasocial-pp-cli task-fields`** - Lists the custom fields that apply to Vista Work tasks, plus the tags Work uses.

### tasks

Manage tasks

- **`vistasocial-pp-cli tasks attachments-add`** - Attaches a file or link to a Vista Work task.
- **`vistasocial-pp-cli tasks attachments-remove`** - Removes an attachment from a Vista Work task.
- **`vistasocial-pp-cli tasks checklist-add`** - Adds a checklist item on a Vista Work task.
- **`vistasocial-pp-cli tasks checklist-delete`** - Deletes a checklist item from a Vista Work task.
- **`vistasocial-pp-cli tasks checklist-update`** - Updates or completes a checklist item on a Vista Work task.
- **`vistasocial-pp-cli tasks comments-add`** - Adds a comment to a Vista Work task, with optional @mentions.
- **`vistasocial-pp-cli tasks comments-delete`** - Deletes a comment from a Vista Work task.
- **`vistasocial-pp-cli tasks comments-update`** - Edits the text of your own comment on a Vista Work task.
- **`vistasocial-pp-cli tasks create`** - Creates a Vista Work task or updates an existing one, including status, assignees, and due date.
- **`vistasocial-pp-cli tasks delete`** - Deletes a Vista Work task and its subtasks.
- **`vistasocial-pp-cli tasks get`** - Gets one Vista Work task in full, including its custom fields, subtasks, comments, and activity.
- **`vistasocial-pp-cli tasks my`** - Lists the tasks assigned to you across all Vista Work projects, grouped by due date.
- **`vistasocial-pp-cli tasks search`** - Lists tasks in a Vista Work project, or searches tasks by title across projects.

### timezones

Manage timezones

- **`vistasocial-pp-cli timezones`** - Lists the timezones you can use when scheduling posts or setting a session timezone.

### trend-listeners

Manage trend listeners

- **`vistasocial-pp-cli trend-listeners create`** - Creates a persistent trend listener that monitors a topic, brand, or vertical across the trend pipeline and saves matches you can review later.
- **`vistasocial-pp-cli trend-listeners list`** - Lists all your active and paused trend listeners with their configuration and most recent match counts.
- **`vistasocial-pp-cli trend-listeners matches`** - Returns the trends a specific listener has caught, with first-seen / last-seen timestamps, match counts, and source attribution.
- **`vistasocial-pp-cli trend-listeners update`** - Updates an existing trend listener — change keywords, regions, sources, pause/resume, or delete.

### trends

Manage trends

- **`vistasocial-pp-cli trends`** - Returns the top trending topics and stories aggregated across X (Twitter) Trends, X News, YouTube most-popular, and Google Trends, deduplicated and ranked.

### users

Manage users

- **`vistasocial-pp-cli users delete`** - Removes a teammate from one or more profile groups, or offboards them entirely.
- **`vistasocial-pp-cli users get`** - Gets a single team member's profile groups, roles, and permissions.
- **`vistasocial-pp-cli users groups-list`** - Lists the team groups in your workspace and how many teammates are in each.
- **`vistasocial-pp-cli users list`** - Lists teammates in your Vista Social workspace.
- **`vistasocial-pp-cli users save`** - Invites a new teammate or updates an existing teammate's profile-group access and permissions.

### workflows

Manage workflows

- **`vistasocial-pp-cli workflows delete`** - Deletes an approval workflow.
- **`vistasocial-pp-cli workflows list`** - Lists approval workflows available for your profile groups, with each workflow's approval steps and approvers.
- **`vistasocial-pp-cli workflows save`** - Creates or updates an approval workflow: its name, profile group, ordered approval steps and approvers, plus its active and default state.


### ops


- **`vistasocial-pp-cli ops coverage`** - Find profile/day publishing shortfalls against an explicit target.

- **`vistasocial-pp-cli ops collisions`** - Find distinct scheduled posts sharing a profile and instant.

- **`vistasocial-pp-cli ops waiting`** - List oldest unanswered inbound items with profile and evidence links.

- **`vistasocial-pp-cli ops changes`** - Compare two compatible observations without confusing scope departure with deletion.

- **`vistasocial-pp-cli ops readiness`** - Find scheduled posts exposed to unhealthy or unknown profile connection status.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`vistasocial-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`vistasocial-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`vistasocial-pp-cli learnings list`** - Inspect taught rows
- **`vistasocial-pp-cli learnings forget <query>`** - Undo a teach
- **`vistasocial-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`vistasocial-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`vistasocial-pp-cli teach-pattern`** - Install a query/resource template up front
- **`vistasocial-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `VISTASOCIAL_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `vistasocial-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
vistasocial-pp-cli audit-log

# JSON for scripting and agents
vistasocial-pp-cli audit-log --json
# Filter to specific fields
vistasocial-pp-cli audit-log --json --select data,ok

# CSV and compact JSON from a retained local observation list
vistasocial-pp-cli snapshot list --csv
vistasocial-pp-cli snapshot list --json --compact

# Dry run — show the request without sending
vistasocial-pp-cli audit-log --dry-run

# Agent mode — JSON + compact + no prompts in one flag
vistasocial-pp-cli audit-log --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive terminal use** - agent commands do not prompt; initial OAuth login still requires browser authorization
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries when a no-op success is acceptable
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline reads** - search, query and ops read retained SQLite data; sync and snapshot capture fetch remote data
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Health Check

```bash
vistasocial-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API. To inspect the action without credentials or a network call, run `vistasocial-pp-cli doctor --dry-run --agent`. Its observed output is:

```json
{"dry_run":true,"action":"doctor","would":"run doctor; no changes made"}
```

This preview confirms the diagnostic action only; use `doctor` without `--dry-run` for actual health findings.

## Configuration

Run `vistasocial-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/vistasocial-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\vistasocial-pp-cli\config.toml` on Windows; `--home`, `VISTASOCIAL_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `VISTA_SOCIAL_API_KEY` | per_call | REST only | Optional workspace API key; OAuth MCP uses its own credential file. |

### agentcookie (optional)

The optional REST config loader recognizes the local `.agentcookie-managed` marker used by agentcookie. `doctor` can report that marker when REST credentials come from config. OAuth login and its separate sidecar do not use this integration; `auth status` reports credential presence and mode without exposing token values.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `vistasocial-pp-cli doctor` to check credentials
- Run `vistasocial-pp-cli auth status --agent`; it reports credential presence without displaying values.
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Use `api operations --agent` and the relevant resource help to find a supported list/search operation

### API-specific
- **API key creation is blocked by the workspace plan.** — Use auth login for official OAuth MCP; do not purchase an upgrade automatically.
- **A local check reports unknown or partial coverage.** — Sync the requested profile/date scope and inspect snapshot completeness; absence from a bounded page is not proof of a gap.
- **audit-log returns feature_disabled.** — Audit logging must be enabled for the account; OAuth does not enable a missing account feature. Do not buy or change a subscription automatically.
- **A read needs an opaque profile, tag or workflow identifier.** — Resolve an existing identifier from the matching list operation. Synthetic documentation IDs are not account fixtures; a missing real fixture remains unverified.
- **A report rejects date_from/date_to under OAuth MCP.** — Use YYYY-MM-DD calendar dates for the report tool, rather than timestamps from older examples.

## Cookbook

Capture connection health, then repeat the same capture later before comparing observations:

```bash
vistasocial-pp-cli snapshot capture profilesSearch --input '{"fields":["id","name","status","status_detail"]}' --max-pages 3 --agent
vistasocial-pp-cli ops changes --operation profilesSearch --agent
vistasocial-pp-cli query 'SELECT resource_type, COUNT(*) AS count FROM resources GROUP BY resource_type' --agent
```

Additional recipes:

```bash
# Discover exact operation IDs and whether they read or change remote state.
vistasocial-pp-cli api operations --agent

# Inspect recent retained observations before trusting local analysis.
vistasocial-pp-cli snapshot list --operation profilesSearch --limit 10 --agent

# Search retained post text without a network request.
vistasocial-pp-cli search 'campaign' --type posts --limit 20 --agent

# Check an explicit target; incomplete evidence remains unknown.
vistasocial-pp-cli ops coverage --from 2026-11-02 --to 2026-11-08 --timezone America/Monterrey --minimum 1 --agent

# Preview a write payload only. The example URL is simulated; never submit it.
vistasocial-pp-cli api call mediaCreate --input '{"type":"video","media_url":["https://example.com/reviewed-video.mp4"]}' --dry-run --agent
```

`ops changes` needs two snapshots of the same endpoint, filters and projection. Missing baselines, partial pages and stale observations are reported explicitly. `sync` accepts known resource names or read-only operation IDs; required inputs must be supplied through `--param` or `--resource-param`. It never invokes state-changing operations.

## Network and account limits

- Public comment replies use inbox actions on supported networks and may require Premium Integrations. Internal collaboration comments remain team-only notes. Standalone public comments on arbitrary existing posts are not promised.
- Facebook Groups, including private groups, support content planning and reminder notifications. Direct publication, group-comment replies/moderation and group analytics are unavailable through Vista Social.
- API-key access is separate from a paid Professional subscription. OAuth MCP can work while the API-key card remains upgrade-only.
- The live profile search was observed repeating an identical page after an offset change. Capture stops repeated pages and marks them partial instead of claiming complete coverage.
- OAuth data is partitioned by a non-secret login-session scope. A new login starts a separate default mirror; refresh preserves it. Manual database paths retain per-snapshot auth-scope checks.

## Custom video thumbnails

The existing typed commands expose custom images and frame selection:

- `media create`: `--thumbnail-url` for a supplied cover image, or `--thumb-offset` for a frame in seconds. Use one, only for video uploads.
- `posts save`: `--thumbnail-media-url` or `--thumbnail-media-offset`; `--customization-video-processing` enables the processing needed for a custom cover on this post.
- `media update`: `--thumbnail-url` must come from an image already in the Vista Social library. Updating shared media can affect every draft or publication that references it; prefer a post-specific cover or a newly imported video when the change must be isolated.

After resolving actual media URLs, preview the upload without sending it:

```bash
vistasocial-pp-cli media create --type video --media-url "$VISTA_VIDEO_URL_JSON" --thumbnail-url "$VISTA_COVER_URL" --dry-run --agent
```

`VISTA_VIDEO_URL_JSON` is a JSON array of actual accessible video URLs; `VISTA_COVER_URL` is the real cover image URL. A local file path is not accessible to the remote API. Never invent a media URL or item ID. No video or image was uploaded as part of this build's read-only live testing; write payloads were tested against mocks.

Video processing must be enabled. The thumbnail must match the video's dimensions/aspect ratio; the caller must inspect the actual files or library metadata because a URL alone does not prove those properties. Vista Social documents YouTube thumbnails below2MB and no custom thumbnails for YouTube Shorts. These are provider restrictions, not capabilities this CLI can bypass.

Sources: https://support.vistasocial.com/hc/en-us/articles/11511396179995-How-to-customize-your-video-thumbnail-or-cover and https://support.vistasocial.com/hc/en-us/articles/5574842677659-How-to-publish-YouTube-Shorts-using-Vista-Social.
