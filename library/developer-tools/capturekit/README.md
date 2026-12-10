# CaptureKit CLI

**Screenshots, PDFs, page content and AI page analysis for any URL, plus visual diffs, Markdown corpora and a local history that stops you paying twice for the same capture.**

Every CaptureKit endpoint as a typed command: capture (PNG, JPEG, WebP, PDF with device presets, full page, element selectors, ad and cookie-banner removal), content, analyze and website (a plain HTTP fetch of one page). On top: shot and matrix reuse identical captures, diff and page-diff tell you what changed since the last run, markdown writes LLM-ready files, and batch, leads and spend handle URL lists and credits.

## Install

The recommended path installs both the `capturekit-pp-cli` binary and the `pp-capturekit` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install capturekit
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install capturekit --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install capturekit --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install capturekit --agent claude-code
npx -y @mvanhorn/printing-press-library install capturekit --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/cmd/capturekit-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/capturekit-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install capturekit --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-capturekit --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-capturekit --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install capturekit --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/capturekit-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `CAPTUREKIT_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/capturekit/cmd/capturekit-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "capturekit": {
      "command": "capturekit-pp-mcp",
      "env": {
        "CAPTUREKIT_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`capturekit-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `CAPTUREKIT_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `CAPTUREKIT_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export CAPTUREKIT_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
capturekit-pp-mcp --transport http
```

Set `CAPTUREKIT_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the install, config and key without spending credits
capturekit-pp-cli doctor

# Free call: confirms the key works and shows the remaining credits
capturekit-pp-cli usage --select credits,remaining,renewal_date

# One-credit screenshot saved to a named file; repeat runs reuse it
capturekit-pp-cli shot https://capturekit.dev --device iphone_14_pro

# Page metadata and links, narrowed to what you need
capturekit-pp-cli content --url https://capturekit.dev --select data.metadata.title,data.links.external

# Re-capture later and see whether the page changed
capturekit-pp-cli diff https://capturekit.dev

```

## Unique Features

### Change detection
- **`diff`** — Re-capture a page and see whether it looks different from its last screenshot, with a pixel-difference ratio and an optional highlight image (pixels for PNG and JPEG, a hash check for WebP and PDF; the first run stores the baseline).

  _Reach for it when an agent must answer 'did this page change visually' without comparing images by eye._

  ```bash
  capturekit-pp-cli diff https://capturekit.dev --threshold 0.01 --json
  ```
- **`page-diff`** — See which title, description, favicon, og:image and links changed on a page since the last fetch.

  _Answers 'what changed on this competitor page since last week' in one structured call._

  ```bash
  capturekit-pp-cli page-diff https://capturekit.dev --json
  ```
- **`history`** — List every capture, content or analyze fetch and detected change recorded for a URL or host.

  _Lets an agent check what it already has before spending credits again._

  ```bash
  capturekit-pp-cli history capturekit.dev --json
  ```

### Capture without waste
- **`shot`** — Save a screenshot or PDF of one URL to a well-named file, reusing an identical recent capture instead of paying again.

  _The default way for an agent to get one screenshot on disk with predictable naming and no duplicate spend._

  ```bash
  capturekit-pp-cli shot https://capturekit.dev --device iphone_14_pro --reuse-within 24h --json
  ```
- **`matrix`** — Screenshot one URL across several device presets and viewports at once into a dated folder with a manifest.

  _One command for responsive QA evidence across phones, tablets and desktop sizes._

  ```bash
  capturekit-pp-cli matrix https://capturekit.dev --devices iphone_14_pro,ipad --viewports 1280x800 --json
  ```
- **`spend`** — See credits this CLI spent by endpoint, day or domain and whether the account balance lasts until renewal.

  _Check before a large batch whether the credits will last._

  ```bash
  capturekit-pp-cli spend --by endpoint --json
  ```

### Page data for pipelines
- **`markdown`** — Turn URLs into Markdown files with provenance front matter; unchanged pages leave their files untouched, though each URL still costs one credit.

  _Use it to feed web pages into an LLM or RAG pipeline as clean files instead of JSON blobs._

  ```bash
  capturekit-pp-cli markdown https://capturekit.dev --dir corpus --json
  ```
- **`leads`** — Export emails and phone numbers found by earlier AI page analyses as one deduplicated row per contact, ready for a CRM. Reads the local store only; run analyze or batch analyze first.

  _Turns a batch of analyze calls into CRM-ready rows without hand-flattening nested arrays._

  ```bash
  capturekit-pp-cli leads --since 30d --csv
  ```

## Recipes

### Full-page PDF of an article

```bash
capturekit-pp-cli shot https://capturekit.dev/blog --format pdf --full-page
```

One credit, or free when an identical capture from the last 24h is on disk; the file name is derived from the URL and options.

### Narrow a page analysis to what matters

```bash
capturekit-pp-cli analyze --url https://capturekit.dev --agent --select data.summary,data.categories,data.emails
```

The analysis returns many fields; --select keeps the context small.

### Responsive QA set

```bash
capturekit-pp-cli matrix https://capturekit.dev --devices iphone_14_pro,ipad,pixel_7_pro
```

Three device captures in one dated folder with a manifest.

### Did the page change?

```bash
capturekit-pp-cli page-diff https://capturekit.dev --json
```

Lists changed metadata and added or removed links since the last fetch.

### Markdown for a RAG corpus

```bash
capturekit-pp-cli markdown https://capturekit.dev https://capturekit.dev/pricing --dir corpus
```

One .md per URL with front matter; unchanged pages are not rewritten.

## Usage

Run `capturekit-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CAPTUREKIT_CONFIG_DIR`, `CAPTUREKIT_DATA_DIR`, `CAPTUREKIT_STATE_DIR`, or `CAPTUREKIT_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CAPTUREKIT_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CAPTUREKIT_HOME=/srv/capturekit
capturekit-pp-cli doctor
```

Under `CAPTUREKIT_HOME=/srv/capturekit`, the four dirs resolve to `/srv/capturekit/config`, `/srv/capturekit/data`, `/srv/capturekit/state`, and `/srv/capturekit/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CAPTUREKIT_HOME = "C:\srv\capturekit"
capturekit-pp-cli doctor
```

Under `$env:CAPTUREKIT_HOME = "C:\srv\capturekit"`, the four dirs resolve to `C:\srv\capturekit\config`, `C:\srv\capturekit\data`, `C:\srv\capturekit\state`, and `C:\srv\capturekit\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "capturekit": {
      "command": "capturekit-pp-mcp",
      "env": {
        "CAPTUREKIT_HOME": "/srv/capturekit"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `CAPTUREKIT_DATA_DIR` overrides an explicit `--home` for that kind. Use `CAPTUREKIT_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CAPTUREKIT_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `capturekit-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `capturekit-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `capturekit-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `CAPTUREKIT_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), and nothing new is written to the store. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `CAPTUREKIT_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### analyze

- **`capturekit-pp-cli analyze`** - AI analysis of a page: summary, value proposition, target audience, key features, categories, use cases, emails and phone numbers (1 credit).

### capture

- **`capturekit-pp-cli capture`** - Capture a web page as PNG, JPEG, WebP or PDF (1 credit). The file is binary: send it to a file with --deliver file:<path> or redirect stdout, or use shot for automatic naming and reuse.

### capturekit-jobs

- **`capturekit-pp-cli capturekit-jobs <id>`** - Status, progress (0-100) and result of a job started with --is-async. Free. Terminal statuses: CompletedJob, Error, NotFound, BadRequest.

### content

- **`capturekit-pp-cli content`** - Extract a page's metadata (title, description, favicon, og:image), internal, external and social links, and optionally HTML, Markdown or the sitemap (1 credit).

### stats

- **`capturekit-pp-cli stats`** - Success rate and average response time over the last hour for an engine or endpoint (not scoped to your account). Free; enabled per account, HTTP 403 means ask support to activate it.

### usage

- **`capturekit-pp-cli usage`** - Credits remaining, subscription, packs, key quotas, rate limits and renewal date. Free.

### website

- **`capturekit-pp-cli website`** - Fetch a page with a plain HTTP request, no browser rendering (1 credit). Fast for HTML, metadata and link extraction.

### batch, request, wait

- **`capturekit-pp-cli batch <capture|content|analyze> [url...]`** - Run one endpoint over a URL list (args, --file or stdin) with --concurrency, a --max-credits cap, reuse of recent results and a resumable manifest.json.
- **`capturekit-pp-cli request <path>`** - Raw GET or POST to any CaptureKit path with --param and --body, binary-safe with -o.
- **`capturekit-pp-cli wait <job_id>`** - Poll an async job (started with --is-async) until it finishes, then print its result.


### diff


- **`capturekit-pp-cli diff`** - Re-capture a page and see whether it looks different from its last screenshot, with a pixel-difference ratio and an optional highlight image (pixels for PNG and JPEG, a hash check for WebP and PDF; the first run stores the baseline).


### history


- **`capturekit-pp-cli history`** - List every capture, content or analyze fetch and detected change recorded for a URL or host.


### leads


- **`capturekit-pp-cli leads`** - Export emails and phone numbers found by earlier AI page analyses as one deduplicated row per contact, ready for a CRM. Reads the local store only; run analyze or batch analyze first.


### markdown


- **`capturekit-pp-cli markdown`** - Turn URLs into Markdown files with provenance front matter; unchanged pages leave their files untouched, though each URL still costs one credit.


### matrix


- **`capturekit-pp-cli matrix`** - Screenshot one URL across several device presets and viewports at once into a dated folder with a manifest.


### page-diff


- **`capturekit-pp-cli page-diff`** - See which title, description, favicon, og:image and links changed on a page since the last fetch.


### shot


- **`capturekit-pp-cli shot`** - Save a screenshot or PDF of one URL to a well-named file, reusing an identical recent capture instead of paying again.


### spend


- **`capturekit-pp-cli spend`** - See credits this CLI spent by endpoint, day or domain and whether the account balance lasts until renewal.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`capturekit-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`capturekit-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`capturekit-pp-cli learnings list`** - Inspect taught rows
- **`capturekit-pp-cli learnings forget <query>`** - Undo a teach
- **`capturekit-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`capturekit-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`capturekit-pp-cli teach-pattern`** - Install a query/resource template up front
- **`capturekit-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `CAPTUREKIT_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `capturekit-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
capturekit-pp-cli analyze --url https://capturekit.dev

# JSON for scripting and agents
capturekit-pp-cli analyze --url https://capturekit.dev --json
# Filter to specific fields
capturekit-pp-cli analyze --url https://capturekit.dev --json --select data,success

# Dry run — show the request without sending
capturekit-pp-cli analyze --url https://capturekit.dev --dry-run

# Agent mode — JSON + compact + no prompts in one flag
capturekit-pp-cli analyze --url https://capturekit.dev --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - `history`, `leads` and `--data-source local` on `shot`, `diff` and `page-diff` read the local SQLite store without an API call
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` change detected (`diff`/`page-diff --fail-on-change`), `7` rate limited, `10` config error.

## Health Check

```bash
capturekit-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `capturekit-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/capturekit-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\capturekit-pp-cli\config.toml` on Windows; `--home`, `CAPTUREKIT_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CAPTUREKIT_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CAPTUREKIT_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `CAPTUREKIT_API_KEY` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `capturekit-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `capturekit-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $CAPTUREKIT_API_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `capturekit-pp-cli history <host>` to see which URLs were fetched and stored

### API-specific
- **HTTP 401 with 'Rate limit exceeded'** — Slow down or lower --concurrency on batch and matrix; 401 also covers rate limiting on CaptureKit
- **HTTP 402 Payment required** — Out of credits: check capturekit-pp-cli usage and top up in the dashboard
- **HTTP 403 on stats** — The stats endpoint is enabled per account; contact CaptureKit support to activate it
- **Capture times out on a slow page** — Pass --is-async and then capturekit-pp-cli wait <job_id>, or raise --timeout
- **Screenshot shows a cookie banner or ads** — Add --remove-cookie-banners --remove-ads, or --remove-selectors '.banner,#popup'

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**capturekit-cli**](https://github.com/capturekitdev/capturekit-cli) — TypeScript
- [**capturekit-mcp**](https://github.com/capturekitdev/capturekit-mcp) — TypeScript
- [**capturekit-python**](https://github.com/capturekitdev/capturekit-python) — Python
- [**capturekit-node**](https://github.com/capturekitdev/capturekit-node) — TypeScript
- [**shot-scraper**](https://github.com/simonw/shot-scraper) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
