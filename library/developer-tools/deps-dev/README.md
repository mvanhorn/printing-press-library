# deps.dev CLI

**Open source package due diligence from the terminal: transitive advisory audits, license rollups, keyless OpenSSF Scorecards and nearest clean versions for npm, PyPI, Go, Maven, Cargo and NuGet packages (transitive graph commands cover npm, PyPI, Maven and Cargo).**

Every deps.dev v3 endpoint with correct name escaping, plus commands that join them: audit walks the resolved dependency graph for advisories, vet gives a one-row verdict per package, and upgrade finds the nearest version without known advisories. No API key needed.

## Install

The recommended path installs both the `deps-dev-pp-cli` binary and the `pp-deps-dev` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install deps-dev
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install deps-dev --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install deps-dev --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install deps-dev --agent claude-code
npx -y @mvanhorn/printing-press-library install deps-dev --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/cmd/deps-dev-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/deps-dev-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install deps-dev --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-deps-dev --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-deps-dev --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install deps-dev --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/deps-dev-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/deps-dev/cmd/deps-dev-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "deps-dev": {
      "command": "deps-dev-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`deps-dev-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `DEPS_DEV_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `DEPS_DEV_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export DEPS_DEV_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
deps-dev-pp-mcp --transport http
```

Set `DEPS_DEV_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

deps.dev is keyless. No account, token or configuration is required.

## Quick Start

```bash
# Confirm the CLI is installed; no key needed
deps-dev-pp-cli doctor --dry-run

# One-row verdict on a package
deps-dev-pp-cli vet npm express

# Advisories anywhere in the resolved dependency graph
deps-dev-pp-cli audit npm express 4.18.2

# OpenSSF Scorecard checks, worst first
deps-dev-pp-cli scorecard github.com/expressjs/express

# Nearest version without known advisories
deps-dev-pp-cli upgrade maven org.apache.logging.log4j:log4j-core 2.14.1

```

## Unique Features

### Supply-chain due diligence
- **`audit`** — List every node in a package's resolved dependency graph that carries a security advisory, with path, aliases and CVSS.

  _Answer 'does adding this package pull in known vulnerabilities?' in one call before installing anything._

  ```bash
  deps-dev-pp-cli audit npm express 4.18.2 --agent
  ```
- **`scorecard`** — Show a project's OpenSSF Scorecard worst-first, from a repo id or a package name.

  _Use it to check repo hygiene of a dependency without a GITHUB_TOKEN._

  ```bash
  deps-dev-pp-cli scorecard npm express --agent
  ```
- **`vet`** — One row per package: default version, deprecation, days since release, licenses, direct advisories, provenance, stars and scorecard.

  _A one-row go/no-go summary before adding a dependency._

  ```bash
  deps-dev-pp-cli vet npm left-pad lodash --agent
  ```
- **`licenses`** — Group every dependency in the resolved graph by license, flag copyleft and unknown licenses, and fail on a deny list.

  _License compliance for the full tree, not just the top package._

  ```bash
  deps-dev-pp-cli licenses npm express 4.18.2 --deny AGPL-3.0
  ```

### Upgrade planning
- **`compare`** — See dependencies added, removed and bumped between two versions, plus advisories introduced or fixed.

  _Review what a version bump really changes in the tree._

  ```bash
  deps-dev-pp-cli compare npm express 4.17.1 4.18.2
  ```
- **`upgrade`** — Find the nearest newer version with no known advisories, in the same major and overall.

  _Turns a CVE alert into a concrete version to bump to._

  ```bash
  deps-dev-pp-cli upgrade maven org.apache.logging.log4j:log4j-core 2.14.1
  ```

### Incident response
- **`identify`** — Hash a local file and find which package versions ship it, with licenses and advisories.

  _Identify an unknown jar or tarball during an incident._

  ```bash
  deps-dev-pp-cli identify sha1:5b8a3a7765dfe001261dde915589e782f8c94d1e --agent
  ```
- **`affected`** — Find which packages you already audited contain a given advisory, offline from the local cache (run audit first).

  _When a CVE drops, check everything you already audited without new API calls._

  ```bash
  deps-dev-pp-cli affected GHSA-jfh8-c2jp-5v3q
  ```

## Recipes

### Gate a new dependency

```bash
deps-dev-pp-cli vet pypi requests --agent
```

Default version, licenses, advisories and scorecard in one structured row.

### Narrow a big version detail

```bash
deps-dev-pp-cli versions get npm react 18.2.0 --agent --select licenses,links.url,advisoryKeys.id
```

Keep only the fields you need from a nested version record.

### Audit a dependency tree

```bash
deps-dev-pp-cli audit npm express 4.18.2 --fail-on 7
```

Exits non-zero when any node has an advisory with CVSS 7 or more.

### Review a bump

```bash
deps-dev-pp-cli compare npm express 4.17.1 4.18.2
```

Dependencies added, removed and bumped, plus advisories fixed or introduced.

## Usage

Run `deps-dev-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `DEPS_DEV_CONFIG_DIR`, `DEPS_DEV_DATA_DIR`, `DEPS_DEV_STATE_DIR`, or `DEPS_DEV_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `DEPS_DEV_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export DEPS_DEV_HOME=/srv/deps-dev
deps-dev-pp-cli doctor
```

Under `DEPS_DEV_HOME=/srv/deps-dev`, the four dirs resolve to `/srv/deps-dev/config`, `/srv/deps-dev/data`, `/srv/deps-dev/state`, and `/srv/deps-dev/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:DEPS_DEV_HOME = "C:\srv\deps-dev"
deps-dev-pp-cli doctor
```

Under `$env:DEPS_DEV_HOME = "C:\srv\deps-dev"`, the four dirs resolve to `C:\srv\deps-dev\config`, `C:\srv\deps-dev\data`, `C:\srv\deps-dev\state`, and `C:\srv\deps-dev\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "deps-dev": {
      "command": "deps-dev-pp-mcp",
      "env": {
        "DEPS_DEV_HOME": "/srv/deps-dev"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `DEPS_DEV_DATA_DIR` overrides an explicit `--home` for that kind. Use `DEPS_DEV_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `DEPS_DEV_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `deps-dev-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `deps-dev-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `deps-dev-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `DEPS_DEV_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `DEPS_DEV_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### advisories

OSV security advisories

- **`deps-dev-pp-cli advisories <id>`** - Get an OSV advisory: title, aliases (CVE ids) and CVSS v3 score

### packages

Packages and their published versions

- **`deps-dev-pp-cli packages <system> <name>`** - Get a package and every known version, with the default version marked

### projects

Source repositories on GitHub, GitLab or Bitbucket, with OpenSSF Scorecard

- **`deps-dev-pp-cli projects get`** - Get a project's stars, forks, open issues, license and OpenSSF Scorecard
- **`deps-dev-pp-cli projects package-versions`** - List package versions built from a project (up to 1500, attested mappings first)

### query

Find package versions by name and/or content hash

- **`deps-dev-pp-cli query`** - Find package versions by version key and/or artifact content hash (base64 digest)

### versions

Package versions: detail, requirements and resolved dependency graphs

- **`deps-dev-pp-cli versions dependencies`** - Get the resolved dependency graph (nodes and edges) for a version; npm, pypi, maven and cargo only
- **`deps-dev-pp-cli versions get`** - Get one package version: licenses, advisories, links, SLSA provenance and related projects
- **`deps-dev-pp-cli versions requirements`** - Get the dependency constraints a version declares, in the system's own format


### affected


- **`deps-dev-pp-cli affected`** - Find which packages you already audited contain a given advisory, offline from the local cache (run audit first).


### audit


- **`deps-dev-pp-cli audit`** - List every node in a package's resolved dependency graph that carries a security advisory, with path, aliases and CVSS.


### compare


- **`deps-dev-pp-cli compare`** - See dependencies added, removed and bumped between two versions, plus advisories introduced or fixed.


### identify


- **`deps-dev-pp-cli identify`** - Hash a local file and find which package versions ship it, with licenses and advisories.


### licenses


- **`deps-dev-pp-cli licenses`** - Group every dependency in the resolved graph by license, flag copyleft and unknown licenses, and fail on a deny list.


### scorecard


- **`deps-dev-pp-cli scorecard`** - Show a project's OpenSSF Scorecard worst-first, from a repo id or a package name.


### upgrade


- **`deps-dev-pp-cli upgrade`** - Find the nearest newer version with no known advisories, in the same major and overall.


### vet


- **`deps-dev-pp-cli vet`** - One row per package: default version, deprecation, days since release, licenses, direct advisories, provenance, stars and scorecard.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`deps-dev-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`deps-dev-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`deps-dev-pp-cli learnings list`** - Inspect taught rows
- **`deps-dev-pp-cli learnings forget <query>`** - Undo a teach
- **`deps-dev-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`deps-dev-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`deps-dev-pp-cli teach-pattern`** - Install a query/resource template up front
- **`deps-dev-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `DEPS_DEV_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `deps-dev-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
deps-dev-pp-cli advisories GHSA-rhx6-c78j-4q9w

# JSON for scripting and agents
deps-dev-pp-cli advisories GHSA-rhx6-c78j-4q9w --json
# Filter to specific fields by name
deps-dev-pp-cli advisories GHSA-rhx6-c78j-4q9w --json --select <field>[,<field>...]

# Dry run — show the request without sending
deps-dev-pp-cli advisories GHSA-rhx6-c78j-4q9w --dry-run

# Agent mode — JSON + compact + no prompts in one flag
deps-dev-pp-cli advisories GHSA-rhx6-c78j-4q9w --agent --select title,aliases
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Offline-friendly** - the affected command answers from the local SQLite store that audit fills
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` policy gate tripped (--fail-on, --deny, --below), `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
deps-dev-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `deps-dev-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/deps-dev-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\deps-dev-pp-cli\config.toml` on Windows; `--home`, `DEPS_DEV_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `DEPS_DEV_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `DEPS_DEV_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the system and name with `deps-dev-pp-cli packages <system> <name>`

### API-specific
- **package not found for a scoped npm or Go package** — Pass the raw name (for example @types/node or github.com/gorilla/mux); the CLI escapes it. Do not pre-encode.
- **dependencies returns 404 for a Go or NuGet version** — Resolved graphs exist only for npm, Cargo, Maven and PyPI; use 'versions requirements' for other systems.
- **affected finds nothing** — It only covers graphs cached by earlier audit runs, and an empty result does not mean nothing is affected; run 'deps-dev-pp-cli audit <system> <pkg>' first.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**depsdev**](https://github.com/edoardottt/depsdev) — Go (72 stars)
- [**pydepsdev**](https://github.com/eclipseo/pydepsdev) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
