# Yir CLI

**One Yir key for image, video, audio and 3D generation: quote before you pay, cap every job, and get the files on disk in one command.**

Yir routes each job to a channel at that channel's public price and fails over to the next one when an attempt fails. This CLI covers every gateway endpoint, adds `shop` to rank candidate models by live quote, `run` to quote, cap, submit, wait and download in one step, and `ledger` to keep a local record of jobs the gateway does not list.

Learn more at [Yir](https://yir.ai).

Created by [@GargantuaX](https://github.com/GargantuaX) (GargantuaX).

## Install

The recommended path installs both the `yir-pp-cli` binary and the `pp-yir` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install yir
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install yir --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install yir --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install yir --agent claude-code
npx -y @mvanhorn/printing-press-library install yir --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/ai/yir/cmd/yir-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/yir-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install yir --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-yir --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-yir --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install yir --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/yir-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `YIR_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/ai/yir/cmd/yir-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "yir": {
      "command": "yir-pp-mcp",
      "env": {
        "YIR_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`yir-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `YIR_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `YIR_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export YIR_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
yir-pp-mcp --transport http
```

Set `YIR_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the install and config without a network call.
yir-pp-cli doctor --dry-run

# Confirm the key works and see the wallet balance.
yir-pp-cli balance --agent

# Free: price the same prompt on three models, cheapest first.
yir-pp-cli shop --type image --prompt "a red apple on a white table" --models prodia/flux-fast-schnell,alibaba/z-image-turbo,openai/gpt-image-2

# Generate with a cap of the quote plus 25% headroom and save the image.
yir-pp-cli run --type image --model prodia/flux-fast-schnell --prompt "a red apple on a white table" --out ./yir-output

# See what ran, what it cost and which channel served it.
yir-pp-cli ledger --since 1d

```

## Unique Features

### Spend control
- **`shop`** — Price one prompt across up to 20 candidate models in a single live batch quote, cheapest first, with the official reference price where the catalog has one.

  _Reach for this before picking a model: it answers which candidate is cheapest for this exact request right now without creating a job or spending anything._

  ```bash
  yir-pp-cli shop --type image --prompt "a red apple on a white table" --models prodia/flux-fast-schnell,alibaba/z-image-turbo,openai/gpt-image-2 --agent
  ```
- **`run`** — Quote, submit with a spending cap taken from the quote, wait for the job and save the result files, in one command.

  _Use this when an agent needs finished files on disk, not a job id: the charge is capped at the quote plus a 25% headroom that leaves room for fallback, or at your own --max-cost._

  ```bash
  yir-pp-cli run --type image --model prodia/flux-fast-schnell --prompt "a red apple on a white table" --out ./yir-output --agent
  ```

### Local state that compounds
- **`ledger`** — List the jobs this CLI created, waited on or downloaded, with model, status, serving channel, quoted amount and charged amount.

  _Use this to answer what was generated, what it cost and which channel served it, without keeping job ids by hand._

  ```bash
  yir-pp-cli ledger --since 7d --agent
  ```

## Recipes

### Cheapest model for one prompt

```bash
yir-pp-cli shop --type image --prompt "product shot of a ceramic mug" --models prodia/flux-fast-schnell,alibaba/z-image-turbo,openai/gpt-image-2 --agent
```

One free batch quote, ranked by expected amount.

### Generate and save

```bash
yir-pp-cli run --type image --model prodia/flux-fast-schnell --prompt "product shot of a ceramic mug" --param aspect_ratio=1:1 --out ./assets
```

Quote, cap at the quote plus 25% headroom, submit, wait, download.

### Only the result URLs of a job

```bash
yir-pp-cli job get job_123 --agent --select status,final_provider,result.files.url,billing.total_charged_by_yir
```

Narrow the large job snapshot to the fields an agent needs.

### Upload a local reference file

```bash
yir-pp-cli upload ./frame.png --agent
```

Upload a reference file and use the returned file_ id as the first frame of a video request.

### Video from the uploaded frame

```bash
yir-pp-cli run --type video --model bytedance/seedance-2.0 --input-json '{"type":"image","prompt":"slow push-in on the subject","references":[{"role":"first_frame","file_id":"FILE_ID"}]}' --param duration=5 --agent
```

Animate the uploaded frame: replace FILE_ID with the file_ id that upload printed.

### Last week's jobs and charges

```bash
yir-pp-cli ledger --since 7d --agent
```

Quoted versus charged amount per job from the local store.

## Usage

Run `yir-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `YIR_CONFIG_DIR`, `YIR_DATA_DIR`, `YIR_STATE_DIR`, or `YIR_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `YIR_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export YIR_HOME=/srv/yir
yir-pp-cli doctor
```

Under `YIR_HOME=/srv/yir`, the four dirs resolve to `/srv/yir/config`, `/srv/yir/data`, `/srv/yir/state`, and `/srv/yir/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:YIR_HOME = "C:\srv\yir"
yir-pp-cli doctor
```

Under `$env:YIR_HOME = "C:\srv\yir"`, the four dirs resolve to `C:\srv\yir\config`, `C:\srv\yir\data`, `C:\srv\yir\state`, and `C:\srv\yir\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "yir": {
      "command": "yir-pp-mcp",
      "env": {
        "YIR_HOME": "/srv/yir"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `YIR_DATA_DIR` overrides an explicit `--home` for that kind. Use `YIR_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `YIR_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `yir-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `yir-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `yir-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `YIR_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `YIR_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### 3d

Manage 3d

- **`yir-pp-cli 3d generate`** - Generates one 3D model as a glb file from text, one image or several views. Texture, PBR maps, face count and topology follow parameters within the model contract; the result file reports the measured face count.
- **`yir-pp-cli 3d quote`** - Estimates the price and checks available supply for a 3D request. Creates no job and charges nothing.

### audio

Manage audio

- **`yir-pp-cli audio generate`** - Generates one song, instrumental track, sound effect or text-to-speech narration as an audio file. POST /v1/music/generations is the legacy name of this endpoint. For text-to-speech models (operation generate_speech) input.prompt is the text to read aloud in parameters.voice. The model decides the length, reported on the result file as duration_ms; prompts do not guarantee a duration or tempo.
- **`yir-pp-cli audio quote`** - Estimates the price and checks available supply for a music, sound-effect or text-to-speech request. Text-to-speech is quoted per character of input.prompt. Creates no job and charges nothing.

### balance

Manage balance

- **`yir-pp-cli balance`** - Returns the API Key owner's wallet snapshot. Amounts are USD decimal strings; available and total balances may be negative after actual-cost settlement. This is not a quote or a spending authorization.

### files

Manage files

- **`yir-pp-cli files complete`** - Complete a file upload
- **`yir-pp-cli files content`** - Download file content
- **`yir-pp-cli files create`** - Create upload plans
- **`yir-pp-cli files get`** - Get a file

### images

Manage images

- **`yir-pp-cli images generate`** - Submit an image job
- **`yir-pp-cli images quote`** - Estimates the price and checks available supply for an image generation request. Creates no job and charges nothing.

### job

Manage job

- **`yir-pp-cli job cancel`** - Before any provider submission, the job becomes cancelled and nothing is charged. After a submission, Yir starts no further fallback attempts while the current attempt keeps running; every attempt the upstream billed is still charged. A job waiting to confirm an unknown attempt outcome becomes cancelled immediately; only attempts with a confirmed upstream charge are billed.
- **`yir-pp-cli job get`** - A job snapshot stays readable for 90 days from creation, the same window as request log retention. After that window the endpoint answers 404 exactly as it does for an unknown job id, and the response never discloses which of the two cases applies.
- **`yir-pp-cli job status`** - Returns a minimal status projection without loading attempts, billing ledgers, or result assets. Follows the same 90-day retention window as job snapshots. With wait, the request long-polls: a terminal job returns immediately; otherwise the response is held until the status or cancellation state changes or the wait elapses, then returns the current summary.

### models

Manage models

- **`yir-pp-cli models get`** - Without query parameters returns model detail with live prices and availability and is never cached. view=contract returns the public parameter contract without querying price or supply. It carries the same content version, ETag and Cache-Control as the model list and answers If-None-Match with 304. Use the canonical creator/model ID. Previous canonical IDs remain valid resource paths and are echoed in the response. Short aliases may be used in generation and quote requests.
- **`yir-pp-cli models list`** - Lists the public parameter contracts of supported models. By default returns model identities and localized labels. include=parameters expands operations, input constraints and parameter rules. The version identifies the complete contract and is the same for compact and expanded responses. Support does not imply current supply availability or an executable quote. No prices or channel details are returned.

Caching: the response carries ETag (the quoted catalog version) and Cache-Control: private, max-age=300. Send If-None-Match with the ETag you hold to receive 304 Not Modified while the catalog is unchanged. Refetch the catalog when a request fails with YIR_INVALID_REQUEST details naming a parameter or value your copy accepts.

### quotes

Manage quotes

- **`yir-pp-cli quotes`** - Quotes up to 20 image, video or audio requests against the same pricing snapshot. Each request is evaluated with the same rules as the corresponding single-request quote. An invalid request returns an error in its own result entry; pricing-data and infrastructure failures fail the entire call. This endpoint does not enumerate model specifications or infer equivalent quality across models.

### videos

Manage videos

- **`yir-pp-cli videos generate`** - Submit a video job
- **`yir-pp-cli videos quote`** - Estimates the price and checks available supply for a video generation request. Creates no job and charges nothing.


### job helpers

Wait, upload and download

- **`yir-pp-cli wait`** - Wait until a job succeeds, fails or is cancelled using the gateway's 30-second long-poll, then print the job. Exits 5 when the job failed, was cancelled or was still running when --max-wait ran out.
- **`yir-pp-cli upload`** - Upload a local image, video or audio file in one step (upload plan, signed part PUTs, complete, wait until ready) and print its `file_` id.
- **`yir-pp-cli download`** - Save a succeeded job's result files as `<job-id>-<n>.<ext>` plus a `<job-id>.json` sidecar before the signed URLs expire.

### ledger


- **`yir-pp-cli ledger`** - List the jobs this CLI created, waited on or downloaded, with model, status, serving channel, quoted amount and charged amount.


### run


- **`yir-pp-cli run`** - Quote, submit with a spending cap taken from the quote, wait for the job and save the result files, in one command.


### shop


- **`yir-pp-cli shop`** - Find the cheapest model for one prompt: rank up to 20 candidate models by price in a single live batch quote, with the official reference price where the catalog has one.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`yir-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`yir-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`yir-pp-cli learnings list`** - Inspect taught rows
- **`yir-pp-cli learnings forget <query>`** - Undo a teach
- **`yir-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`yir-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`yir-pp-cli teach-pattern`** - Install a query/resource template up front
- **`yir-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `YIR_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `yir-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
yir-pp-cli balance

# JSON for scripting and agents
yir-pp-cli balance --json
# Filter to specific fields
yir-pp-cli balance --json --select available_amount,currency,held_amount

# Dry run — show the request without sending
yir-pp-cli balance --dry-run

# Agent mode — JSON + compact + no prompts in one flag
yir-pp-cli balance --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries when a no-op success is acceptable
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Health Check

```bash
yir-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `yir-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/yir-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\yir-pp-cli\config.toml` on Windows; `--home`, `YIR_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `YIR_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `YIR_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `YIR_API_KEY` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `yir-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `yir-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $YIR_API_KEY`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `yir-pp-cli models list` to see valid model IDs; job IDs come from `run`, `images generate` and the other generate commands

### API-specific
- **HTTP 401 YIR_UNAUTHORIZED** — Export a gateway key that starts with yir_sk_: export YIR_API_KEY=... (create one at https://yir.ai/console/api-keys).
- **HTTP 402 YIR_INSUFFICIENT_BALANCE** — Check the wallet with yir-pp-cli balance and top up in the Yir Console.
- **HTTP 422 YIR_NO_EXECUTABLE_ROUTE** — No channel can run this model and parameter combination right now; run yir-pp-cli models get <creator> <model> and adjust the parameters or pick another model.
- **run refuses to submit because the quote has no amount** — The route has no complete price for this input (for example a URL reference video); pass --max-cost with the amount you accept.
- **Result URLs return 403 or 404** — Signed result URLs are short-lived; run yir-pp-cli download <job-id> to fetch fresh URLs and save the files.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**Yir Go and TypeScript SDK**](https://github.com/yir-ai/sdk) — Go
- [**Yir agent skill**](https://github.com/yir-ai/skills) — JavaScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
