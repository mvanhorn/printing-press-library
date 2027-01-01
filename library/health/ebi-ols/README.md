# EBI OLS CLI

**Look up any biomedical ontology term by CURIE or IRI, walk its hierarchy, and pull its cross-references without hand-encoding IRIs.**

The Ontology Lookup Service indexes GO, HP, MONDO, EFO, ChEBI and hundreds more. This CLI wraps its REST API with automatic IRI double-encoding, CURIE-first lookups and agent-friendly JSON, plus a local cache of ontology metadata.

## Install

The recommended path installs both the `ebi-ols-pp-cli` binary and the `pp-ebi-ols` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install ebi-ols
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ols --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ols --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ols --agent claude-code
npx -y @mvanhorn/printing-press-library install ebi-ols --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/ebi-ols/cmd/ebi-ols-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ebi-ols-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install ebi-ols --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-ebi-ols --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-ebi-ols --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ols --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ebi-ols-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/ebi-ols/cmd/ebi-ols-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "ebi-ols": {
      "command": "ebi-ols-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`ebi-ols-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `EBI_OLS_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `EBI_OLS_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export EBI_OLS_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
ebi-ols-pp-mcp --transport http
```

Set `EBI_OLS_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No authentication. OLS is a free, keyless, read-only public service from EMBL-EBI.

## Quick Start

```bash
# Check the CLI is wired up without touching the network
ebi-ols-pp-cli doctor --dry-run

# Find candidate terms by text
ebi-ols-pp-cli terms search diabetes --ontology mondo --rows 5

# Resolve a CURIE in its defining ontology
ebi-ols-pp-cli terms defining --obo-id MONDO:0005148

# Walk one level up the is-a hierarchy
ebi-ols-pp-cli terms parents go http://purl.obolibrary.org/obo/GO_0006915

```

## Unique Features

### Term normalization
- **`resolve`** — Turn CURIEs, IRIs or exact labels into canonical defining-ontology terms, with obsolete status and replacement.

  _Reach for it whenever IDs or labels must be canonicalized or checked for obsolescence before use._

  ```bash
  ebi-ols-pp-cli resolve HP:0001250 MONDO:0005148 --agent
  ```

### Hierarchy reasoning
- **`lineage`** — See every path from a term up to its ontology roots, not just a flat ancestor list.

  _Use it to explain why a term sits under a category._

  ```bash
  ebi-ols-pp-cli lineage HP:0001250 --agent
  ```
- **`is-a`** — Check whether terms fall under a category, with the path that proves it and a failing exit code when one does not.

  _Use it for cohort and filter checks such as 'is this phenotype neurological?'._

  ```bash
  ebi-ols-pp-cli is-a HP:0001250 --under HP:0000707 --agent
  ```
- **`common-ancestor`** — Find the most specific ancestor two or more terms share.

  _Use it to roll related terms up to a shared category._

  ```bash
  ebi-ols-pp-cli common-ancestor HP:0001250 HP:0001251 --agent
  ```

### Cross-ontology mapping
- **`xrefs`** — Get one normalized, de-duplicated list of a term's cross-references, filterable by prefix.

  _Use it to list a term's equivalents in other vocabularies._

  ```bash
  ebi-ols-pp-cli xrefs MONDO:0005148 --prefix DOID --agent
  ```
- **`map`** — Translate a term into a named target ontology and see how the match was found.

  _Use it to join datasets annotated with different ontologies._

  ```bash
  ebi-ols-pp-cli map HP:0001250 --to ncit --agent
  ```

## Recipes

### Narrow a search to label and CURIE

```bash
ebi-ols-pp-cli terms search seizure --ontology hp --agent --select label,obo_id,iri
```

Search results carry long synonym and description arrays; select only what you need.

### Every ontology that reuses a term

```bash
ebi-ols-pp-cli terms find --obo-id HP:0001250 --agent --select ontology_name,is_defining_ontology
```

Shows which ontologies import the same IRI.

### Ontology load status

```bash
ebi-ols-pp-cli ontologies get efo --agent
```

Version, load date and term counts for one ontology.

## Usage

Run `ebi-ols-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `EBI_OLS_CONFIG_DIR`, `EBI_OLS_DATA_DIR`, `EBI_OLS_STATE_DIR`, or `EBI_OLS_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `EBI_OLS_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export EBI_OLS_HOME=/srv/ebi-ols
ebi-ols-pp-cli doctor
```

Under `EBI_OLS_HOME=/srv/ebi-ols`, the four dirs resolve to `/srv/ebi-ols/config`, `/srv/ebi-ols/data`, `/srv/ebi-ols/state`, and `/srv/ebi-ols/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:EBI_OLS_HOME = "C:\srv\ebi-ols"
ebi-ols-pp-cli doctor
```

Under `$env:EBI_OLS_HOME = "C:\srv\ebi-ols"`, the four dirs resolve to `C:\srv\ebi-ols\config`, `C:\srv\ebi-ols\data`, `C:\srv\ebi-ols\state`, and `C:\srv\ebi-ols\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "ebi-ols": {
      "command": "ebi-ols-pp-mcp",
      "env": {
        "EBI_OLS_HOME": "/srv/ebi-ols"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `EBI_OLS_DATA_DIR` overrides an explicit `--home` for that kind. Use `EBI_OLS_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `EBI_OLS_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `ebi-ols-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `ebi-ols-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `ebi-ols-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `EBI_OLS_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `EBI_OLS_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### individuals

Ontology individuals (instances)

- **`ebi-ols-pp-cli individuals get`** - Get an individual by IRI
- **`ebi-ols-pp-cli individuals list`** - List individuals in an ontology

### ontologies

Ontologies loaded in OLS (GO, HP, MONDO, EFO, ChEBI, ...)

- **`ebi-ols-pp-cli ontologies get`** - Get one ontology's metadata (title, version, term counts, load status)
- **`ebi-ols-pp-cli ontologies list`** - List ontologies loaded in OLS

### properties

Ontology properties (relations and annotation properties)

- **`ebi-ols-pp-cli properties get`** - Get a property by IRI
- **`ebi-ols-pp-cli properties list`** - List properties in an ontology

### stats

OLS index statistics

- **`ebi-ols-pp-cli stats`** - Index-wide counts (ontologies, classes, properties, individuals) and last load time

### terms

Ontology terms (classes): lookup, hierarchy, and search

- **`ebi-ols-pp-cli terms ancestors`** - All is-a ancestors of a term
- **`ebi-ols-pp-cli terms children`** - Direct is-a children of a term
- **`ebi-ols-pp-cli terms defining`** - Find a term in its defining ontology only (by IRI, CURIE or short form)
- **`ebi-ols-pp-cli terms descendants`** - All is-a descendants of a term
- **`ebi-ols-pp-cli terms find`** - Find a term by IRI, CURIE or short form across every ontology that contains it
- **`ebi-ols-pp-cli terms get`** - Get a term by IRI within an ontology
- **`ebi-ols-pp-cli terms hierarchical-ancestors`** - Ancestors including part_of and other hierarchical relations
- **`ebi-ols-pp-cli terms hierarchical-children`** - Children including part_of and other hierarchical relations
- **`ebi-ols-pp-cli terms hierarchical-descendants`** - Descendants including part_of and other hierarchical relations
- **`ebi-ols-pp-cli terms hierarchical-parents`** - Parents including part_of and other hierarchical relations
- **`ebi-ols-pp-cli terms list`** - List terms in an ontology, or filter by --iri, --obo-id or --short-form
- **`ebi-ols-pp-cli terms parents`** - Direct is-a parents of a term
- **`ebi-ols-pp-cli terms roots`** - Root terms of an ontology
- **`ebi-ols-pp-cli terms search`** - Full-text search for terms across ontologies (Solr)
- **`ebi-ols-pp-cli terms select`** - Fast typeahead term lookup returning label, CURIE and IRI
- **`ebi-ols-pp-cli terms suggest`** - Autocomplete suggestions for a partial term label


### common-ancestor


- **`ebi-ols-pp-cli common-ancestor`** - Find the most specific ancestor two or more terms share.


### is-a


- **`ebi-ols-pp-cli is-a`** - Check whether terms fall under a category, with the path that proves it and a failing exit code when one does not.


### lineage


- **`ebi-ols-pp-cli lineage`** - See every path from a term up to its ontology roots, not just a flat ancestor list.


### map


- **`ebi-ols-pp-cli map`** - Translate a term into a named target ontology and see how the match was found.


### resolve


- **`ebi-ols-pp-cli resolve`** - Turn CURIEs, IRIs or exact labels into canonical defining-ontology terms, with obsolete status and replacement.


### xrefs


- **`ebi-ols-pp-cli xrefs`** - Get one normalized, de-duplicated list of a term's cross-references, filterable by prefix.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`ebi-ols-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`ebi-ols-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`ebi-ols-pp-cli learnings list`** - Inspect taught rows
- **`ebi-ols-pp-cli learnings forget <query>`** - Undo a teach
- **`ebi-ols-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`ebi-ols-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`ebi-ols-pp-cli teach-pattern`** - Install a query/resource template up front
- **`ebi-ols-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `EBI_OLS_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `ebi-ols-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
ebi-ols-pp-cli individuals list iao

# JSON for scripting and agents
ebi-ols-pp-cli individuals list iao --json
# Filter to specific fields
ebi-ols-pp-cli individuals list iao --json --select iri,label,obo_id

# Dry run — show the request without sending
ebi-ols-pp-cli individuals list iao --dry-run

# Agent mode — JSON + compact + no prompts in one flag
ebi-ols-pp-cli individuals list iao --agent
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

Exit codes: `0` success, `1` an `is-a` check where at least one term is not under `--under`, `2` usage error, `3` not found, `5` API error (also when `resolve`, `map` or `is-a` printed partial results because a lookup failed; see each row's `error` or `definition_error`), `7` rate limited or blocked, `10` config error.

## Health Check

```bash
ebi-ols-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `ebi-ols-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/ebi-ols-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\ebi-ols-pp-cli\config.toml` on Windows; `--home`, `EBI_OLS_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `EBI_OLS_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `EBI_OLS_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## When Not to Use This CLI

- Gene product GO annotations (use a QuickGO tool)
- Editing or submitting ontology terms (this CLI is read-only)
- Ontologies that OLS does not load

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 400 or 404 when fetching a term by IRI** — Pass the full IRI (http://purl.obolibrary.org/obo/HP_0001250), not the CURIE; the CLI double-encodes it. Use 'terms defining --obo-id HP:0001250' for CURIEs.
- **Search returns terms from many ontologies** — Add --ontology hp (comma-separated for several) and --local to keep only terms defined there.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**ols-client**](https://github.com/cthoyt/ols-client) — Python
- [**ols-py**](https://github.com/marius-mather/ols-py) — Python
- [**ols-mcp-server**](https://github.com/seandavi/ols-mcp-server) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
