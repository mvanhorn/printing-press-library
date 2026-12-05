# Monarch Initiative CLI

**The Monarch knowledge graph from your terminal: diseases, genes, phenotypes, and phenotype-driven differentials in one call.**

Every read endpoint of the Monarch Initiative v3 API as a typed command and MCP tool, plus compound commands the Python client does not combine. differential ranks diseases for a phenotype list with causal genes attached, dossier summarizes any disease or gene in one payload, and explain-match shows what a patient is missing for a candidate diagnosis.

Learn more at [Monarch Initiative](https://monarchinitiative.org).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `monarch-initiative-pp-cli` binary and the `pp-monarch-initiative` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install monarch-initiative
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install monarch-initiative --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install monarch-initiative --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install monarch-initiative --agent claude-code
npx -y @mvanhorn/printing-press-library install monarch-initiative --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/monarch-initiative/cmd/monarch-initiative-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/monarch-initiative-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install monarch-initiative --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-monarch-initiative --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-monarch-initiative --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install monarch-initiative --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/monarch-initiative-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/monarch-initiative/cmd/monarch-initiative-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "monarch-initiative": {
      "command": "monarch-initiative-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`monarch-initiative-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `MONARCH_INITIATIVE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `MONARCH_INITIATIVE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export MONARCH_INITIATIVE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
monarch-initiative-pp-mcp --transport http
```

Set `MONARCH_INITIATIVE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No authentication. The Monarch Initiative API is public and keyless.

## Quick Start

```bash
# Preview the health check without touching the network; run doctor without --dry-run for the real report.
monarch-initiative-pp-cli doctor --dry-run

# Resolve a disease name to a CURIE.
monarch-initiative-pp-cli terms autocomplete --q marfan

# One-shot summary of Marfan syndrome.
monarch-initiative-pp-cli dossier MONDO:0007947

# Rank candidate diseases for a phenotype list.
monarch-initiative-pp-cli differential HP:0001166,HP:0001519,HP:0000545 --top 5

```

## Unique Features

### Phenotype-driven diagnosis
- **`differential`** — Rank candidate diseases for a list of HPO phenotypes and see each candidate's causal genes in the same table.

  _Reach for this when an agent has a patient phenotype list and needs ranked diagnoses with genes to test._

  ```bash
  monarch-initiative-pp-cli differential HP:0001166,HP:0001519,HP:0000545 --top 5 --agent
  ```
- **`explain-match`** — See which patient phenotypes match a disease, which do not, and which hallmark disease features the patient lacks.

  _Use it to justify or rule out one specific candidate diagnosis._

  ```bash
  monarch-initiative-pp-cli explain-match MONDO:0007947 --patient HP:0001166,HP:0001519 --agent
  ```

### Compact answers for agents
- **`dossier`** — One-shot summary of a disease or gene: identity, synonyms, top causal genes, top phenotypes, and body-system breakdown.

  _Use it instead of four or five separate calls when an agent needs to explain what a disease or gene is._

  ```bash
  monarch-initiative-pp-cli dossier MONDO:0007947 --agent
  ```

### Curation batch work
- **`gene-panel`** — Union of causal genes across several diseases, deduped, with the diseases each gene supports.

  _Use it to design or refresh a gene panel for a group of related diseases._

  ```bash
  monarch-initiative-pp-cli gene-panel MONDO:0007947 MONDO:0007525 --agent
  ```
- **`crosswalk`** — Map a list of MONDO, OMIM, or Orphanet IDs to their equivalents, flagging unmapped and one-to-many IDs.

  _Use it when a spreadsheet column of disease IDs needs to be converted between vocabularies._

  ```bash
  monarch-initiative-pp-cli crosswalk MONDO:0007947 MONDO:0005015 --to OMIM
  ```

## Recipes

### Differential diagnosis from phenotypes

```bash
monarch-initiative-pp-cli differential HP:0001166,HP:0001519,HP:0000545 --top 5 --agent
```

Ranks diseases by phenotype similarity and attaches causal genes.

### Why does this disease fit?

```bash
monarch-initiative-pp-cli explain-match MONDO:0007947 --patient HP:0001166,HP:0001519 --agent
```

Lists matched, unmatched, and missing features.

### Narrow a large association table

```bash
monarch-initiative-pp-cli entity association-table MONDO:0007947 biolink:DiseaseToPhenotypicFeatureAssociation --limit 20 --agent --select items.object,items.object_label,items.frequency_qualifier
```

Keeps only phenotype IDs, labels, and HPO frequency-qualifier CURIEs from a verbose envelope.

### Gene panel for related diseases

```bash
monarch-initiative-pp-cli gene-panel MONDO:0007947 MONDO:0007525 --csv
```

Deduped causal genes across diseases.

## Usage

Run `monarch-initiative-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `MONARCH_INITIATIVE_CONFIG_DIR`, `MONARCH_INITIATIVE_DATA_DIR`, `MONARCH_INITIATIVE_STATE_DIR`, or `MONARCH_INITIATIVE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `MONARCH_INITIATIVE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export MONARCH_INITIATIVE_HOME=/srv/monarch-initiative
monarch-initiative-pp-cli doctor
```

Under `MONARCH_INITIATIVE_HOME=/srv/monarch-initiative`, the four dirs resolve to `/srv/monarch-initiative/config`, `/srv/monarch-initiative/data`, `/srv/monarch-initiative/state`, and `/srv/monarch-initiative/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:MONARCH_INITIATIVE_HOME = "C:\srv\monarch-initiative"
monarch-initiative-pp-cli doctor
```

Under `$env:MONARCH_INITIATIVE_HOME = "C:\srv\monarch-initiative"`, the four dirs resolve to `C:\srv\monarch-initiative\config`, `C:\srv\monarch-initiative\data`, `C:\srv\monarch-initiative\state`, and `C:\srv\monarch-initiative\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "monarch-initiative": {
      "command": "monarch-initiative-pp-mcp",
      "env": {
        "MONARCH_INITIATIVE_HOME": "/srv/monarch-initiative"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `MONARCH_INITIATIVE_DATA_DIR` overrides an explicit `--home` for that kind. Use `MONARCH_INITIATIVE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `MONARCH_INITIATIVE_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `monarch-initiative-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `monarch-initiative-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `monarch-initiative-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `MONARCH_INITIATIVE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `MONARCH_INITIATIVE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### annotate

Manage annotate

- **`monarch-initiative-pp-cli annotate`** - Recognize ontology entities in free text and return them as structured matches.

### association

Manage association

- **`monarch-initiative-pp-cli association`** - List knowledge-graph associations filtered by subject, object, predicate, category, taxon, or knowledge source.

### case-phenotype-matrix

Manage case phenotype matrix

- **`monarch-initiative-pp-cli case-phenotype-matrix <disease_id>`** - Matrix of cases (patients) and their phenotypes for a disease.

### entity

Manage entity

- **`monarch-initiative-pp-cli entity association-table`** - Paged association table for an entity and association category (for example biolink:DiseaseToPhenotypicFeatureAssociation).
- **`monarch-initiative-pp-cli entity get`** - Get a disease, gene, or phenotype by CURIE (for example MONDO:0007947) with names, synonyms, xrefs, and association counts.

### entity-grid

Manage entity grid

- **`monarch-initiative-pp-cli entity-grid get-generic`** - Entity-by-entity grid built from configurable row and column association categories.
- **`monarch-initiative-pp-cli entity-grid get-traversable-associations`** - Association types that can be traversed from an entity category.

### ground

Manage ground

- **`monarch-initiative-pp-cli ground`** - Ground a short text term to candidate ontology identifiers.

### histopheno

Manage histopheno

- **`monarch-initiative-pp-cli histopheno <id>`** - HistoPheno: counts of an entity's phenotypes grouped by body system.

### mappings

Manage mappings

- **`monarch-initiative-pp-cli mappings`** - SSSOM mappings between identifiers, for example MONDO to OMIM, Orphanet, or UMLS.

### monarch-initiative-version

Manage monarch initiative version

- **`monarch-initiative-pp-cli monarch-initiative-version`** - Monarch API version and the knowledge-graph release it serves.

### pathograph

Manage pathograph

- **`monarch-initiative-pp-cli pathograph <node_id>`** - Disease-mechanism pathograph for a disease (MONDO) or gene node.

### releases

Manage releases

- **`monarch-initiative-pp-cli releases`** - List Monarch knowledge-graph releases.

### semsim

Manage semsim

- **`monarch-initiative-pp-cli semsim autocomplete`** - Autocomplete that prefers entities with direct phenotype associations, for semantic similarity input.
- **`monarch-initiative-pp-cli semsim compare`** - Pairwise semantic similarity between two comma-separated term sets, with best matches and scores.
- **`monarch-initiative-pp-cli semsim search`** - Rank diseases or genes in a group by semantic similarity to a comma-separated phenotype term set.

### sources

Manage sources

- **`monarch-initiative-pp-cli sources`** - Resolved version index of upstream sources for a Monarch KG release.

### terms

Manage terms

- **`monarch-initiative-pp-cli terms autocomplete`** - Autocomplete entity labels to CURIEs, for example 'marfan' to MONDO:0007947.
- **`monarch-initiative-pp-cli terms search`** - Full-text search of Monarch entities by label with category, taxon, and namespace filters.


### crosswalk


- **`monarch-initiative-pp-cli crosswalk`** - Map a list of MONDO, OMIM, or Orphanet IDs to their equivalents, flagging unmapped and one-to-many IDs.


### differential


- **`monarch-initiative-pp-cli differential`** - Rank candidate diseases for a list of HPO phenotypes and see each candidate's causal genes in the same table.


### dossier


- **`monarch-initiative-pp-cli dossier`** - One-shot summary of a disease or gene: identity, synonyms, top causal genes, top phenotypes, and body-system breakdown.


### explain-match


- **`monarch-initiative-pp-cli explain-match`** - See which patient phenotypes match a disease, which do not, and which hallmark disease features the patient lacks.


### gene-panel


- **`monarch-initiative-pp-cli gene-panel`** - Union of causal genes across several diseases, deduped, with the diseases each gene supports.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`monarch-initiative-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`monarch-initiative-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`monarch-initiative-pp-cli learnings list`** - Inspect taught rows
- **`monarch-initiative-pp-cli learnings forget <query>`** - Undo a teach
- **`monarch-initiative-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`monarch-initiative-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`monarch-initiative-pp-cli teach-pattern`** - Install a query/resource template up front
- **`monarch-initiative-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `MONARCH_INITIATIVE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `monarch-initiative-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
monarch-initiative-pp-cli association

# JSON for scripting and agents
monarch-initiative-pp-cli association --json
# Filter to specific fields by name
monarch-initiative-pp-cli association --json --select <field>[,<field>...]

# Dry run — show the request without sending
monarch-initiative-pp-cli association --dry-run

# Agent mode — JSON + compact + no prompts in one flag
monarch-initiative-pp-cli association --agent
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
monarch-initiative-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `monarch-initiative-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/monarch-initiative-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\monarch-initiative-pp-cli\config.toml` on Windows; `--home`, `MONARCH_INITIATIVE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `MONARCH_INITIATIVE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `MONARCH_INITIATIVE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Resolve names to CURIEs with `monarch-initiative-pp-cli terms autocomplete --q <name>`

### API-specific
- **Entity not found for a CURIE** — Resolve the term first with monarch-initiative-pp-cli terms autocomplete --q <name> and use the returned id
- **differential ranks unexpected diseases first** — Add more specific HPO terms (HP:...) for the patient, or raise --top to see more candidates
- **explain-match lists too many or too few missing features** — Tune --min-score: raise it to treat only close matches as covered, lower it to accept broader matches

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**monarch-py (monarch-app)**](https://github.com/monarch-initiative/monarch-app) — Python
- [**monarch-mcp**](https://github.com/rguyton/monarch-mcp) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
