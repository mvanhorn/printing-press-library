# Lemmy CLI

**Read the Lemmy fediverse from your terminal: whole comment threads, community and instance comparisons, modlog and federation rollups, no account needed.**

The common public reads on any Lemmy instance (posts, comments, communities, users, search, modlog, federation) plus commands no other client has: thread rebuilds a post's nested comment tree, communities compare and instance compare put stats side by side, and modlog digest and federation summary turn huge payloads into counts.

## Install

The recommended path installs both the `lemmy-pp-cli` binary and the `pp-lemmy` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install lemmy
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install lemmy --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install lemmy --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install lemmy --agent claude-code
npx -y @mvanhorn/printing-press-library install lemmy --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/cmd/lemmy-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/lemmy-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install lemmy --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-lemmy --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-lemmy --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install lemmy --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/lemmy-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/lemmy/cmd/lemmy-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "lemmy": {
      "command": "lemmy-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`lemmy-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `LEMMY_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `LEMMY_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export LEMMY_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
lemmy-pp-mcp --transport http
```

Set `LEMMY_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or token is needed. Every command uses Lemmy's public read API. The default instance is lemmy.world; point the CLI at another instance by setting LEMMY_BASE_URL (for example https://lemmy.ml/api/v3).

## Quick Start

```bash
# check the CLI is wired up without touching the network
lemmy-pp-cli doctor --dry-run

# confirm which instance you are reading
lemmy-pp-cli site get --select site_view.site.name,version

# today's top posts in a community
lemmy-pp-cli posts list --community technology --sort TopDay --limit 5

# read a post and its nested comments
lemmy-pp-cli thread 1 --max-depth 2

# compare two communities across instances
lemmy-pp-cli communities compare technology linux@lemmy.ml

```

## Unique Features

### Discussion reading
- **`thread`** — Read a post and its whole nested comment tree in one command, as an indented outline or nested JSON.

  _Reach for this instead of chaining posts get and comments list when an agent needs a discussion in reading order._

  ```bash
  lemmy-pp-cli thread 1 --max-depth 3 --agent
  ```
- **`communities compare`** — Compare subscribers, activity and moderator counts for several communities side by side, across instances.

  _Use it when the question is which community is bigger or more active._

  ```bash
  lemmy-pp-cli communities compare technology linux@lemmy.ml --agent
  ```
- **`users activity`** — Summarize where a user posts and comments, with counts, score totals and top-scored items overall.

  _Use it for a quick read on an account before trusting or moderating it._

  ```bash
  lemmy-pp-cli users activity lwCET --agent
  ```
- **`posts crossposts`** — Find posts linking a URL (first --pages search pages), grouped by community.

  _Use it to track how far a link spread and where it was discussed._

  ```bash
  lemmy-pp-cli posts crossposts https://github.com/LemmyNet/lemmy --agent
  ```

### Instance and moderation insight
- **`federation summary`** — See how many instances this server links, allows and blocks, broken down by software and version.

  _Use it to answer federation questions without pulling the full instance list into context._

  ```bash
  lemmy-pp-cli federation summary --domain lemmy.ml --agent
  ```
- **`modlog digest`** — Count moderation actions over a window, grouped by action type and moderator.

  _Use it for a weekly moderation review instead of reading raw modlog entries._

  ```bash
  lemmy-pp-cli modlog digest --community-id 2478 --since 7d --agent
  ```
- **`communities mods`** — List a community's moderators with their activity, account age and the other communities they moderate.

  _Use it to see who runs a community and how active they are._

  ```bash
  lemmy-pp-cli communities mods technology --agent
  ```
- **`instance compare`** — Compare several Lemmy instances' versions, user counts and activity side by side.

  _Use it to pick or benchmark an instance._

  ```bash
  lemmy-pp-cli instance compare lemmy.world lemmy.ml --agent
  ```

## Recipes

### Read a thread as nested JSON

```bash
lemmy-pp-cli thread 1 --max-depth 3 --agent
```

One call returns the post and its comment tree in reading order.

### Trim a big community payload

```bash
lemmy-pp-cli communities get --name technology --agent --select community_view.community.title,community_view.counts.subscribers,moderators.moderator.name
```

Pull just the title, subscriber count and moderator names from a ~20 KB response.

### Weekly modlog review

```bash
lemmy-pp-cli modlog digest --community-id 2478 --since 7d
```

Counts removals, bans and locks by type and moderator.

### Where did a link spread

```bash
lemmy-pp-cli posts crossposts https://github.com/LemmyNet/lemmy
```

Groups every post linking the URL by community.

## Usage

Run `lemmy-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `LEMMY_CONFIG_DIR`, `LEMMY_DATA_DIR`, `LEMMY_STATE_DIR`, or `LEMMY_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `LEMMY_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export LEMMY_HOME=/srv/lemmy
lemmy-pp-cli doctor
```

Under `LEMMY_HOME=/srv/lemmy`, the four dirs resolve to `/srv/lemmy/config`, `/srv/lemmy/data`, `/srv/lemmy/state`, and `/srv/lemmy/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:LEMMY_HOME = "C:\srv\lemmy"
lemmy-pp-cli doctor
```

Under `$env:LEMMY_HOME = "C:\srv\lemmy"`, the four dirs resolve to `C:\srv\lemmy\config`, `C:\srv\lemmy\data`, `C:\srv\lemmy\state`, and `C:\srv\lemmy\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "lemmy": {
      "command": "lemmy-pp-mcp",
      "env": {
        "LEMMY_HOME": "/srv/lemmy"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `LEMMY_DATA_DIR` overrides an explicit `--home` for that kind. Use `LEMMY_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `LEMMY_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `lemmy-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `lemmy-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `lemmy-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `LEMMY_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `LEMMY_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### comments

List and read comments

- **`lemmy-pp-cli comments get`** - Get one comment with its post, community, creator and counts
- **`lemmy-pp-cli comments list`** - List comments for a post or community

### communities

Discover and inspect communities

- **`lemmy-pp-cli communities get`** - Get a community's details, counts and moderators by name or id
- **`lemmy-pp-cli communities list`** - List communities known to the instance, sorted by activity or size

### federation

Federation with other fediverse instances

- **`lemmy-pp-cli federation`** - List linked, allowed and blocked federated instances (large payload; use --select)

### modlog

Public moderation log

- **`lemmy-pp-cli modlog`** - Read the public moderation log for the instance or one community

### posts

List and read posts

- **`lemmy-pp-cli posts get`** - Get one post with its community, creator, counts and cross-posts
- **`lemmy-pp-cli posts list`** - List posts, optionally scoped to a community, with sort and listing filters

### site

Instance site info and live instance-wide search

- **`lemmy-pp-cli site get`** - Get the instance's site info, admins, version and aggregate counts
- **`lemmy-pp-cli site search`** - Search posts, comments, communities and users on the instance

### users

User profiles

- **`lemmy-pp-cli users`** - Get a user's profile, counts, moderated communities, and recent posts and comments


### communities


- **`lemmy-pp-cli communities compare`** - Compare subscribers, activity and moderator counts for several communities side by side, across instances.

- **`lemmy-pp-cli communities mods`** - List a community's moderators with their activity, account age and the other communities they moderate.


### federation


- **`lemmy-pp-cli federation summary`** - See how many instances this server links, allows and blocks, broken down by software and version.


### instance


- **`lemmy-pp-cli instance compare`** - Compare several Lemmy instances' versions, user counts and activity side by side.


### modlog


- **`lemmy-pp-cli modlog digest`** - Count moderation actions over a window, grouped by action type and moderator.


### posts


- **`lemmy-pp-cli posts crossposts`** - Find posts linking a URL (first --pages search pages), grouped by community.


### thread


- **`lemmy-pp-cli thread`** - Read a post and its whole nested comment tree in one command, as an indented outline or nested JSON.


### users


- **`lemmy-pp-cli users activity`** - Summarize where a user posts and comments, with counts, score totals and top-scored items overall.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`lemmy-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`lemmy-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`lemmy-pp-cli learnings list`** - Inspect taught rows
- **`lemmy-pp-cli learnings forget <query>`** - Undo a teach
- **`lemmy-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`lemmy-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`lemmy-pp-cli teach-pattern`** - Install a query/resource template up front
- **`lemmy-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `LEMMY_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `lemmy-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
lemmy-pp-cli comments list

# JSON for scripting and agents
lemmy-pp-cli comments list --json
# Filter to specific fields by name
lemmy-pp-cli comments list --json --select <field>[,<field>...]

# Dry run — show the request without sending
lemmy-pp-cli comments list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
lemmy-pp-cli comments list --agent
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
lemmy-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `lemmy-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/lemmy-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\lemmy-pp-cli\config.toml` on Windows; `--home`, `LEMMY_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `LEMMY_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `LEMMY_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- List items with `posts list`, `comments list` or `communities list` (a missing post, comment or community also exits 3)

### API-specific
- **couldnt_find_community for a remote community** — The instance has not federated it yet; query its home instance with LEMMY_BASE_URL=https://<home>/api/v3
- **HTTP 429 or rate_limit_error** — Lower --limit, add a pause between calls, or point LEMMY_BASE_URL at a less busy instance
- **federation output is huge** — Use lemmy-pp-cli federation summary, or add --select federated_instances.blocked.domain
- **incorrect_login error** — That endpoint needs an account; this CLI only covers public reads

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**pythorhead**](https://github.com/db0/pythorhead) — Python
- [**lemmy-js-client**](https://github.com/LemmyNet/lemmy-js-client) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
