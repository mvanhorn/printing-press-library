# GitLab CLI

**Read any public GitLab project without a token: issues, merge requests, releases, CI and code, on gitlab.com or your own host.**

Keyless reads across GitLab projects, issues, merge requests, releases, repository files, pipelines, groups and users, plus compound commands that answer real questions in one call. releases diff shows what changed between two tags, issues fixed-in finds the first release with a fix, pipelines health tells flaky CI from broken CI, and upstream check sweeps your upstreams for new tags.

## Install

The recommended path installs both the `gitlab-pp-cli` binary and the `pp-gitlab` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install gitlab
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install gitlab --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install gitlab --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install gitlab --agent claude-code
npx -y @mvanhorn/printing-press-library install gitlab --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/cmd/gitlab-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/gitlab-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install gitlab --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-gitlab --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-gitlab --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install gitlab --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/gitlab-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/gitlab/cmd/gitlab-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "gitlab": {
      "command": "gitlab-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`gitlab-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `GITLAB_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `GITLAB_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export GITLAB_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
gitlab-pp-mcp --transport http
```

Set `GITLAB_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No token needed. The CLI only uses GitLab endpoints that answer anonymous requests, so it works on gitlab.com and on any self-managed GitLab that allows public access. Point it at another host with GITLAB_BASE_URL (for example https://gitlab.gnome.org/api/v4). Anonymous requests on gitlab.com are limited to 500 per minute per IP.

## Quick Start

```bash
# Check config and the API base URL without touching the network
gitlab-pp-cli doctor --dry-run

# Find a public project by name
gitlab-pp-cli projects list --search inkscape --per-page 5

# One-screen summary of a project
gitlab-pp-cli projects brief gitlab-org/gitlab-runner

# See what changed between two versions
gitlab-pp-cli releases diff gitlab-org/gitlab-runner v17.5.0 v17.6.0

# Check whether CI on the default branch is healthy
gitlab-pp-cli pipelines health gitlab-org/gitlab-runner --ref main

```

## Unique Features

### Release tracking
- **`releases diff`** — See what changed between two tags: commit count, authors, files grouped by directory, build-file touches flagged, and release notes in range.

  _Reach for this before bumping a pinned upstream version to judge whether the bump is trivial._

  ```bash
  gitlab-pp-cli releases diff gitlab-org/gitlab-runner v17.5.0 v17.6.0 --agent
  ```
- **`issues fixed-in`** — Find the earliest tag that contains the fix for an issue, or report that the fix is merged but unreleased.

  _Use when asked whether an upstream bug fix has shipped in a release._

  ```bash
  gitlab-pp-cli issues fixed-in gitlab-org/gitlab-runner 29497 --agent
  ```
- **`upstream check`** — Sweep a list of GitLab projects and report which ones published a new tag since the last check (or within a --since window).

  _Weekly packager sweep across many upstreams in one command._

  ```bash
  gitlab-pp-cli upstream check gitlab-org/gitlab-runner inkscape/inkscape --agent
  ```

### One-shot answers
- **`projects brief`** — One-screen summary of a project: stars, forks, languages, latest release or tag, default-branch CI status, open issue and MR counts.

  _First call on any unfamiliar GitLab project; replaces several raw API calls._

  ```bash
  gitlab-pp-cli projects brief gitlab-org/gitlab-runner --agent
  ```
- **`pipelines health`** — Pass rate, median duration, flaky same-SHA pairs and top failing jobs over the last N pipelines on a ref, or whether one commit was green.

  _Use before pinning an upstream ref to tell flaky CI from broken CI._

  ```bash
  gitlab-pp-cli pipelines health gitlab-org/gitlab-runner --ref main --last 20 --agent
  ```
- **`merge-requests digest`** — One combined record for a merge request: metadata, commits, per-file diff stats, approvals, participants, latest pipeline and related issues.

  _Answer 'what is the state of MR !N' in one call without a token._

  ```bash
  gitlab-pp-cli merge-requests digest gitlab-org/gitlab-runner 8022 --agent
  ```
- **`groups pulse`** — Per-project open issues, open MRs, last activity and days since last tag for every project in a group, sorted by staleness.

  _Spot dormant or backlogged projects in a group without opening each one._

  ```bash
  gitlab-pp-cli groups pulse inkscape --limit 10 --agent
  ```

## Recipes

### Has my bug fix shipped?

```bash
gitlab-pp-cli issues fixed-in gitlab-org/gitlab-runner 29497 --agent
```

Follows the merge requests GitLab records as closing the issue to their merge commit and reports the earliest tag that contains it; merged MRs that only mention the issue never count as the fix.

### Narrow a big MR list

```bash
gitlab-pp-cli projects merge-requests list gitlab-org/gitlab-runner --state merged --per-page 5 --agent --select iid,title,author.username,merged_at
```

Merge request objects are large; --select keeps only the fields an agent needs.

### Release bump review

```bash
gitlab-pp-cli releases diff gitlab-org/gitlab-runner v17.5.0 v17.6.0 --agent
```

Commit count, authors, files by directory and build-file touches between two tags.

### Weekly upstream sweep

```bash
gitlab-pp-cli upstream check gitlab-org/gitlab-runner inkscape/inkscape fdroid/fdroidclient
```

The first run records a baseline; later runs report projects with a new tag since the previous run. Add --since 7d for a one-shot answer without stored state.

## Usage

Run `gitlab-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `GITLAB_CONFIG_DIR`, `GITLAB_DATA_DIR`, `GITLAB_STATE_DIR`, or `GITLAB_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `GITLAB_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export GITLAB_HOME=/srv/gitlab
gitlab-pp-cli doctor
```

Under `GITLAB_HOME=/srv/gitlab`, the four dirs resolve to `/srv/gitlab/config`, `/srv/gitlab/data`, `/srv/gitlab/state`, and `/srv/gitlab/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:GITLAB_HOME = "C:\srv\gitlab"
gitlab-pp-cli doctor
```

Under `$env:GITLAB_HOME = "C:\srv\gitlab"`, the four dirs resolve to `C:\srv\gitlab\config`, `C:\srv\gitlab\data`, `C:\srv\gitlab\state`, and `C:\srv\gitlab\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "gitlab": {
      "command": "gitlab-pp-mcp",
      "env": {
        "GITLAB_HOME": "/srv/gitlab"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `GITLAB_DATA_DIR` overrides an explicit `--home` for that kind. Use `GITLAB_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `GITLAB_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `gitlab-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `gitlab-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `gitlab-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `GITLAB_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `GITLAB_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### groups

Read groups (list, projects, subgroups, pulse)

- **`gitlab-pp-cli groups`** - Lists public groups. Anonymous requests return only public groups.

### projects

Read projects and their issues, merge requests, pipelines, releases and repository

- **`gitlab-pp-cli projects get`** - Retrieves details on a specified project. This endpoint can be accessed without authentication if the project is publicly accessible.
- **`gitlab-pp-cli projects list`** - Lists public projects. Filter with --search, --topic, --order-by.

### topics

Read topics

- **`gitlab-pp-cli topics`** - Lists project topics sorted by the number of associated projects.

### users

Read users, their projects and events

- **`gitlab-pp-cli users`** - Look up public users, typically with --username. Anonymous callers must filter by username or search.


### groups


- **`gitlab-pp-cli groups pulse`** - Per-project open issues, open MRs, last activity and days since last tag for every project in a group, sorted by staleness.


### issues


- **`gitlab-pp-cli issues fixed-in`** - Find the earliest tag that contains the fix for an issue, or report that the fix is merged but unreleased.


### merge-requests


- **`gitlab-pp-cli merge-requests digest`** - One combined record for a merge request: metadata, commits, per-file diff stats, approvals, participants, latest pipeline and related issues.


### pipelines


- **`gitlab-pp-cli pipelines health`** - Pass rate, median duration, flaky same-SHA pairs and top failing jobs over the last N pipelines on a ref, or whether one commit was green.


### projects


- **`gitlab-pp-cli projects brief`** - One-screen summary of a project: stars, forks, languages, latest release or tag, default-branch CI status, open issue and MR counts.


### releases


- **`gitlab-pp-cli releases diff`** - See what changed between two tags: commit count, authors, files grouped by directory, build-file touches flagged, and release notes in range.


### upstream


- **`gitlab-pp-cli upstream check`** - Sweep a list of GitLab projects and report which ones published a new tag or release since the last check.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`gitlab-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`gitlab-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`gitlab-pp-cli learnings list`** - Inspect taught rows
- **`gitlab-pp-cli learnings forget <query>`** - Undo a teach
- **`gitlab-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`gitlab-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`gitlab-pp-cli teach-pattern`** - Install a query/resource template up front
- **`gitlab-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `GITLAB_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `gitlab-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
gitlab-pp-cli groups

# JSON for scripting and agents
gitlab-pp-cli groups --json
# Filter to specific fields
gitlab-pp-cli groups --json --select id,full_path,visibility,web_url

# Dry run — show the request without sending
gitlab-pp-cli groups --dry-run

# Agent mode — JSON + compact + no prompts in one flag
gitlab-pp-cli groups --agent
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
gitlab-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `gitlab-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/gitlab-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\gitlab-pp-cli\config.toml` on Windows; `--home`, `GITLAB_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `GITLAB_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `GITLAB_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Find a project path with `gitlab-pp-cli projects list --search runner`

### API-specific
- **401 Unauthorized on notes, labels, milestones or search** — Those GitLab endpoints require a token and are not part of this keyless CLI; use the web UI or glab with a token
- **403 Forbidden listing releases for a project** — The project hides Releases from anonymous users. projects brief falls back to the latest tag and releases diff sets releases_note; list tags with projects repository list-tags <project>
- **429 Too Many Requests** — Anonymous gitlab.com traffic is limited to 500 requests per minute; lower --limit on groups pulse or wait for the reset
- **404 for a project path** — Pass the full path such as gitlab-org/gitlab-runner, or the numeric project id

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**glab**](https://gitlab.com/gitlab-org/cli) — Go
- [**python-gitlab**](https://github.com/python-gitlab/python-gitlab) — Python
- [**gitbeaker**](https://github.com/jdalrymple/gitbeaker) — TypeScript
- [**gitlab-mcp**](https://github.com/zereight/gitlab-mcp) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
