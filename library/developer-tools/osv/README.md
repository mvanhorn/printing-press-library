# OSV CLI

**Audit lockfiles against OSV.dev from the terminal: minimum safe versions, severity gates, and lockfile diffs without running any project tooling.**

Look up any GHSA, CVE, PYSEC, GO or RUSTSEC advisory, query a package version, or batch-check a whole lockfile. fixes, gate, diff, exposed and bump-check turn raw OSV results into upgrade targets and CI exit codes.

Learn more at [OSV](https://osv.dev).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `osv-pp-cli` binary and the `pp-osv` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install osv
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install osv --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install osv --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install osv --agent claude-code
npx -y @mvanhorn/printing-press-library install osv --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/osv/cmd/osv-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/osv-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install osv --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-osv --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-osv --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install osv --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/osv-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/osv/cmd/osv-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "osv": {
      "command": "osv-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`osv-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `OSV_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `OSV_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export OSV_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
osv-pp-mcp --transport http
```

Set `OSV_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the CLI is installed; no key is needed
osv-pp-cli doctor --dry-run

# Look up one advisory by ID
osv-pp-cli vulns GHSA-jfh8-c2jp-5v3q

# Check one package version
osv-pp-cli query --package-name lodash --package-ecosystem npm --version 4.17.15

# Batch-check every dependency in a lockfile
osv-pp-cli scan pkg:npm/lodash@4.17.15,pkg:pypi/django@3.2.0

# Get the minimum safe version for each vulnerable dependency
osv-pp-cli fixes package-lock.json

```

## Unique Features

### Lockfile audits
- **`fixes`** — Get the minimum safe upgrade version for every vulnerable dependency in your lockfiles.

  _Reach for this when asked what to upgrade to, not just what is vulnerable._

  ```bash
  osv-pp-cli fixes package-lock.json --agent
  ```
- **`gate`** — Fail a build only when a dependency has a vulnerability at or above a severity threshold, with expiring ignores.

  _Use in CI or before a release to get a pass/fail answer with an exit code._

  ```bash
  osv-pp-cli gate go.sum --fail-on high
  ```
- **`diff`** — See which vulnerabilities a lockfile change introduces, resolves, or leaves in place.

  _Use when reviewing a dependency-bump PR._

  ```bash
  osv-pp-cli diff old/package-lock.json package-lock.json --agent
  ```

### Advisory triage
- **`exposed`** — Answer whether a CVE or GHSA affects any of your lockfiles, matching through aliases.

  _Use when a new advisory lands and you need to know if you are affected._

  ```bash
  osv-pp-cli exposed CVE-2021-23337 package-lock.json --agent
  ```
- **`bump-check`** — Compare two versions of one package and see which advisories the upgrade fixes and which remain.

  _Use before proposing a specific version bump._

  ```bash
  osv-pp-cli bump-check npm lodash --from 4.17.15 --to 4.17.20
  ```

## Recipes

### Upgrade targets for a Node project

```bash
osv-pp-cli fixes package-lock.json --agent
```

Lists each vulnerable package with its current and minimum safe version.

### CI gate on high severity

```bash
osv-pp-cli gate Cargo.lock --fail-on high
```

Exits non-zero only when a high or critical advisory affects a dependency.

### Narrow a large advisory

```bash
osv-pp-cli vulns GHSA-jfh8-c2jp-5v3q --agent --select id,summary,aliases
```

Advisory records are large; select only the fields you need.

### Am I affected by this CVE

```bash
osv-pp-cli exposed CVE-2021-23337 package-lock.json
```

Matches through GHSA and other aliases.

## Usage

Run `osv-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `OSV_CONFIG_DIR`, `OSV_DATA_DIR`, `OSV_STATE_DIR`, or `OSV_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `OSV_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export OSV_HOME=/srv/osv
osv-pp-cli doctor
```

Under `OSV_HOME=/srv/osv`, the four dirs resolve to `/srv/osv/config`, `/srv/osv/data`, `/srv/osv/state`, and `/srv/osv/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:OSV_HOME = "C:\srv\osv"
osv-pp-cli doctor
```

Under `$env:OSV_HOME = "C:\srv\osv"`, the four dirs resolve to `C:\srv\osv\config`, `C:\srv\osv\data`, `C:\srv\osv\state`, and `C:\srv\osv\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "osv": {
      "command": "osv-pp-mcp",
      "env": {
        "OSV_HOME": "/srv/osv"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `OSV_DATA_DIR` overrides an explicit `--home` for that kind. Use `OSV_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `OSV_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `osv-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `osv-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `osv-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `OSV_NO_LOCAL_DATA=1`. Reads go to the API, the response cache is off (`--no-cache`), and nothing new is written to the store. Set it in an MCP host's `env` block and every command the server runs inherits it.

## Commands

### query

Look up advisories for one package version, purl, or commit.

- **`osv-pp-cli query`** - Query vulnerabilities for a particular project at a given commit or
version.

### querybatch

Look up advisories for up to 1000 package versions in one request (JSON array via --queries).

- **`osv-pp-cli querybatch`** - Query vulnerabilities (batched) for given package versions and commits.
This currently allows a maximum of 1000 package versions to be included in
a single query.

### v1experimental

OSV experimental lookups (read-only).

- **`osv-pp-cli v1experimental osv-determine-version`** - Determine the version of the provided hash values.
- **`osv-pp-cli v1experimental osv-query-ubuntu-package-mapping`** - Map Ubuntu binary package names to their corresponding source package names.

### vulns

Fetch one advisory by OSV, GHSA, CVE, PYSEC, GO or RUSTSEC ID.

- **`osv-pp-cli vulns <id>`** - Return a `Vulnerability` object for a given OSV ID.


### scan

- **`osv-pp-cli scan <lockfile|pkg:...>...`** - Check every dependency in package-lock.json, go.sum, requirements*.txt, Cargo.lock or a pkg: URL list against OSV, with severity and fixed versions.

### bump-check

- **`osv-pp-cli bump-check`** - Compare two versions of one package and see which advisories the upgrade fixes and which remain.


### diff

- **`osv-pp-cli diff`** - See which vulnerabilities a lockfile change introduces, resolves, or leaves in place.


### exposed

- **`osv-pp-cli exposed`** - Answer whether a CVE or GHSA affects any of your lockfiles, matching through aliases.


### fixes

- **`osv-pp-cli fixes`** - Get the minimum safe upgrade version for every vulnerable dependency in your lockfiles.


### gate

- **`osv-pp-cli gate`** - Fail a build only when a dependency has a vulnerability at or above a severity threshold, with expiring ignores.

### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`osv-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`osv-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`osv-pp-cli learnings list`** - Inspect taught rows
- **`osv-pp-cli learnings forget <query>`** - Undo a teach
- **`osv-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`osv-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`osv-pp-cli teach-pattern`** - Install a query/resource template up front
- **`osv-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `OSV_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `osv-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
osv-pp-cli query --package-name lodash --package-ecosystem npm --version 4.17.15

# JSON for scripting and agents
osv-pp-cli query --package-name lodash --package-ecosystem npm --version 4.17.15 --json
# Filter to specific fields
osv-pp-cli vulns GHSA-jfh8-c2jp-5v3q --json --select id,summary,aliases

# Dry run — show the request without sending
osv-pp-cli query --package-name lodash --package-ecosystem npm --version 4.17.15 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
osv-pp-cli query --package-name lodash --package-ecosystem npm --version 4.17.15 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `1` `gate` found advisories at or above `--fail-on`, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
osv-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `osv-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/osv-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\osv-pp-cli\config.toml` on Windows; `--home`, `OSV_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `OSV_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `OSV_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the advisory ID is correct, e.g. `osv-pp-cli vulns GHSA-jfh8-c2jp-5v3q`

### API-specific
- **A package shows no vulnerabilities but you expected some** — Check the ecosystem name matches OSV exactly (npm, PyPI, Go, crates.io); names are case-sensitive
- **scan skips lines in requirements.txt** — Only pinned name==version lines are checked; pin versions or use a lockfile

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**osv-scanner**](https://github.com/google/osv-scanner) — Go
- [**osv-mcp**](https://github.com/StacklokLabs/osv-mcp) — Go

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
