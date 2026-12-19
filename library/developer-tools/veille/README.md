# Veille CLI

**Email, domain, phone, IP, VAT and IBAN checks from the terminal, plus sign-up verdicts, list cleaning, supplier KYB and drift re-checks that reuse recent answers instead of paying twice.**

Every Veille endpoint as a typed command, from email and SMTP qualification to IP reputation, VIES VAT and IBAN validation, and ECB rates. On top: signup fuses email, IP and phone into one allow/review/block verdict, clean and kyb process whole files with a credit cap, recheck reports what changed since the last check, and preflight, spend and asn keep credits and abuse networks in view.

## Install

The recommended path installs both the `veille-pp-cli` binary and the `pp-veille` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install veille
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install veille --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install veille --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install veille --agent claude-code
npx -y @mvanhorn/printing-press-library install veille --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/veille/cmd/veille-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/veille-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install veille --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-veille --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-veille --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install veille --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/veille-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `VEILLE_API_KEY` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/veille/cmd/veille-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "veille": {
      "command": "veille-pp-mcp",
      "env": {
        "VEILLE_API_KEY": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`veille-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `VEILLE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `VEILLE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export VEILLE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
veille-pp-mcp --transport http
```

Set `VEILLE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check config, key and API reachability (no credits)
veille-pp-cli doctor

# Free call: confirms the key works and shows the remaining credits
veille-pp-cli usage --select remaining,subscription,renewal_date

# One verdict for a sign-up; repeat runs reuse stored answers
veille-pp-cli signup --email jane.doe@example.com --ip 8.8.8.8

# Price a list before cleaning it
veille-pp-cli preflight emailq leads.csv --column email

# Split the list into verdict files
veille-pp-cli clean leads.csv --column email --out-dir clean

```

## Unique Features

### Decisions, not documents
- **`signup`** — One allow, review or block verdict for a sign-up from its email, IP and optional phone, with the reasons that drove it.

  _Reach for it when an agent must decide whether a new account looks real without reasoning over three JSON documents._

  ```bash
  veille-pp-cli signup --email jane.doe@example.com --ip 8.8.8.8 --agent
  ```

### Lists at scale
- **`clean`** — Split an email list into valid, risky, invalid, disposable and unknown files, de-duplicated by normalized email, with a credit cap.

  _The default way to clean a mailing list before a campaign without paying twice for the same address._

  ```bash
  veille-pp-cli clean leads.csv --column email --out-dir clean --max-credits 500
  ```
- **`kyb`** — Check the VAT number and IBAN of every supplier in a file and flag country mismatches, non-SEPA IBANs and names that differ from the VIES record.

  _Use it for supplier onboarding or before an invoice run instead of checking VIES and IBAN sites one by one._

  ```bash
  veille-pp-cli kyb vendors.csv --vat-column vat --iban-column iban --name-column supplier --json
  ```

### Change over time
- **`recheck`** — Re-verify stored values of one kind and report what changed: a VAT number that went invalid, a renamed company, a domain that turned disposable, a risk score that jumped.

  _Answers 'which of my suppliers or customers changed since last month' in one call._

  ```bash
  veille-pp-cli recheck --kind vat --older-than 30d --dry-run
  ```
- **`asn`** — Roll up checked IPs by network (ASN) with VPN, proxy, Tor, datacenter and abuser counts and threat scores, or print a blocklist.

  _Turns a week of IP checks into the networks worth rate-limiting, without a spreadsheet._

  ```bash
  veille-pp-cli asn --since 7d --json
  ```

### Credits under control
- **`spend`** — Credits spent by this CLI per endpoint or day, credits saved by reuse, and the date the balance runs out at the current pace.

  _Tells an agent whether the account can afford more checks this cycle._

  ```bash
  veille-pp-cli spend --since 30d --by endpoint --json
  ```
- **`preflight`** — Price a planned list after de-duplication and reuse of stored answers, then check it against remaining credits, key quotas and, when the plan includes stats, engine health, before spending anything.

  _Run it before clean, kyb or batch on a large file to see whether the run fits the balance and the key's quotas._

  ```bash
  veille-pp-cli preflight emailq leads.csv --column email --json
  ```

## Recipes

### Decide on a suspicious sign-up

```bash
veille-pp-cli signup --email jane.doe@example.com --ip 8.8.8.8 --phone +33612345678 --json
```

One verdict with reasons from three checks; stored answers younger than a day are reused.

### Narrow an email check to what matters

```bash
veille-pp-cli intelligence email --query jane.doe@example.com --agent --select risk_score,disposable,role_account,dns.mx
```

The email answer carries DNS records and many flags; --select keeps the context small.

### Clean a lead list before a campaign

```bash
veille-pp-cli clean leads.csv --column email --out-dir clean --max-credits 500
```

Writes one CSV per verdict that has rows; refuses to start if the estimate is above 500 credits and stops before spend passes it.

### Supplier check before an invoice run

```bash
veille-pp-cli kyb vendors.csv --vat-column vat --iban-column iban --name-column supplier --csv
```

One row per supplier with VIES company, bank, BIC and mismatch flags.

### What changed since last month

```bash
veille-pp-cli recheck --kind vat --older-than 30d --dry-run
```

Lists the stored VAT checks due for a re-check and what it would cost; drop --dry-run to run it.

## Usage

Run `veille-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `VEILLE_CONFIG_DIR`, `VEILLE_DATA_DIR`, `VEILLE_STATE_DIR`, or `VEILLE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `VEILLE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export VEILLE_HOME=/srv/veille
veille-pp-cli doctor
```

Under `VEILLE_HOME=/srv/veille`, the four dirs resolve to `/srv/veille/config`, `/srv/veille/data`, `/srv/veille/state`, and `/srv/veille/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:VEILLE_HOME = "C:\srv\veille"
veille-pp-cli doctor
```

Under `$env:VEILLE_HOME = "C:\srv\veille"`, the four dirs resolve to `C:\srv\veille\config`, `C:\srv\veille\data`, `C:\srv\veille\state`, and `C:\srv\veille\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "veille": {
      "command": "veille-pp-mcp",
      "env": {
        "VEILLE_HOME": "/srv/veille"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `VEILLE_DATA_DIR` overrides an explicit `--home` for that kind. Use `VEILLE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `VEILLE_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `veille-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `veille-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `veille-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `VEILLE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), and nothing new is written to the store. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `VEILLE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### intelligence

Email, phone, IP and domain checks. Add `--is-async` to get a job id back instead of waiting, then `wait <job-id>` or `veille-jobs <job-id>`.

- **`veille-pp-cli intelligence domain`** - Check any domain. Detects disposable email providers, public webmail, relay services, and education domains. Returns DNS health with MX provider detection, domain history, and optional SSL/TLS certificate transparency.

**Credit cost:** 2 credits per call
- **`veille-pp-cli intelligence email`** - Validate any email address in a single call. Detects disposable and temporary inboxes, identifies role accounts, public webmail, relay services, and returns a 0-100 risk score. For deep deliverability verification (SMTP check, catch-all detection), use the Email Qualification endpoint.

**Credit cost:** 3 credits per call
- **`veille-pp-cli intelligence emailq`** - Deep email deliverability verification. Performs full Email Validation plus SMTP inbox check, catch-all detection, and returns a qualification verdict (valid, invalid, risky, disposable, unknown).

**Credit cost:** 5 credits per call
- **`veille-pp-cli intelligence ip`** - Assess the reputation of any IP address. Detects VPNs, proxies, Tor exit nodes, datacenter hosting, abusive traffic, and bots. Returns geolocation, network owner, and a 0-100 threat score.

**Credit cost:** 2 credits per call
- **`veille-pp-cli intelligence phone`** - Validate any phone number in E.164 format. Detects disposable and virtual numbers, identifies carrier and line type (mobile/fixed/VoIP), returns country and timezone, and computes a 0-100 risk score.

**Status:** Experimental

**Credit cost:** 1 credit per call

### stats

Engine health (free, plan feature).

- **`veille-pp-cli stats`** - Infrastructure health for an engine or endpoint over the last hour. Not scoped to your account or tenant. Enabled per account: HTTP 403 means contact support to activate it.

### usage

Balance, quotas and rate limit (free).

- **`veille-pp-cli usage`** - Retrieve real-time usage statistics and credit balance for your Veille account.

### vat

VIES VAT numbers, IBANs and ECB exchange rates. `vat check` is an alias of `vat vat`.

- **`veille-pp-cli vat iban`** - Validate any IBAN and retrieve associated bank details. Returns the BIC/SWIFT code, bank name, country, BBAN structural breakdown, and SEPA zone membership.

**Credit cost:** 1 credit per call
- **`veille-pp-cli vat rates`** - Get current ECB exchange rates for any supported base currency. Optionally filter to specific target currencies. Updated daily from the European Central Bank.

**Credit cost:** 1 credit per call
- **`veille-pp-cli vat vat`** - Validate a European VAT number against the VIES database. Returns company name, registered address, and validity status for any EU member state.

**Credit cost:** 1 credit per call

### veille-jobs

Async job status (free).

- **`veille-pp-cli veille-jobs <id>`** - Poll the status, progress (0–100) and result of a job started with `is_async=true`. Polling is free. Poll until `status` is terminal: `CompletedJob`, `Error`, `NotFound` or `BadRequest`.


### asn


- **`veille-pp-cli asn`** - Roll up checked IPs by network (ASN) with VPN, proxy, Tor, datacenter and abuser counts and threat scores, or print a blocklist.


### clean


- **`veille-pp-cli clean`** - Split an email list into valid, risky, invalid, disposable and unknown files, de-duplicated by normalized email, with a credit cap.


### kyb


- **`veille-pp-cli kyb`** - Check the VAT number and IBAN of every supplier in a file and flag country mismatches, non-SEPA IBANs and names that differ from the VIES record.


### preflight


- **`veille-pp-cli preflight`** - Price a planned list after de-duplication and reuse of stored answers, then check it against remaining credits, key quotas and, when the plan includes stats, engine health, before spending anything.


### recheck


- **`veille-pp-cli recheck`** - Re-verify stored values of one kind and report what changed: a VAT number that went invalid, a renamed company, a domain that turned disposable, a risk score that jumped.


### signup


- **`veille-pp-cli signup`** - One allow, review or block verdict for a sign-up from its email, IP and optional phone, with the reasons that drove it.


### spend


- **`veille-pp-cli spend`** - Credits spent by this CLI per endpoint or day, credits saved by reuse, and the date the balance runs out at the current pace.


### batch


- **`veille-pp-cli batch <kind> [value...]`** - Run one check kind (email, emailq, phone, ip, domain, vat, iban) over values, files or stdin with de-duplication, reuse of stored answers, a credit cap and resumable `--out results.jsonl`.


### wait


- **`veille-pp-cli wait <job-id>`** - Poll a job started with `--is-async` until it finishes (free) and print its result; `--wait-timeout` bounds the wait.


### request


- **`veille-pp-cli request <path>`** - Call any `/v1/` path with `--param name=value`, `--params` JSON or `--params-file`, for endpoints newer than this CLI.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`veille-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`veille-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`veille-pp-cli learnings list`** - Inspect taught rows
- **`veille-pp-cli learnings forget <query>`** - Undo a teach
- **`veille-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`veille-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`veille-pp-cli teach-pattern`** - Install a query/resource template up front
- **`veille-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `VEILLE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `veille-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
veille-pp-cli intelligence domain --query tempmail.org

# JSON for scripting and agents
veille-pp-cli intelligence domain --query tempmail.org --json
# Filter to specific fields
veille-pp-cli intelligence domain --query tempmail.org --json --select disposable,dns,domain

# Dry run — show the request without sending
veille-pp-cli intelligence domain --query tempmail.org --dry-run

# Agent mode — JSON + compact + no prompts in one flag
veille-pp-cli intelligence domain --query tempmail.org --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr; hand-written commands (signup, clean, kyb, batch...) print their report as bare JSON with `--json` and inside the envelope with `--agent`
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - `spend`, `asn`, `recheck --dry-run` and the reuse estimate in `preflight` read the local SQLite history without calling the API
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Health Check

```bash
veille-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `veille-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/veille-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\veille-pp-cli\config.toml` on Windows; `--home`, `VEILLE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `VEILLE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `VEILLE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `VEILLE_API_KEY` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `veille-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `veille-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $VEILLE_API_KEY`
**Not found errors (exit code 3)**
- For `veille-jobs` and `wait`, check the job id returned by a call made with `--is-async`

### API-specific
- **HTTP 401 with 'Rate limit exceeded'** — Slow down or lower --concurrency on batch, clean and kyb; Veille also uses 401 for rate limiting
- **HTTP 402 Payment required** — Out of credits: check veille-pp-cli usage and top up in the dashboard
- **HTTP 403 on stats** — The stats endpoint is enabled per account; contact Veille support to activate it
- **Phone check answers 400** — Pass the number in E.164 format with a leading +, for example +33612345678
- **HTTP 403 with error code 1010 from a script** — Cloudflare blocks generic HTTP clients; use this CLI, which sends its own User-Agent

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**veille-cli**](https://github.com/veilleio/veille-cli) — TypeScript
- [**veille-mcp**](https://github.com/veilleio/veille-mcp) — TypeScript
- [**veille-python**](https://github.com/veilleio/veille-python) — Python
- [**veille-node**](https://github.com/veilleio/veille-node) — TypeScript

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
