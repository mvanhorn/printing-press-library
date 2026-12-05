# DEV Community CLI

**Read dev.to like an agent: URL-to-markdown articles, flat comment threads, and tag digests from a local store, no API key needed.**

devto-pp-cli wraps the keyless read surface of the Forem API v1 that powers dev.to. Beyond every public endpoint, it adds read for URL-to-markdown, thread for flat comment trees, digest and tag-pulse over synced articles, and org-pulse and author reports.

## Install

The recommended path installs both the `devto-pp-cli` binary and the `pp-devto` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install devto
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install devto --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install devto --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install devto --agent claude-code
npx -y @mvanhorn/printing-press-library install devto --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/cmd/devto-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/devto-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install devto --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-devto --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-devto --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install devto --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/devto-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/social-and-messaging/devto/cmd/devto-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "devto": {
      "command": "devto-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`devto-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `DEVTO_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `DEVTO_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export DEVTO_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
devto-pp-mcp --transport http
```

Set `DEVTO_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No account or API key is needed. The CLI only uses dev.to's public read endpoints. Endpoints that need a DEV api-key (reading list, followers, publishing) are intentionally not included.

## Quick Start

```bash
# Confirm the CLI is installed and configured
devto-pp-cli doctor --dry-run

# Top Go posts of the past week
devto-pp-cli articles get --tag go --top 7 --per-page 5 --agent

# Read one article as markdown from its URL
devto-pp-cli read https://dev.to/ben/meme-monday-4f37

# Pull recent articles into the local store
devto-pp-cli sync --resources articles --max-pages 2

# See which tags draw the most engagement in what you synced
devto-pp-cli tag-pulse --limit 10

```

## Unique Features

### Agent-native reading
- **`read`** — Paste a dev.to URL, username/slug path, or id and get the article front matter plus its markdown body, optionally with the comment thread.

  _Reach for this instead of web-fetching a dev.to page: you get the author's markdown with no nav chrome._

  ```bash
  devto-pp-cli read https://dev.to/ben/meme-monday-4f37 --with-comments
  ```
- **`thread`** — Read a whole comment thread as flat, depth-annotated rows with author, reply count, and plain text.

  _Use it when you need to know what commenters said about an article without parsing nested JSON._

  ```bash
  devto-pp-cli thread 5152084 --max-depth 2 --agent
  ```

### Local state that compounds
- **`digest`** — One ranked, deduplicated list of the best recent posts across several tags.

  _Use it for newsletter curation or a weekly catch-up across topics._

  ```bash
  devto-pp-cli digest --tags go,devops --days 7 --rank velocity --agent
  ```
- **`tag-pulse`** — Per-tag article counts, average reactions, comments and reading time, or one tag's co-occurring tags and top authors.

  _Use it to judge which topics are crowded versus hungry before writing or curating._

  ```bash
  devto-pp-cli tag-pulse go --agent
  ```
- **`unanswered`** — Recent posts in chosen tags that have no comments yet, oldest first.

  _Use it to find questions waiting for an answer in a community you support._

  ```bash
  devto-pp-cli unanswered --tags help,discuss --days 14 --agent
  ```

### People and organizations
- **`org-pulse`** — An organization's posts, reactions, comments, top posts, active authors, and top tags over a window.

  _Use it for a DevRel weekly or monthly performance check._

  ```bash
  devto-pp-cli org-pulse devteam --days 30 --agent
  ```
- **`author`** — A user's posting cadence, median reactions, top tags, and best posts.

  _Use it to vet an author or understand what works for them._

  ```bash
  devto-pp-cli author ben --agent
  ```

## Recipes

### Weekly multi-tag digest

```bash
devto-pp-cli digest --tags go,kubernetes --days 7 --rank velocity --limit 10
```

Run after syncing articles; dedupes posts that appear in several tags.

### Narrow a large article listing

```bash
devto-pp-cli articles get --tag ai --top 7 --per-page 10 --agent --select id,title,public_reactions_count,url
```

Article listings are verbose; select only the fields you need.

### Agent reads a thread

```bash
devto-pp-cli thread 5152084 --max-depth 2 --agent
```

Flat rows with depth and author instead of nested JSON.

### DevRel org check

```bash
devto-pp-cli org-pulse devteam --days 30
```

Posts, reactions, top authors and tags for the organization.

## Usage

Run `devto-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as the learn journal and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `DEVTO_CONFIG_DIR`, `DEVTO_DATA_DIR`, `DEVTO_STATE_DIR`, or `DEVTO_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `DEVTO_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export DEVTO_HOME=/srv/devto
devto-pp-cli doctor
```

Under `DEVTO_HOME=/srv/devto`, the four dirs resolve to `/srv/devto/config`, `/srv/devto/data`, `/srv/devto/state`, and `/srv/devto/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:DEVTO_HOME = "C:\srv\devto"
devto-pp-cli doctor
```

Under `$env:DEVTO_HOME = "C:\srv\devto"`, the four dirs resolve to `C:\srv\devto\config`, `C:\srv\devto\data`, `C:\srv\devto\state`, and `C:\srv\devto\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "devto": {
      "command": "devto-pp-mcp",
      "env": {
        "DEVTO_HOME": "/srv/devto"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `DEVTO_DATA_DIR` overrides an explicit `--home` for that kind. Use `DEVTO_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `DEVTO_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `devto-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `devto-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `devto-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `DEVTO_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `DEVTO_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### articles

Manage articles

- **`devto-pp-cli articles get`** - This endpoint allows the client to retrieve a list of articles.

"Articles" are all the posts that users create on DEV/Forem that typically show up in the feed. They can be a blog post, a discussion question, a help thread etc. but are referred to as articles within the code.

By default it will return featured, published articles ordered by descending popularity.

It supports pagination, each page will contain `30` articles by default.

### Query Parameter Usage Tips:
- **Filtering by Tags**:
  - Use `tag` to filter articles containing a single exact tag (e.g. `tag=discuss`).
  - Use `tags` to retrieve articles containing *any* of the comma-separated list of tags (e.g. `tags=javascript,css`).
  - Use `tags_exclude` to filter out articles containing any of the comma-separated list of tags (e.g. `tags_exclude=node,java`).
- **Filtering by User / Organization**:
  - Use `username` to retrieve articles belonging to a specific User or Organization. Articles are returned in reverse chronological publication order.
- **State Options**:
  - Use `state=fresh` to fetch fresh articles.
  - Use `state=rising` to fetch rising/trending articles.
  - Combine `state=all` with `username` to fetch up to `1000` articles (both published and unpublished) from that user/organization in a single page.
- **Top / Popularity**:
  - Use `top=N` to return the most popular articles published in the last `N` days (e.g. `top=7` for top articles of the week, `top=30` for top of the month). This parameter can be combined with `tag` to find top articles in a specific niche.
- **Collections**:
  - Use `collection_id` to retrieve articles belonging to a specific collection/series, sorted chronologically.
- **Pagination Limits**:
  - Unauthenticated requests are limited to `page <= 1000` and a maximum pagination offset (`(page - 1) * per_page`) of `30000`. This keyless CLI cannot paginate past that limit.
- **`devto-pp-cli articles get-by-id`** - This endpoint allows the client to retrieve a single published article given its unique numerical `id`.

### Integration Tip:
- Returns the complete serialized article object including its HTML/markdown representation, tags, and author profile details.
- To retrieve an article using its URL path structure instead of its numeric ID, use the `/api/articles/{username}/{slug}` endpoint.
- **`devto-pp-cli articles get-by-path`** - This endpoint allows the client to retrieve a single published article given its `username` and `slug` (the URL-friendly path identifier).

### Usage Tip:
- Handy for resolving absolute Forem/DEV article URLs (e.g., `https://dev.to/username/slug`) into their corresponding API data models.
- **`devto-pp-cli articles get-latest`** - This endpoint allows the client to retrieve a list of articles ordered strictly by descending publication date.

### Usage Tips:
- Bypasses all Forem/DEV feed personalization and popularity algorithms.
- Ideal for building RSS feeds, chronological timelines, or "latest posts" widgets.
- Supports standard `page` and `per_page` query parameters. Unauthenticated requests are limited to `page <= 1000` and a maximum pagination offset (`(page - 1) * per_page`) of `30000`; this keyless CLI cannot paginate past that limit.
- **`devto-pp-cli articles search`** - This endpoint allows the client to search for articles.

### Search Guidance:
- **q**: The search query term. Matches against article titles, tags, and body content.
- **top**: Restricts search results to articles published within the last `N` days.
- **page** & **per_page**: Standard pagination support. Unauthenticated requests are limited to `page <= 1000` and a maximum pagination offset (`(page - 1) * per_page`) of `30000`; this keyless CLI cannot paginate past that limit.

### comments

Manage comments

- **`devto-pp-cli comments get-by-article-id`** - This endpoint allows the client to retrieve all comments belonging to an article or podcast episode as threaded conversations.

### Threaded Structure & Pagination Tips:
- **Threaded Format**: Comments are returned as a tree structure (nested arrays of replies). Each top-level comment contains its nested child comments recursively.
- **Query Constraints**: You must provide either `a_id` (Article ID) OR `p_id` (Podcast Episode ID) to fetch comments. Specifying both is not supported.
- **Pagination**: When paginating, the `page` parameter filters the *top-level* comments only. All replies to those top-level comments are returned nested inline, regardless of page index.
- If the `page` parameter is omitted, the response returns the full comment tree in a single payload.
- **`devto-pp-cli comments get-by-id`** - This endpoint allows the client to retrieve a specific comment and all of its nested descendant replies.

### Integration Tip:
- Handy for linking directly to a deep comment thread or loading individual comment replies on demand.

### organizations

Manage organizations


  It supports pagination, each page will contain 10 tags by default.
- **`devto-pp-cli organizations get-username`** - Retrieve public profile information for a single organization by its username.

### Integration Tip:
- Bypasses authentication.
- Returns details like Tech Stack, Tagline, Story, website URLs, and joined date.

### podcast-episodes

Manage podcast episodes

- **`devto-pp-cli podcast-episodes`** - Retrieve a list of podcast episodes published on the platform.

        ### Integration Guidance:
        - Bypasses authentication (can be accessed publicly).
        - Only returns active episodes belonging to published/reachable podcasts.
        - Episodes are returned in reverse chronological order based on their publication date.
        - The `username` query parameter is the unique slug of the podcast channel (e.g. `codenewbie`).

        It supports pagination, each page will contain 30 episodes by default.

### profile-images

Manage profile images

- **`devto-pp-cli profile-images <username>`** - Retrieve the profile image URL and configuration for a user or organization by username.

        ### Integration Details:
        - Bypasses authentication.
        - Convenient for quickly displaying avatars/icons in comments lists, headers, or sidebar elements without requesting the full user profile model.

### tags

Manage tags

- **`devto-pp-cli tags get`** - Retrieve a list of tags used on the platform, ordered by popularity.

### Integration Tips:
- Bypasses authentication (can be accessed publicly).
- Ordered by overall popularity/usage metrics on the platform.
- Useful for autocomplete inputs in article editors and tag selection screens in settings.
- Supports global navigation and explore lists.
- Pass `name` to look up one tag by its exact name, for example to find its ID.
  The lookup also finds tags that are not supported.

It supports pagination, each page will contain 10 tags by default.
- **`devto-pp-cli tags get-supported`** - Retrieve every tag supported on the platform (or current subforem), ordered by popularity.

### Integration Tips:
- Bypasses authentication (can be accessed publicly).
- Not paginated: returns the complete list of supported tags in a single response.
- Edge cached; changes to a tag's supported status are purged from the cache automatically.

### trends

Manage trends

- **`devto-pp-cli trends get`** - Retrieve a list of active trends.

### Trends Overview & Score Calculation:
- Trends represent hot topics or semantic themes currently being heavily discussed in the community.
- They are computed by clustering semantic concept embeddings of recently published articles.
- The `score` reflects the volume and engagement (views, comments, reactions) of articles associated with the trend.
- Returned trends are ordered by score and recency.
- Publicly accessible without authentication.

It supports pagination, each page will contain 10 trends by default.
- **`devto-pp-cli trends get-idorslug`** - Retrieve details of a single trend using either its numeric ID or unique slug.

### Usage Guidance:
- Useful for loading details of a trending topic (description, score, and slug details) to render header sections on trending tag or topic pages.

### users

Manage users

- **`devto-pp-cli users get`** - Retrieve a single user by numeric id. For usernames use users get-by-username.
- **`devto-pp-cli users get-by-username`** - Look up a user profile by username.

### videos

Manage videos

- **`devto-pp-cli videos`** - Retrieve a list of articles that contain uploaded videos.

### Videos Overview:
- Bypasses authentication (can be accessed publicly).
- Returns articles that are published and include a video asset.
- Articles are ordered by descending popularity (views, watch time, and reactions).
- By default, returns 24 video articles per page.


### author


- **`devto-pp-cli author`** - A user's posting cadence, median reactions, top tags, and best posts.


### digest


- **`devto-pp-cli digest`** - One ranked, deduplicated list of the best recent posts across several tags.


### org-pulse


- **`devto-pp-cli org-pulse`** - An organization's posts, reactions, comments, top posts, active authors, and top tags over a window.


### read


- **`devto-pp-cli read`** - Paste a dev.to URL, username/slug path, or id and get the article front matter plus its markdown body, optionally with the comment thread.


### tag-pulse


- **`devto-pp-cli tag-pulse`** - Per-tag article counts, average reactions, comments and reading time, or one tag's co-occurring tags and top authors.


### thread


- **`devto-pp-cli thread`** - Read a whole comment thread as flat, depth-annotated rows with author, reply count, and plain text.


### unanswered


- **`devto-pp-cli unanswered`** - Recent posts in chosen tags that have no comments yet, oldest first.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`devto-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`devto-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`devto-pp-cli learnings list`** - Inspect taught rows
- **`devto-pp-cli learnings forget <query>`** - Undo a teach
- **`devto-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`devto-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`devto-pp-cli teach-pattern`** - Install a query/resource template up front
- **`devto-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `DEVTO_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `devto-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
devto-pp-cli articles get

# JSON for scripting and agents
devto-pp-cli articles get --json
# Filter to specific fields
devto-pp-cli articles get --json --select ai_disclosure_label,ai_disclosure_level,canonical_url

# Dry run — show the request without sending
devto-pp-cli articles get --dry-run

# Agent mode — JSON + compact + no prompts in one flag
devto-pp-cli articles get --agent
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
devto-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `devto-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/devto-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\devto-pp-cli\config.toml` on Windows; `--home`, `DEVTO_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `DEVTO_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `DEVTO_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `devto-pp-cli articles get --per-page 5` to see what is available

### API-specific
- **HTTP 429 Retry later** — The CLI waits for Retry-After automatically; lower --max-pages or add --rate-limit 1 for long syncs
- **digest or tag-pulse shows nothing** — Run devto-pp-cli sync --resources articles first; these read the local store
- **401 unauthorized on an endpoint** — That endpoint needs a DEV api-key and is outside this CLI's keyless scope

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**nickytonline/dev-to-mcp**](https://github.com/nickytonline/dev-to-mcp) — TypeScript (46 stars)
- [**furkankoykiran/DevTo-MCP**](https://github.com/furkankoykiran/DevTo-MCP) — TypeScript (6 stars)
- [**pipeworx-io/mcp-devto**](https://github.com/pipeworx-io/mcp-devto) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
