---
name: pp-vistasocial
description: "Vista Social from the terminal through official OAuth, with scoped local history and publishing checks. Trigger phrases: `revisa el calendario de Vista Social`, `busca mensajes sin respuesta`, `comprueba publicaciones programadas`, `use Vista Social`, `run Vista Social`."
author: "bobe"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - vistasocial-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/marketing/vistasocial/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Vista Social — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `vistasocial-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install vistasocial --cli-only
   ```
2. Verify: `vistasocial-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.10 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/cmd/vistasocial-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Use the official MCP connection without an API add-on, or use REST when a workspace API key is available. Inspect typed platform operations and compare retained local snapshots with explicit freshness and completeness.

## When to Use This CLI

Use for Vista Social content planning, account-specific profile/post/inbox reads, explicit write previews and scoped local follow-up. Use ops checks after collecting compatible snapshots.

## Anti-triggers

Do not use this CLI for:
- Do not use for billing, subscription upgrades or paid-ad reporting.
- Do not publish, reply, email, invite or delete without an exact user request.
- Do not use a partial local snapshot to claim complete workspace coverage.

- Do not auto-publish to Facebook Groups or read/reply to their comments through this CLI; only planning and reminders are available.
- Do not assume public inbox replies are enabled for every plan or network.

## Unique Capabilities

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

## Command Reference

**audit-log** — Manage audit log

- `vistasocial-pp-cli audit-log` — Shows who did what in your account: team changes, sign-ins, posts, settings and exports, with before and after values.

**automations** — Manage automations

- `vistasocial-pp-cli automations get` — Gets a single DM automation's full configuration (triggers, actions, schedule).
- `vistasocial-pp-cli automations results` — Reads a DM automation's performance: runs, DMs and comments sent, clicks, contacts, and a daily timeline.
- `vistasocial-pp-cli automations save` — Creates or updates a DM automation that auto-replies to comments, DMs, story replies, mentions, or reviews.
- `vistasocial-pp-cli automations search` — Lists DM automations with summary stats (runs, DMs, comments, clicks, contacts).
- `vistasocial-pp-cli automations status` — Activates, pauses, or deletes one or more DM automations.

**boosts** — Manage boosts

- `vistasocial-pp-cli boosts` — Lists paid-promotion (boost) configurations available for a profile.

**calendar** — Manage calendar

- `vistasocial-pp-cli calendar notes-delete` — Deletes a note from your content calendar, or a repeating note and every later one.
- `vistasocial-pp-cli calendar notes-save` — Adds a note or event marker on your content calendar for a specific date, or changes an existing one.

**calendars** — Manage calendars

- `vistasocial-pp-cli calendars list` — Lists external calendars (Google Calendar, ICS feeds) linked to your Vista Social content calendar.
- `vistasocial-pp-cli calendars manage` — Connects or removes external calendar feeds (Google Calendar, ICS) so their events appear in your content calendar.

**devices** — Manage devices

- `vistasocial-pp-cli devices` — Lists mobile devices registered to your workspace for publishing with the Vista Social app.

**ideas** — Manage ideas

- `vistasocial-pp-cli ideas save` — Saves a new post idea to your idea board or updates an existing one.
- `vistasocial-pp-cli ideas search` — Browses saved post ideas and filters them by tag, folder, or id.

**inbox** — Manage inbox

- `vistasocial-pp-cli inbox actions` — Tags, stars, completes, reports spam, replies to, or adjusts sentiment on inbox messages, comments, and reviews.
- `vistasocial-pp-cli inbox search` — Browses inbox messages, comments, reviews, or mentions with filters for sender, tag, sentiment, or status.
- `vistasocial-pp-cli inbox stats` — Counts inbox items (messages, comments, reviews, mentions) grouped by type, profile, or status.

**knowledge** — Manage knowledge

- `vistasocial-pp-cli knowledge content-delete` — Deletes one piece of content, guidance, or escalation from an AI Training & Knowledge repo.
- `vistasocial-pp-cli knowledge content-save` — Adds or replaces content in an AI Training & Knowledge repo: text, a webpage, a sitemap, documents or Zendesk articles
- `vistasocial-pp-cli knowledge delete` — Deletes an AI Training & Knowledge repo and everything in it.
- `vistasocial-pp-cli knowledge list` — Lists your AI Training & Knowledge repos, and the content, guidance and escalation rules inside one of them.
- `vistasocial-pp-cli knowledge save` — Creates or updates an AI Training & Knowledge repo: its name, description, and which profile groups can use it.

**macros** — Manage macros

- `vistasocial-pp-cli macros apply` — Applies a saved inbox macro to a conversation or inbox item.
- `vistasocial-pp-cli macros create` — Creates a new inbox macro (canned reply or workflow action).
- `vistasocial-pp-cli macros list` — Lists saved inbox macros (canned actions and replies).

**me** — Manage me

- `vistasocial-pp-cli me` — Returns the name and email of the user whose API key is in use

**media** — Manage media

- `vistasocial-pp-cli media create` — Uploads media (image, video, GIF) into your Vista Social media library
- `vistasocial-pp-cli media search` — Searches your media library and stock libraries (Unsplash, Pexels, GIFs) for images or videos to use in posts.
- `vistasocial-pp-cli media update` — Updates an existing media library item's title, description, alt text, tags, or video thumbnail.

**networks** — Manage networks

- `vistasocial-pp-cli networks` — Lists social networks supported by Vista Social.

**pages** — Manage pages

- `vistasocial-pp-cli pages import` — Imports an existing link-in-bio page (Linktree, Buffer Start Page, Bitly, etc.
- `vistasocial-pp-cli pages list` — Lists your Vista Pages (link-in-bio landing pages).

**posts** — Manage posts

- `vistasocial-pp-cli posts comments-add` — Leaves an internal collaboration comment on a post or inbox item.
- `vistasocial-pp-cli posts comments-list` — Lists comments and replies on a published post.
- `vistasocial-pp-cli posts delete` — Delete one or more posts by `publication_id`. Pass a single id or an array of ids.
- `vistasocial-pp-cli posts get` — Retrieves the full details of a specific post by id.
- `vistasocial-pp-cli posts optimal-times` — Suggests the best times to publish to a profile based on historical audience activity.
- `vistasocial-pp-cli posts review` — Approves or rejects a post that's waiting in an approval workflow.
- `vistasocial-pp-cli posts save` — Drafts, schedules, or edits a social post across one or more connected profiles.
- `vistasocial-pp-cli posts search` — Retrieve posts from your publishing calendar.

**profile-groups** — Manage profile groups

- `vistasocial-pp-cli profile-groups create` — Creates a new profile group to organize connected profiles.
- `vistasocial-pp-cli profile-groups list` — Lists or searches profile groups in your workspace.
- `vistasocial-pp-cli profile-groups search` — Searches profile groups by name.
- `vistasocial-pp-cli profile-groups update` — Updates a profile group's settings: name, timezone, brand voice (max 2,000 characters), limits (max users/profiles

**profiles** — Manage profiles

- `vistasocial-pp-cli profiles` — Finds social profiles connected to your workspace by name, network, or profile group.

**projects** — Manage projects

- `vistasocial-pp-cli projects duplicate` — Duplicates a Vista Work project and its tasks in the same profile group.
- `vistasocial-pp-cli projects list` — Lists your Vista Work projects (task boards) with each project's statuses and members.
- `vistasocial-pp-cli projects save` — Creates a Vista Work project (task board) or updates an existing one.
- `vistasocial-pp-cli projects statuses` — Customizes the status columns on a Vista Work project board.

**queues** — Manage queues

- `vistasocial-pp-cli queues clear` — Clears a profile's publishing queue, removing its posting times, queue labels and evergreen slots.
- `vistasocial-pp-cli queues duplicate` — Copies one profile's publishing queue, including time slots, queue labels and evergreen slots, onto other profiles.
- `vistasocial-pp-cli queues list` — Lists a profile's publishing queue: the weekly posting days, time slots, queue labels, evergreen slots
- `vistasocial-pp-cli queues save` — Sets a profile's weekly publishing queue: posting days and times, per-slot queue labels, and evergreen slots.

**reports** — Manage reports

- `vistasocial-pp-cli reports inbox-performance` — Reports on inbox response time, action rate, and community management performance over a period.
- `vistasocial-pp-cli reports industry-benchmark` — Compares your profile's posting cadence, engagement, and growth to industry peers with percentile rankings.
- `vistasocial-pp-cli reports post-performance` — Ranks published posts by impressions, engagement, or other metrics, or totals them by day, week, month, profile, network
- `vistasocial-pp-cli reports profile-metrics` — Returns daily follower, reach, impression, and engagement metrics for a profile or profile group
- `vistasocial-pp-cli reports sentiment` — Reports on positive, neutral, and negative sentiment across inbox interactions.

**shared-calendars** — Create and manage public share links so clients and reviewers can view a filtered slice of your publishing calendar.

- `vistasocial-pp-cli shared-calendars delete` — Revokes a shared calendar link so its public URL stops working.
- `vistasocial-pp-cli shared-calendars list` — Lists the public share links people use to view a filtered slice of your Vista Social publishing calendar.
- `vistasocial-pp-cli shared-calendars save` — Creates or edits a public share link so clients and reviewers can view a filtered slice of your publishing calendar.

**tags** — Manage tags

- `vistasocial-pp-cli tags get` — Returns one tag in detail: where it sits in the hierarchy, its children, and how often it is used on each surface.
- `vistasocial-pp-cli tags manage` — Re-nests a tag, merges duplicate tags into one, or deletes tags.
- `vistasocial-pp-cli tags save` — Creates a tag or updates its name, color, description, aliases, visibility, or archived state.
- `vistasocial-pp-cli tags search` — Browses your tag vocabulary, including how tags are nested and how often each one is used.

**task-fields** — Manage task fields

- `vistasocial-pp-cli task-fields` — Lists the custom fields that apply to Vista Work tasks, plus the tags Work uses.

**tasks** — Manage tasks

- `vistasocial-pp-cli tasks attachments-add` — Attaches a file or link to a Vista Work task.
- `vistasocial-pp-cli tasks attachments-remove` — Removes an attachment from a Vista Work task.
- `vistasocial-pp-cli tasks checklist-add` — Adds a checklist item on a Vista Work task.
- `vistasocial-pp-cli tasks checklist-delete` — Deletes a checklist item from a Vista Work task.
- `vistasocial-pp-cli tasks checklist-update` — Updates or completes a checklist item on a Vista Work task.
- `vistasocial-pp-cli tasks comments-add` — Adds a comment to a Vista Work task, with optional @mentions.
- `vistasocial-pp-cli tasks comments-delete` — Deletes a comment from a Vista Work task.
- `vistasocial-pp-cli tasks comments-update` — Edits the text of your own comment on a Vista Work task.
- `vistasocial-pp-cli tasks create` — Creates a Vista Work task or updates an existing one, including status, assignees, and due date.
- `vistasocial-pp-cli tasks delete` — Deletes a Vista Work task and its subtasks.
- `vistasocial-pp-cli tasks get` — Gets one Vista Work task in full, including its custom fields, subtasks, comments, and activity.
- `vistasocial-pp-cli tasks my` — Lists the tasks assigned to you across all Vista Work projects, grouped by due date.
- `vistasocial-pp-cli tasks search` — Lists tasks in a Vista Work project, or searches tasks by title across projects.

**timezones** — Manage timezones

- `vistasocial-pp-cli timezones` — Lists the timezones you can use when scheduling posts or setting a session timezone.

**trend-listeners** — Manage trend listeners

- `vistasocial-pp-cli trend-listeners create` — Creates a persistent trend listener that monitors a topic, brand
- `vistasocial-pp-cli trend-listeners list` — Lists all your active and paused trend listeners with their configuration and most recent match counts.
- `vistasocial-pp-cli trend-listeners matches` — Returns the trends a specific listener has caught, with first-seen / last-seen timestamps, match counts
- `vistasocial-pp-cli trend-listeners update` — Updates an existing trend listener — change keywords, regions, sources, pause/resume, or delete.

**trends** — Manage trends

- `vistasocial-pp-cli trends` — Returns the top trending topics and stories aggregated across X (Twitter) Trends, X News, YouTube most-popular

**users** — Manage users

- `vistasocial-pp-cli users delete` — Removes a teammate from one or more profile groups, or offboards them entirely.
- `vistasocial-pp-cli users get` — Gets a single team member's profile groups, roles, and permissions.
- `vistasocial-pp-cli users groups-list` — Lists the team groups in your workspace and how many teammates are in each.
- `vistasocial-pp-cli users list` — Lists teammates in your Vista Social workspace.
- `vistasocial-pp-cli users save` — Invites a new teammate or updates an existing teammate's profile-group access and permissions.

**workflows** — Manage workflows

- `vistasocial-pp-cli workflows delete` — Deletes an approval workflow.
- `vistasocial-pp-cli workflows list` — Lists approval workflows available for your profile groups, with each workflow's approval steps and approvers.
- `vistasocial-pp-cli workflows save` — Creates or updates an approval workflow: its name, profile group, ordered approval steps and approvers


**ops**


- `vistasocial-pp-cli ops coverage` — Find profile/day publishing shortfalls against an explicit target.

- `vistasocial-pp-cli ops collisions` — Find distinct scheduled posts sharing a profile and instant.

- `vistasocial-pp-cli ops waiting` — List oldest unanswered inbound items with profile and evidence links.

- `vistasocial-pp-cli ops changes` — Compare two compatible observations without confusing scope departure with deletion.

- `vistasocial-pp-cli ops readiness` — Find scheduled posts exposed to unhealthy or unknown profile connection status.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
vistasocial-pp-cli which "scheduled posts"
```

`which` resolves a natural-language capability query to the best matching command from this CLI's curated feature index. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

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

## Auth Setup

Live operations require OAuth login or a workspace API key. Run vistasocial-pp-cli auth login for the official hosted MCP using PKCE and a loopback callback, then auth status --agent. Optional REST reads VISTA_SOCIAL_API_KEY or auth set-token; the workspace plan must include API-key access. A configured REST key takes precedence; REST errors do not silently switch accounts or transports. OAuth credentials are stored privately next to config.toml in config.toml.oauth.json, separately from code, SQLite and manuscripts.

Run `vistasocial-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, sync, and `--deliver` paths:

- `--json` — one JSON document on stdout (sync progress events go to stderr)
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  vistasocial-pp-cli audit-log --agent --select data,ok
  ```
- **Previewable** — `--dry-run` shows the request without sending
- **Offline reads** — `search`, `query` and `ops` use retained local SQLite data; `sync` and `snapshot capture` fetch remote data.
- **Non-interactive terminal use** — agent commands do not prompt; initial OAuth login still requires browser authorization.
- **Explicit confirmation** — `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Explicit retries** — use `--idempotent` only when an already-existing create should count as success

### Response envelope

With `--agent`, commands return a provenance envelope. Metadata fields vary by command; an empty local operational check can return:

```json
{
  "meta": {"source": "local", "complete": false, "reason": "no_local_mirror"},
  "results": []
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `VISTASOCIAL_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `VISTASOCIAL_CONFIG_DIR`, `VISTASOCIAL_DATA_DIR`, `VISTASOCIAL_STATE_DIR`, `VISTASOCIAL_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `VISTASOCIAL_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings such as `config.toml`, profiles and the private OAuth sidecar `config.toml.oauth.json`. `data` contains optional REST `credentials.toml` and scoped SQLite mirrors. `state` contains runtime files such as `teach.log`. `cache` contains regenerable HTTP/cache files.
- Optional REST secrets live in `credentials.toml` under the data dir; legacy REST secrets leave `config.toml` on the first REST auth write. OAuth access/refresh credentials remain in the private sidecar next to the selected config file.
- Run `vistasocial-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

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

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `VISTASOCIAL_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `VISTASOCIAL_HOME`, or `doctor` will not find credentials left under the former root.

## Automatic learning

This CLI ships a self-capturing learning loop. The CLI does its own bookkeeping: every invocation is journaled locally, a failed flag followed by a corrected retry auto-derives a `flag_alias` candidate, and a `teach` on a query family without a playbook auto-synthesizes a `playbook_candidate` from the session's journal. Your job is judgment only: `recall` first, act on surfaced candidates, `teach` the final answer, `playbook amend` when you observe a correction. You never record failures by hand.

### Step 1: `recall` before any discovery

Before list/search/drill commands on a new user question, pass the question as an argv or MCP tool argument to `recall --agent`. Do not interpolate user-controlled text into a shell command line.

Quoted `recall "<question>"` breaks on an apostrophe, which is ordinary English. A quoted heredoc breaks when a body line equals the delimiter, and that delimiter is published in these docs. Write the question with a non-shell file-writing tool, then read it back as data:

```bash
# Write the question verbatim with your file-writing tool (no shell involved).
# Command substitution on a file only ever yields data — the shell never
# parses the file's bytes as syntax.
QUERY=$(cat /path/to/question.txt)
vistasocial-pp-cli recall "$QUERY" --agent
```

Prefer MCP: pass the question as the tool's query argument. `"$QUERY"` after a file read is argv-safe; putting the question itself in the command text is not.

The following is an illustrative field schema, not executable JSON:

```text
{
  "query": "...",
  "normalized": "<normalized form>",
  "query_entities": ["..."],
  "found": true | false,
  "match_score": 0.0,
  "results": [
    { "resource_id": "...", "resource_type": "...", "venue": "...",
      "confidence": 2, "entity_match": "exact|partial|unknown",
      "source": "taught|preseed|pattern", "warnings": ["..."] }
  ],
  "mismatches": [ /* only when --debug-mismatches */ ],
  "warnings": [ /* top-level */ ],
  "candidates": [
    { "id": 12, "class": "flag_alias | playbook_candidate",
      "summary": "...", "sightings": 3, "last_seen": "...",
      "rationale": "...",
      "next_action": ["<trial command>", "vistasocial-pp-cli learnings confirm 12"] }
  ],
  "playbook": {
    "query_family": "...",
    "playbook": {
      "steps": [ { "cmd": "<command with {slot} substitution>", "purpose": "..." } ],
      "entity_slots": ["$ENTITY"],
      "expected_tool_calls": 3
    },
    "slots_resolved": { "$ENTITY": { "token": "<live token>", "canonical": "<canonical>" } },
    "notes": "<workarounds + gotchas for this query family>"
  },
  "notes": "<duplicate surface for non-playbook callers>"
}
```

Empty-store short-circuit: if the store has no learnings, playbooks, or candidates yet (recall finds nothing and `learnings list` and `learnings candidates` are both empty), skip recall for the rest of this session instead of taxing every query; resume recall-first once something has been taught.

### Step 2: decision tree

Read `candidates`, `playbook`, `notes`, `results[0]`, and warnings in that order:

```
if Candidates present (warnings include "candidates_present"):
    -> candidates are try-then-confirm, never facts. Follow each candidate's
       two-step next_action verbatim: run the trial command first, then run
       `learnings confirm <id>` only after the trial verified the behavior.
       Reject a wrong candidate with `learnings reject <id>`.
    -> NEVER re-teach something recall surfaced as a candidate; confirm or
       reject that candidate instead of teaching a duplicate.
    -> candidates ride alongside playbooks and resource hits, not instead of
       them; continue with the branches below after acting on them.

if Playbook present:
    -> READ Playbook.notes verbatim FIRST (workarounds + gotchas the CLI surface doesn't expose)
    -> replay Playbook.steps in order, substituting Playbook.slots_resolved entries
       for the entity slot tokens. If a step's slot is unresolved, fall back to
       discovery for that step only.
    -> the Playbook's expected_tool_calls is a budget; if you find yourself running
       materially more, record the divergence via `vistasocial-pp-cli playbook amend`
       at end-of-session.

elif Notes present (no Playbook):
    -> read Notes verbatim before any discovery step; they carry known gotchas
       for this query family even when no structured choreography exists yet.

elif Found AND Results[0].EntityMatch == "exact" AND Results[0].Confidence >= 2:
    -> skip discovery; fetch live data for Results[*].ResourceID in parallel

elif Found AND Results[0].EntityMatch == "partial":
    -> candidate hint, NOT a hit; read the resource title to validate before trusting

elif (any row in Mismatches[] when --debug-mismatches was passed):
    -> treat as cold start; the stored learning is for a different entity
       (different canonical resolved from query_entities)

else:  // Found == false, no playbook, no notes
    -> cold start; run discovery normally; teach the answer afterward (Step 4).
       If the family has no playbook yet, that teach auto-synthesizes a
       playbook candidate from this session's journal - you do not need to
       record one by hand.
```

Playbook and Notes are orthogonal to the per-resource path. A recall response can carry both a Playbook AND a `Results[]` hit - use both: the Playbook tells you which choreography to run; the resource hits short-circuit specific steps. Default to skipping `mismatches`; pass `--debug-mismatches` only when investigating cold-start surprises.

Candidate judgment details: `learnings confirm <id>` prints the candidate's full payload before materializing it - check that the printed payload matches the behavior you verified. `learnings reject <id>` tombstones the derivation signature so the same candidate does not resurface. The envelope carries only the few candidates worth acting on now; `vistasocial-pp-cli learnings candidates` lists the full open set.

Graceful degradation: if `learnings confirm` is an unknown command, you are driving an older binary - ignore the candidates guidance and follow the rest of the protocol.

### Step 3: always read `warnings`

- `low_confidence`: row exists at `confidence<2`. Treat as a hint, not a skip-discovery hit.
- `resource_not_in_store`: the local store doesn't have the resource the learning points at. The match validator couldn't classify entities — direct-fetch and re-evaluate.
- `cross_alias_match` (per-result): the row was taught under a different alias and matched the live query's canonical via `entity_lookups` (e.g., a "USA" teach satisfying a "United States" recall). Trust the resource_id.
- `similar_shape_different_entity:<canonical>` (top-level): a structurally matching row exists but its canonical entity differs from the live query's. Treated as cold start; the warning carries the conflicting canonical as a hint, but the row is NOT promoted into Results.
- `ambiguous_alias` (top-level): a single query entity resolved to multiple canonicals (e.g., "Cards" → Arizona Cardinals + St. Louis Cardinals). Surface the ambiguity from context before committing to a resource.
- `candidates_present` (top-level): the envelope carries a `candidates` section. Handle it via the candidates branch in Step 2 before anything else.
- Top-level `no_learnings_for_query_family`: the table had no rows above the Jaccard floor. Pure cold start.

### Step 4: `teach &` after finalizing your response - always

Teaching is unconditional. After resolving a query the store could not answer, background-teach the final resource mapping - no call-count threshold, no judging whether it was "worth" learning. The teach is the anchor of the loop: it triggers playbook synthesis for a family without a playbook, and same-referent phrasings fold into one family so near-duplicate teaches do not fragment the store. Fire it after assembling your user-facing response but BEFORE emitting it, with a shell `&` so the call returns immediately. Pass the query the same way as recall — argv/MCP, or file-then-`$QUERY`. Do not splice the question into the command text:

Set `VISTA_RESOURCE_TYPE` and `VISTA_RESOURCE_ID` to the type and actual identifier resolved from the current account before using this local-learning example. The question file must already exist and contain the structural question without personal identifiers.

```bash
QUERY=$(cat /path/to/question.txt)
vistasocial-pp-cli teach --query "$QUERY" --resource-type "$VISTA_RESOURCE_TYPE" --resource "$VISTA_RESOURCE_ID"
# (append shell `&` to background it)
```

Silent on success. Errors only land in `teach.log` under the resolved state dir. Teach the **most specific** resource - if the user asked a broad question and you walked through parent records to find the specific answer, teach the leaf id, not the parent. The CLI uses seeded `entity_lookups` for cross-alias resolution at recall time, so a teach under one alias (e.g., "Niners") satisfies future queries under another alias (e.g., "49ers", "San Francisco") automatically.

PII rule: teach the structural question with identifiers stripped - never include names, emails, phone numbers, account ids, or other personal identifiers in taught queries or notes. The CLI scans teach queries for obvious email/phone shapes and warns, but does not block; strip before teaching rather than relying on the warning.

### Step 5: playbooks - optional flags, automatic synthesis

You do not need to decide whether a session "deserves" a playbook: a teach on a family without one auto-synthesizes a `playbook_candidate` from the session's journal, and the next session judges it via confirm/reject. Attach explicit playbook flags only when you already hold choreography worth recording verbatim - workarounds the CLI didn't surface (silently-dropped flags, undocumented params, pagination tricks, payload gotchas). Prefer the **integrated one-call form** - record the resource learning and the playbook in the same `teach` invocation:

Set `VISTA_RESOURCE_TYPE` / `VISTA_RESOURCE_ID` to an actual resolved resource type/identifier and `VISTA_PLAYBOOK_FILE` / `VISTA_PLAYBOOK_NOTES_FILE` to existing reviewed local files before using these local-learning examples.

```bash
# Common case: record both the resource learning AND the playbook in one call.
QUERY=$(cat /path/to/question.txt)
vistasocial-pp-cli teach \
  --query "$QUERY" \
  --resource-type "$VISTA_RESOURCE_TYPE" \
  --resource "$VISTA_RESOURCE_ID" \
  --playbook-file "$VISTA_PLAYBOOK_FILE" \
  --playbook-notes-file "$VISTA_PLAYBOOK_NOTES_FILE"
# (append shell `&` to background it)

# Alternate: playbook-only (no resource to record alongside).
QUERY=$(cat /path/to/question.txt)
vistasocial-pp-cli teach-playbook \
  --query "$QUERY" \
  --playbook-file "$VISTA_PLAYBOOK_FILE" \
  --notes-file "$VISTA_PLAYBOOK_NOTES_FILE"
```

Playbook files are JSON with `steps`, `entity_slots`, `expected_tool_calls`. Notes files are markdown carrying the gotchas verbatim. File-free callers (MCP-only agents) pass the same content inline: `--playbook-json` and `--playbook-notes` on the integrated `teach` form, `--playbook-json` and `--notes` on `teach-playbook`. On the integrated `teach` form, the playbook flags are optional - omit them entirely for a resource-only teach. On the standalone `teach-playbook` form, at least one of the playbook and notes flags must be set; both empty is rejected. Playbooks are keyed on the structural query family (entities stripped) so a recipe taught from one entity-shaped query applies to every other query of the same shape, with `slots_resolved` binding the live query's canonical at recall time.

When you DO find a playbook on a future recall, treat it as ground truth: replay the steps with `slots_resolved` substitutions, skip the discovery that the choreography already documents, and read `notes` before any step.

### Step 6: `playbook amend &` when your debug response identifies a correction

If your debug-protocol response identifies a concrete correction the notes or playbook should know — a workaround, an undocumented endpoint shape, a stale field name, observed schema drift, an empty-payload fallback — fire `playbook amend` BEFORE emitting your user-facing response. Same fire-and-forget posture as `teach`. Pass the query and note as argv/MCP arguments, or write each with a non-shell file tool and read them back (`QUERY=$(cat ...)`, `NOTE=$(cat ...)`). Do not interpolate either string into the command text:

```bash
QUERY=$(cat /path/to/question.txt)
NOTE=$(cat /path/to/note.txt)
vistasocial-pp-cli playbook amend \
  --query "$QUERY" \
  --add-note "$NOTE"
# (append shell `&` to background it)
```

What counts as worth amending: a behavior you OBSERVED this session that future-you would benefit from knowing. Examples worth amending:

- A workaround for a CLI surface that silently drops or misorders a flag.
- An undocumented endpoint shape (response wrapped in `{meta, results}`, payload nested two levels deeper than the docs claim).
- Observed schema drift (a field renamed, an index that shifted between seasons, a category label that the API now returns lower-cased).

What does NOT belong in notes:

- The year-specific or entity-specific answer to the user's question. That's the response, not a learning.
- Per-team / per-athlete / per-row data the playbook already retrieves at runtime.
- Statements that paraphrase what the existing notes already say.

The amend command appends to the family's existing notes with a timestamped marker (`[amend YYYY-MM-DDTHH:MMZ]: <text>`). Multiple amends accumulate; the audit trail is visible. If no playbook exists yet for the family, amend creates a notes-only one (so cold-start corrections still land).

#### PII discipline for amend notes

`playbook amend` notes are designed to potentially flow upstream as shared knowledge in future versions of the Printing Press. Keep them clean of user-identifying content so the upstream-contribution path stays open without retroactive scrubbing:

- **Do NOT embed** paths to user filesystems, personal API keys or tokens, user email addresses, user GitHub handles, or specific query histories tied to a single user.
- **Acceptable**: endpoint shapes, undocumented field names, API gotchas, observed schema drift, workarounds for CLI surfaces, generalizable pagination or retry tactics.

If a correction is only meaningful with user-specific context, it belongs in a personal note, not in the playbook amend.

### Measuring the loop

`vistasocial-pp-cli learnings stats` reports recall hit rate, teach-to-reuse, playbook resolution rate, and candidate confirm/reject counts from the local `learn_events` table. Rates are null until they have a denominator; everything stays on this machine. Use it to check whether the loop is earning its keep for this CLI.

### Disabling learning

- `--no-learn` on a single command short-circuits both `recall` and the `teach` write path. Use for deterministic agent flows or tests that must not be affected by accumulated learnings.
- `VISTASOCIAL_NO_LEARN=true` in the environment globally disables the pipeline.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
vistasocial-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
vistasocial-pp-cli feedback --stdin < notes.txt
vistasocial-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `VISTASOCIAL_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `VISTASOCIAL_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Three sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
vistasocial-pp-cli profile save briefing --json
vistasocial-pp-cli --profile briefing audit-log
vistasocial-pp-cli profile list --json
vistasocial-pp-cli profile show briefing
vistasocial-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required |
| 5 | API error (upstream issue) |
| 6 | Partial failure |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `vistasocial-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP Server Installation below; otherwise → CLI installation in Prerequisites above.
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server binary via Go (requires Go 1.26.11 or newer):
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/cmd/vistasocial-pp-mcp@latest
   ```
2. Register it in Claude Code:
   ```bash
   claude mcp add vistasocial-pp-mcp -- vistasocial-pp-mcp
   ```
3. Verify: `claude mcp list`

## Direct Use

1. Check if installed: `which vistasocial-pp-cli`
   If not found, install it using Prerequisites above.
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   vistasocial-pp-cli api operations --agent
   ```
4. If ambiguous, drill into subcommand help: `vistasocial-pp-cli api operations --help`.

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
