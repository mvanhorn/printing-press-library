# LanguageTool CLI

**Lint prose like code: grammar, style and spelling checks for text, files and git diffs, keyless on the free tier or any self-hosted LanguageTool server.**

Check strings, stdin or Markdown files with editor-style file:line:col output and CI exit codes. Requests are chunked and paced to stay inside the free tier, matches can be filtered by rule, category or issue type, and local history powers baseline gating, recurring-rule stats and CI report export.

## Install

The recommended path installs both the `languagetool-pp-cli` binary and the `pp-languagetool` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install languagetool
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install languagetool --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install languagetool --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install languagetool --agent claude-code
npx -y @mvanhorn/printing-press-library install languagetool --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/productivity/languagetool/cmd/languagetool-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/languagetool-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install languagetool --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-languagetool --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-languagetool --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install languagetool --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/languagetool-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/productivity/languagetool/cmd/languagetool-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "languagetool": {
      "command": "languagetool-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`languagetool-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `LANGUAGETOOL_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `LANGUAGETOOL_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export LANGUAGETOOL_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
languagetool-pp-mcp --transport http
```

Set `LANGUAGETOOL_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No API key needed. The CLI talks to the free public API at https://api.languagetool.org/v2 by default (20 requests/minute, 75KB/minute, 20KB/request). Set LANGUAGETOOL_BASE_URL (for example http://localhost:8081/v2) to use your own LanguageTool server with no limits. Premium username/apiKey features are not supported.

## Quick Start

```bash
# confirm the CLI is installed and see which server it will use
languagetool-pp-cli doctor --dry-run

# find the right language code, e.g. en-US vs en-GB
languagetool-pp-cli languages

# check a sentence
languagetool-pp-cli check --text "This are a test." --language en-US

# lint a Markdown file without flagging code blocks
languagetool-pp-cli check README.md --markdown

# see which kinds of issues recur
languagetool-pp-cli stats --by category

```

## Unique Features

### Local state that compounds
- **`words add`** — Keep a project word list so product names and jargon stop showing up as spelling errors, without a premium account.

  _Reach for this when the same brand or technical terms keep coming back as TYPOS on every check._

  ```bash
  languagetool-pp-cli words add Kubernetes gRPC
  ```
- **`stats`** — See which rules, categories, issue types or files produce the most matches across every stored check run.

  _Use it to decide which rules to disable or which mistakes a writer repeats._

  ```bash
  languagetool-pp-cli stats --by rule --agent
  ```

### CI-native prose linting
- **`baseline diff`** — Compare current matches to a saved baseline snapshot and fail CI only on matches that are new.

  _Pick this when turning on prose linting for an existing repo without fixing every old issue first._

  ```bash
  languagetool-pp-cli baseline diff README.md
  ```
- **`report`** — Render the last check run as GitHub annotations, SARIF, JUnit or checkstyle.

  _Use after check to get matches shown on the PR diff or in code scanning._

  ```bash
  languagetool-pp-cli report --format github
  ```
- **`changed`** — Check only the lines a git diff touched, so PR checks stay fast and on-topic.

  _Use on pull requests so contributors only see issues in what they wrote._

  ```bash
  languagetool-pp-cli changed --base origin/main
  ```

### Free-tier aware
- **`budget`** — Know how many requests and minutes a batch of files will take under the free-tier limits before sending anything.

  _Run it before large batches to decide between the public API and a self-hosted server._

  ```bash
  languagetool-pp-cli budget README.md
  ```

## Recipes

### Check agent output and keep only the fields needed to apply fixes

```bash
languagetool-pp-cli check --text "Their going to the store tomorow." --language en-US --agent --select matches.rule.id,matches.message,matches.replacements
```

Narrow the verbose match payload to the fields an agent needs to apply fixes.

### Fix a draft

```bash
languagetool-pp-cli fix --text "I has a eror here." --language en-US
```

Apply the top suggestion for each match and print the corrected text (or {original, corrected, edits[]} with --json or --agent).

### PR-only prose lint with GitHub annotations

```bash
languagetool-pp-cli changed --base origin/main
```

Check only touched lines, then run report --format github to annotate the PR.

### Plan a big batch

```bash
languagetool-pp-cli budget README.md CHANGELOG.md
```

See request count and minimum minutes under free-tier limits before sending anything.

## Usage

Run `languagetool-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `LANGUAGETOOL_CONFIG_DIR`, `LANGUAGETOOL_DATA_DIR`, `LANGUAGETOOL_STATE_DIR`, or `LANGUAGETOOL_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `LANGUAGETOOL_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export LANGUAGETOOL_HOME=/srv/languagetool
languagetool-pp-cli doctor
```

Under `LANGUAGETOOL_HOME=/srv/languagetool`, the four dirs resolve to `/srv/languagetool/config`, `/srv/languagetool/data`, `/srv/languagetool/state`, and `/srv/languagetool/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:LANGUAGETOOL_HOME = "C:\srv\languagetool"
languagetool-pp-cli doctor
```

Under `$env:LANGUAGETOOL_HOME = "C:\srv\languagetool"`, the four dirs resolve to `C:\srv\languagetool\config`, `C:\srv\languagetool\data`, `C:\srv\languagetool\state`, and `C:\srv\languagetool\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "languagetool": {
      "command": "languagetool-pp-mcp",
      "env": {
        "LANGUAGETOOL_HOME": "/srv/languagetool"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `LANGUAGETOOL_DATA_DIR` overrides an explicit `--home` for that kind. Use `LANGUAGETOOL_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `LANGUAGETOOL_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `languagetool-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. Check history keeps each match's flagged text, rule, message and position, not the surrounding sentence or the full document. `languagetool-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `languagetool-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `LANGUAGETOOL_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. LanguageTool commands follow the same rule: `check`, `fix` and `changed` keep no history and skip the accepted-word list, and `baseline save`, `baseline diff`, `words add` and `words remove` refuse to run (exit 2). Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Upgrades:** the store's schema stamp is one-way. Once a newer binary opens `data.db`, older binaries refuse it; upgrade every copy together or `local-data purge --only store` to start fresh.
- **Choose the read source without flags:** `LANGUAGETOOL_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

All commands are read-only against LanguageTool. Local state (check history, the accepted-word list, baselines) lives in the CLI's SQLite store.

### Checking

- **`languagetool-pp-cli check [file...]`** - Grammar-, style- and spell-check `--text`, files, or stdin. Output is `file:line:col: [RULE] message (suggest: ...)` for humans and `{files, matches[], total}` as JSON (wrapped in `results` under `--agent`). Markdown files are parsed as CommonMark (goldmark), so fenced and indented code, inline code, HTML blocks and tags, URLs and markup are skipped automatically, including inside list items and blockquotes. Filters: `--rule`, `--category`, `--issue-type`; server options: `--language`, `--level picky`, `--mother-tongue`, `--enabled-rules`, `--disabled-rules`, `--enabled-categories`, `--disabled-categories`, `--enabled-only`, `--data`. `--fail-on-match` exits 1 for CI.
- **`languagetool-pp-cli fix [file]`** - Apply the top suggestion of each match and print the corrected text (files are never modified).
- **`languagetool-pp-cli languages`** - List supported languages (`name`, `code`, `longCode`).

### Word list

- **`languagetool-pp-cli words add <word> [word...]`** - Accept words so their spelling matches are suppressed.
- **`languagetool-pp-cli words list`** - Show accepted words.
- **`languagetool-pp-cli words remove <word> [word...]`** - Remove accepted words.

### CI

- **`languagetool-pp-cli baseline save <file> [file...]`** - Save current matches as the accepted baseline.
- **`languagetool-pp-cli baseline diff <file> [file...]`** - Report only matches that are new since the baseline (`--fail-on-new` exits 1).
- **`languagetool-pp-cli changed`** - Check only lines touched by `git diff` (`--base`, `--staged`, `--fail-on-match`).
- **`languagetool-pp-cli report`** - Render a stored run as `github`, `sarif`, `junit`, `checkstyle` or `lint`.

### Planning and history

- **`languagetool-pp-cli budget <file> [file...]`** - Requests and minimum minutes a batch needs under the free-tier limits (no request sent).
- **`languagetool-pp-cli stats`** - Group stored matches by `rule`, `category`, `issue-type` or `file`.

## Self-hosted LanguageTool

The public API allows 20 requests/minute, 75KB/minute and 20KB per request, and asks heavy automated users to run their own server. Point the CLI at one with:

```bash
export LANGUAGETOOL_BASE_URL=http://localhost:8081/v2
languagetool-pp-cli check docs/*.md --rate 0
```

Against a self-hosted server pacing is off by default; against `api.languagetool.org` requests are paced to 20 per minute and at most 75KB of request body in any 60-second window. `--timeout` limits each HTTP request, not the whole run, so pacing waits never cancel a large batch; expect about a minute per 75KB of input. The MCP server shares one pacing budget across all `check_create` calls.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
languagetool-pp-cli languages

# JSON for scripting and agents
languagetool-pp-cli languages --json
# Filter to specific fields
languagetool-pp-cli languages --json --select code,longCode,name

# Dry run — show the request without sending
languagetool-pp-cli languages --dry-run

# Agent mode — JSON + compact + no prompts in one flag
languagetool-pp-cli languages --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - `check` and `fix` read text from stdin
- **Offline-friendly** - stats, report and words read local history offline; check, fix, changed and baseline always call the server
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `1` matches found with `--fail-on-match`/`--fail-on-new`, `2` usage error, `3` stored run not found, `5` API error, `7` rate limited after retries (HTTP 429), `10` config error or local history database error.

## Health Check

```bash
languagetool-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `languagetool-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/languagetool-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\languagetool-pp-cli\config.toml` on Windows; `--home`, `LANGUAGETOOL_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `LANGUAGETOOL_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `LANGUAGETOOL_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**HTTP 500 "Checking took longer than 20.0 seconds" (exit code 5)**
- The public server caps each check at 20 seconds and slows down under load. Send smaller requests with `--max-request-bytes 8000`, or pass `--language en-US` instead of `auto` to skip language detection.

**Not found errors (exit code 3)**
- `report --run <id>` names a run that is not stored; use `report --run last`

### API-specific
- **HTTP 429 or 'too many requests' from api.languagetool.org** — Run languagetool-pp-cli budget <files> first, lower --rate, or set LANGUAGETOOL_BASE_URL to a self-hosted server
- **Brand names flagged as spelling mistakes on every run** — languagetool-pp-cli words add <word>
- **Code blocks in Markdown reported as errors** — .md files use Markdown mode automatically; add --markdown for stdin or other extensions

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**language_tool_python**](https://github.com/jxmorris12/language_tool_python) — Python (535 stars)
- [**gramma**](https://github.com/caderek/gramma) — JavaScript (279 stars)
- [**languagetool-rust (ltrs)**](https://github.com/jeertmans/languagetool-rust) — Rust (207 stars)
- [**pyLanguagetool**](https://github.com/Findus23/pyLanguagetool) — Python (147 stars)
- [**twilio-labs/languagetool-cli**](https://github.com/twilio-labs/languagetool-cli) — TypeScript (10 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
