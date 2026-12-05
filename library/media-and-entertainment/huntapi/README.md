# HuntAPI CLI

**From a media URL to a local file or clean metadata in one command, with free pre-flight checks, credit-aware batches and a local job history.**

Download video and audio from YouTube, TikTok, Instagram, X, Vimeo, Twitch, Reddit and more without running yt-dlp yourself. download waits for the job and saves the file, preflight filters a URL list for free before you spend credits, and history, spend and manifest keep the history the API itself does not.

## Install

The recommended path installs both the `huntapi-pp-cli` binary and the `pp-huntapi` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install huntapi
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install huntapi --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install huntapi --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install huntapi --agent claude-code
npx -y @mvanhorn/printing-press-library install huntapi --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/cmd/huntapi-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/huntapi-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine huntapi-pp-cli`. On Unix, mark it executable: `chmod +x huntapi-pp-cli`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install huntapi --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-huntapi --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-huntapi --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install huntapi --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/huntapi-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `HUNTAPI_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/media-and-entertainment/huntapi/cmd/huntapi-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "huntapi": {
      "command": "huntapi-pp-mcp",
      "env": {
        "HUNTAPI_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`huntapi-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `HUNTAPI_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `HUNTAPI_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export HUNTAPI_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
huntapi-pp-mcp --transport http
```

Set `HUNTAPI_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the install and configuration without calling the API
huntapi-pp-cli doctor --dry-run

# See how many credits are left before downloading anything
huntapi-pp-cli usage --select remaining,renewal_date

# Inspect a URL for free: title, duration and file size
huntapi-pp-cli media --query 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --select metadata.title,metadata.duration,metadata.filesize_human

# Download the audio as mp3 and save it locally (1 credit)
huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --save ./media

# Review what you downloaded and the hosted file URLs
huntapi-pp-cli history --since 1d --json --select id,status,title,response_url

```

## Unique Features

### From URL to file
- **`download`** — Turn a media URL into a saved video or audio file in one command: submit, wait with progress, save.

  _Reach for this when an agent needs the actual file for a URL: one call instead of three. A new download costs 1 credit; the same URL with the same options is reused for free (pass --force to pay again)._

  ```bash
  huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --save ./media
  ```

### Credit-aware batches
- **`preflight`** — Check a list of URLs for free and drop unavailable, too long, too large or already-downloaded items before spending credits.

  _Run this before any batch so credits only go to URLs that will succeed and are not already downloaded._

  ```bash
  huntapi-pp-cli preflight urls.txt --max-duration 3600 --out kept.txt --agent
  ```
- **`reconcile`** — Refresh every unfinished job at once, save finished files and optionally retry failures under a credit cap.

  _Use this after a crash or lost webhooks to recover every job without re-submitting the ones that finished. --retry-failed spends 1 credit per resubmit, capped by --max-credits and your balance._

  ```bash
  huntapi-pp-cli reconcile --save ./media --retry-failed --max-credits 5
  ```

### Local state that compounds
- **`history`** — List the download jobs this CLI submitted or polled, with status, title and hosted file URL, even after a webhook was lost.

  _Use this to find earlier jobs and their file URLs without keeping your own ledger._

  ```bash
  huntapi-pp-cli history --status Running --since 7d --agent
  ```
- **`spend`** — See credits spent per day, week, endpoint or platform, your burn rate and how many days the balance lasts until renewal.

  _Use this to plan crawl size against the remaining credits and the renewal date._

  ```bash
  huntapi-pp-cli spend --by week --since 30d --agent
  ```
- **`manifest`** — Export one row per completed download with its source URL, title, channel, duration, hosted file URL, and local path and sha256 once saved.

  _Use this to hand a dataset or archive its provenance file in one step; --saved-only keeps only files saved to disk._

  ```bash
  huntapi-pp-cli manifest --since 7d --format jsonl
  ```

## Recipes

### Audio for a transcription pipeline

```bash
huntapi-pp-cli download 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --audio --max-duration 1800 --save ./audio
```

Saves an mp3 capped at 30 minutes (1 credit). A later run with the same options reuses the job instead of paying again; different options, or --force, submit a new download.

### Filter a list before paying

```bash
huntapi-pp-cli preflight urls.txt --max-duration 3600 --out kept.txt
```

Free metadata check that drops unavailable, too long or already-downloaded URLs and compares the rest with your credits.

### Small metadata for an agent

```bash
huntapi-pp-cli media --query 'https://www.youtube.com/watch?v=Z5YP8kznWZs' --agent --select metadata.title,metadata.channel,metadata.duration,metadata.filesize_human,metadata.extractor
```

The metadata payload is wide and nested under metadata; --select keeps only the fields the agent needs.

### Recover after a crash

```bash
huntapi-pp-cli reconcile --save ./media
```

Re-polls every unfinished job and saves the files that finished meanwhile.

### Weekly credit check

```bash
huntapi-pp-cli spend --by week --since 30d
```

Shows spend per week, burn rate and days left until renewal.

## Usage

Run `huntapi-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `HUNTAPI_CONFIG_DIR`, `HUNTAPI_DATA_DIR`, `HUNTAPI_STATE_DIR`, or `HUNTAPI_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `HUNTAPI_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export HUNTAPI_HOME=/srv/huntapi
huntapi-pp-cli doctor
```

Under `HUNTAPI_HOME=/srv/huntapi`, the four dirs resolve to `/srv/huntapi/config`, `/srv/huntapi/data`, `/srv/huntapi/state`, and `/srv/huntapi/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:HUNTAPI_HOME = "C:\srv\huntapi"
huntapi-pp-cli doctor
```

Under `$env:HUNTAPI_HOME = "C:\srv\huntapi"`, the four dirs resolve to `C:\srv\huntapi\config`, `C:\srv\huntapi\data`, `C:\srv\huntapi\state`, and `C:\srv\huntapi\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "huntapi": {
      "command": "huntapi-pp-mcp",
      "env": {
        "HUNTAPI_HOME": "/srv/huntapi"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `HUNTAPI_DATA_DIR` overrides an explicit `--home` for that kind. Use `HUNTAPI_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `HUNTAPI_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `huntapi-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `huntapi-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `huntapi-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `HUNTAPI_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and download reuse and `history` see no earlier jobs. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `HUNTAPI_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### Endpoints (generated)

- **`huntapi-pp-cli audio --query <url>`** - Submit an audio download (1 credit) and get a job id; follow it with `wait`.
- **`huntapi-pp-cli video --query <url>`** - Submit a video download (1 credit) and get a job id; follow it with `wait`.
- **`huntapi-pp-cli huntapi-jobs <job-id>`** - Read one job once: status, progress (0-100) and result.
- **`huntapi-pp-cli media --query <url>`** - Free: file size and full metadata for a media URL, nested under `metadata`.
- **`huntapi-pp-cli usage`** - Credit balance, subscription, packs and renewal date of your HuntAPI account.
- **`huntapi-pp-cli stats --engine video`** - Last-hour engine or endpoint health. Enabled per account: HTTP 403 (exit 4) means HuntAPI support has not activated it; your key is fine.

### Workflows (hand-built)

- **`huntapi-pp-cli download <url>`** - Submit, wait with progress and save one URL. 1 credit for a new download; the same URL with the same options is reused for free (`--force` pays again).
- **`huntapi-pp-cli wait <job-id>`** - Block until a job finishes, then print or `--save` the file. Exit 0 completed, 2 rejected, 3 media not found, 5 failed or still running.
- **`huntapi-pp-cli batch <file|-|url...>`** - Download a URL list (or URLs passed as arguments) with bounded concurrency; reuses earlier downloads and stops at `--max-credits`, your balance, or a 402. Through MCP, pass the URLs: local list files are refused.
- **`huntapi-pp-cli preflight <file|-|url...>`** - Free check of a URL list: drops unavailable, too long, too large or already-downloaded URLs (same `--audio`, `--quality`, `--format` and `--download-type` as the next batch) and compares the rest with your balance.
- **`huntapi-pp-cli history`** - List the jobs this CLI submitted or polled (local store), with status, title and hosted file URL.
- **`huntapi-pp-cli reconcile`** - Re-poll unfinished jobs, `--save` finished files, and `--retry-failed` under a required `--max-credits`.
- **`huntapi-pp-cli spend`** - Jobs per day, week, endpoint or platform, burn rate, runway to renewal, and credits spent outside this CLI.
- **`huntapi-pp-cli manifest`** - One row per completed download: source URL, metadata, hosted file URL, local path and sha256 (`--saved-only`).

### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`huntapi-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`huntapi-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`huntapi-pp-cli learnings list`** - Inspect taught rows
- **`huntapi-pp-cli learnings forget <query>`** - Undo a teach
- **`huntapi-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`huntapi-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`huntapi-pp-cli teach-pattern`** - Install a query/resource template up front
- **`huntapi-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `HUNTAPI_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `huntapi-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
huntapi-pp-cli huntapi-jobs 01JD8Q5V4ZK3

# JSON for scripting and agents
huntapi-pp-cli huntapi-jobs 01JD8Q5V4ZK3 --json
# Filter to specific fields
huntapi-pp-cli huntapi-jobs 01JD8Q5V4ZK3 --json --select args,completed_at,created_at

# Dry run — show the request without sending
huntapi-pp-cli huntapi-jobs 01JD8Q5V4ZK3 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
huntapi-pp-cli huntapi-jobs 01JD8Q5V4ZK3 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - `preflight -` and `batch -` read a URL list from stdin
- **Local history** - `history`, `spend`, `manifest` and `preflight` read the local SQLite store that every download and job poll writes to
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Health Check

```bash
huntapi-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `huntapi-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/huntapi-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\huntapi-pp-cli\config.toml` on Windows; `--home`, `HUNTAPI_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `HUNTAPI_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `HUNTAPI_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `HUNTAPI_API_KEY` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `huntapi-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `huntapi-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $HUNTAPI_API_KEY`
**Not found errors (exit code 3)**
- Check the job id is correct; `huntapi-pp-cli history` lists the jobs this CLI recorded
- A job id HuntAPI no longer knows is marked NotFound locally; run `download` again to resubmit

### API-specific
- **HTTP 401 Invalid API Key** — export HUNTAPI_API_KEY=<your key from https://app.huntapi.com>
- **HTTP 402 on a download** — You are out of credits: check huntapi-pp-cli usage and top up at https://www.huntapi.com/pricing
- **HTTP 403 (exit 4) on stats** — Health stats are enabled per account; contact HuntAPI support to activate them. Your key is fine.
- **A job ends in Error for a private, deleted or age-restricted video** — Run huntapi-pp-cli preflight on the URL list first; it drops URLs whose metadata cannot be read

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**huntapi-mcp**](https://github.com/huntapi/huntapi-mcp) — TypeScript
- [**huntapi-cli**](https://github.com/huntapi/huntapi-cli) — TypeScript
- [**huntapi-python**](https://github.com/huntapi/huntapi-python) — Python
- [**huntapi-node**](https://github.com/huntapi/huntapi-node) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
