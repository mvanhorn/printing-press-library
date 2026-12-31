# QuickGO CLI

**Gene Ontology terms, annotations, and gene products from EMBL-EBI QuickGO, with name-resolved gene function profiles and term hygiene checks.**

Look up GO and ECO terms, walk the ontology, and search GO annotations with every QuickGO filter. On top of the raw API, gene profile resolves term names and groups annotations by aspect, term check cleans obsolete IDs, and term genes turns annotation rows into a distinct gene list.

## Install

The recommended path installs both the `quickgo-pp-cli` binary and the `pp-quickgo` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install quickgo
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install quickgo --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install quickgo --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install quickgo --agent claude-code
npx -y @mvanhorn/printing-press-library install quickgo --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/quickgo/cmd/quickgo-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/quickgo-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install quickgo --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-quickgo --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-quickgo --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install quickgo --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/quickgo-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/quickgo/cmd/quickgo-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "quickgo": {
      "command": "quickgo-pp-mcp"
    }
  }
}
```

</details>

## Authentication

No authentication. QuickGO is a free, keyless EMBL-EBI service.

## Quick Start

```bash
# Check the CLI is wired up without calling the API.
quickgo-pp-cli doctor --dry-run

# Fetch one GO term.
quickgo-pp-cli go terms GO:0003824

# See what TP53 does, grouped by aspect.
quickgo-pp-cli gene profile P04637

# Human genes in DNA-damage-triggered apoptosis, ranked by annotation count.
quickgo-pp-cli term genes GO:0008630 --taxon 9606

```

## Unique Features

### Gene function answers
- **`gene profile`** — See every GO annotation for one or many genes, with term names filled in, one row per gene, term and qualifier, sorted by aspect.

  _Reach for this when asked what a gene or protein list does._

  ```bash
  quickgo-pp-cli gene profile P04637 P38398 --agent
  ```
- **`term genes`** — List the distinct reviewed genes annotated to a GO term and its descendants in a taxon, ranked by annotation count.

  _Use for which genes do X questions._

  ```bash
  quickgo-pp-cli term genes GO:0008630 --taxon 9606 --agent
  ```
- **`gene shared`** — Rank the directly annotated GO terms shared by at least N genes in a set (counts only, no enrichment statistics).

  _Use to find the common biology in a hit list._

  ```bash
  quickgo-pp-cli gene shared P04637 P38398 Q00987 --min 2 --agent
  ```
- **`gene evidence`** — Count experimental, author, curator, electronic and unclassified annotations per gene.

  _Use to judge how well supported a gene's annotations are._

  ```bash
  quickgo-pp-cli gene evidence P04637 --agent
  ```
- **`gene slim`** — Count each gene's annotations against the generic GO slim.

  _Use for a coarse, comparable functional summary._

  ```bash
  quickgo-pp-cli gene slim P04637 --agent
  ```

### Ontology hygiene
- **`term check`** — Find obsolete or secondary GO IDs in a term list and get the replacement IDs.

  _Use before trusting an old GO term list from a paper or pipeline._

  ```bash
  quickgo-pp-cli term check GO:0000004 GO:0006915 --agent
  ```
- **`term lineage`** — List a term's named ancestors from the root down with depth, or only the ancestors two terms share.

  _Use to place a GO term in context or compare two terms._

  ```bash
  quickgo-pp-cli term lineage GO:0006915 --agent
  ```

## Recipes

### Function of a hit list

```bash
quickgo-pp-cli gene profile P04637 P38398 --agent --select gene,aspect,go_id,go_name
```

Name-resolved annotations for two genes, trimmed to the fields an agent needs.

### Clean an old term list

```bash
quickgo-pp-cli term check GO:0000004 GO:0006915
```

Flags obsolete IDs and suggests replacements.

### Shared biology

```bash
quickgo-pp-cli gene shared P04637 P38398 Q00987 --min 2
```

Terms at least two genes share.

## Usage

Run `quickgo-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `QUICKGO_CONFIG_DIR`, `QUICKGO_DATA_DIR`, `QUICKGO_STATE_DIR`, or `QUICKGO_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `QUICKGO_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export QUICKGO_HOME=/srv/quickgo
quickgo-pp-cli doctor
```

Under `QUICKGO_HOME=/srv/quickgo`, the four dirs resolve to `/srv/quickgo/config`, `/srv/quickgo/data`, `/srv/quickgo/state`, and `/srv/quickgo/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:QUICKGO_HOME = "C:\srv\quickgo"
quickgo-pp-cli doctor
```

Under `$env:QUICKGO_HOME = "C:\srv\quickgo"`, the four dirs resolve to `C:\srv\quickgo\config`, `C:\srv\quickgo\data`, `C:\srv\quickgo\state`, and `C:\srv\quickgo\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "quickgo": {
      "command": "quickgo-pp-mcp",
      "env": {
        "QUICKGO_HOME": "/srv/quickgo"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `QUICKGO_DATA_DIR` overrides an explicit `--home` for that kind. Use `QUICKGO_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `QUICKGO_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `quickgo-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `quickgo-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `quickgo-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `QUICKGO_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `QUICKGO_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### ae

Manage ae

- **`quickgo-pp-cli ae relations`** - Set of available relations, and their relationship to each other. We only display relations that are flagged true for the display_for_curators subset in gorel.obo (plus our synthesized root relation) see video https://youtu.be/wUtw8vCv-M8
- **`quickgo-pp-cli ae validate`** - whether a given extension is valid or not, and, if not, why not

### annotation

GO annotations

- **`quickgo-pp-cli annotation coterms`** - Terms that co-occur with a GO term in annotations
- **`quickgo-pp-cli annotation search`** - Search GO annotations by gene product, GO term, evidence, taxon and more
- **`quickgo-pp-cli annotation stats`** - Annotation statistics (counts by reference, GO term, evidence, taxon, assignedBy) for a filter

### eco

Manage eco

- **`quickgo-pp-cli eco ancestors`** - Retrieves the ancestors of specified ECO terms
- **`quickgo-pp-cli eco chart-coords`** - Retrieves coordinate information about terms within the PNG chart from the chart sub-resource
- **`quickgo-pp-cli eco children`** - Retrieves the children of specified ECO terms
- **`quickgo-pp-cli eco complete`** - Get complete information about a (CSV) list of terms based on their ids
- **`quickgo-pp-cli eco constraints`** - If possible, response fields include: id, isObsolete, name, definition, taxonConstraints, blacklist.
- **`quickgo-pp-cli eco descendants`** - Retrieves the descendants of specified ECO terms
- **`quickgo-pp-cli eco graph`** - Fetches a sub-graph of the ontology
- **`quickgo-pp-cli eco guidelines`** - If possible, response fields include: id, isObsolete, name, definition, comment, annotationGuidelines.
- **`quickgo-pp-cli eco history`** - If possible, response fields include: id, isObsolete, name, definition, history.
- **`quickgo-pp-cli eco list`** - Get information on all terms and page through the results
- **`quickgo-pp-cli eco paths`** - Retrieves the paths between two specified sets of ECO terms. Each path is formed from a list of (term, relationship, term) triples.
- **`quickgo-pp-cli eco search`** - If possible, response fields include: id, name, isObsolete, aspect (for GO)
- **`quickgo-pp-cli eco secondary-ids`** - Get secondary ids for given (CSV) list of ids. Response Term list have primary and list of secondary ids (if exists) irrespective of input id (which can be primary or secondary)
- **`quickgo-pp-cli eco terms`** - If possible, response fields include: id, isObsolete, name, definition, ancestors, synonyms, comment, aspect (for GO) and usage.
- **`quickgo-pp-cli eco xontology-relations`** - If possible, response fields include: id, isObsolete, name, definition, comment, xRelations.
- **`quickgo-pp-cli eco xrefs`** - If possible, response fields include: id, isObsolete, name, definition, comment, xRefs.

### geneproduct

Manage geneproduct

- **`quickgo-pp-cli geneproduct get`** - Retrieves details about a list of gene product IDs specified in CSV format
- **`quickgo-pp-cli geneproduct search`** - Searches the gene product data-set for a specified value

### go

Manage go

- **`quickgo-pp-cli go about`** - Get meta-data information about the gene ontology service
- **`quickgo-pp-cli go ancestors`** - Retrieves the ancestors of specified GO terms
- **`quickgo-pp-cli go chart-coords`** - Retrieves coordinate information about terms within the PNG chart from the chart sub-resource
- **`quickgo-pp-cli go children`** - Retrieves the children of specified GO terms
- **`quickgo-pp-cli go complete`** - Get complete information about a (CSV) list of terms based on their ids
- **`quickgo-pp-cli go constraints`** - If possible, response fields include: id, isObsolete, name, definition, taxonConstraints, blacklist.
- **`quickgo-pp-cli go descendants`** - Retrieves the descendants of specified GO terms
- **`quickgo-pp-cli go graph`** - Fetches a sub-graph of the ontology
- **`quickgo-pp-cli go guidelines`** - If possible, response fields include: id, isObsolete, name, definition, comment, annotationGuidelines.
- **`quickgo-pp-cli go history`** - If possible, response fields include: id, isObsolete, name, definition, history.
- **`quickgo-pp-cli go list`** - Get information on all terms and page through the results
- **`quickgo-pp-cli go paths`** - Retrieves the paths between two specified sets of GO terms. Each path is formed from a list of (term, relationship, term) triples.
- **`quickgo-pp-cli go search`** - If possible, response fields include: id, name, isObsolete, aspect (for GO)
- **`quickgo-pp-cli go secondary-ids`** - Get secondary ids for given (CSV) list of ids. Response Term list have primary and list of secondary ids (if exists) irrespective of input id (which can be primary or secondary)
- **`quickgo-pp-cli go slim`** - Gets slimming information for the provided slim-set, where the slims can be reached only via the provided relationships
- **`quickgo-pp-cli go terms`** - If possible, response fields include: id, isObsolete, name, definition, ancestors, synonyms, comment, aspect (for GO) and usage.
- **`quickgo-pp-cli go xontology-relations`** - If possible, response fields include: id, isObsolete, name, definition, comment, xRelations.
- **`quickgo-pp-cli go xrefs`** - If possible, response fields include: id, isObsolete, name, definition, comment, xRefs.


### gene


- **`quickgo-pp-cli gene profile`** - See every GO annotation for one or many genes, with term names filled in, one row per gene, term and qualifier, sorted by aspect.

- **`quickgo-pp-cli gene shared`** - Rank the directly annotated GO terms shared by at least N genes in a set (counts only, no enrichment statistics).

- **`quickgo-pp-cli gene evidence`** - Count experimental, author, curator, electronic and unclassified annotations per gene.

- **`quickgo-pp-cli gene slim`** - Count each gene's annotations against the generic GO slim.


### term


- **`quickgo-pp-cli term check`** - Find obsolete or secondary GO IDs in a term list and get the replacement IDs.

- **`quickgo-pp-cli term lineage`** - List a term's named ancestors from the root down with depth, or only the ancestors two terms share.

- **`quickgo-pp-cli term genes`** - List the distinct reviewed genes annotated to a GO term and its descendants in a taxon, ranked by annotation count.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`quickgo-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`quickgo-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`quickgo-pp-cli learnings list`** - Inspect taught rows
- **`quickgo-pp-cli learnings forget <query>`** - Undo a teach
- **`quickgo-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`quickgo-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`quickgo-pp-cli teach-pattern`** - Install a query/resource template up front
- **`quickgo-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `QUICKGO_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `quickgo-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
quickgo-pp-cli annotation search --gene-product-id P04637

# JSON for scripting and agents
quickgo-pp-cli annotation search --gene-product-id P04637 --json
# Filter to specific fields by name
quickgo-pp-cli annotation search --gene-product-id P04637 --json --select results.goId,results.goEvidence

# Dry run — show the request without sending
quickgo-pp-cli annotation search --gene-product-id P04637 --dry-run

# Agent mode — JSON + compact + no prompts in one flag
quickgo-pp-cli annotation search --gene-product-id P04637 --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## When not to use

- Statistical GO enrichment with p-values: use PANTHER or g:Profiler. `gene shared` only counts shared terms.
- Submitting or editing GO annotations: QuickGO is read-only and this CLI never writes.
- Gene symbols as input: `gene` commands take UniProt accessions (e.g. P04637). Find the accession first with `geneproduct search --query TP53`.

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
quickgo-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `quickgo-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/quickgo-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\quickgo-pp-cli\config.toml` on Windows; `--home`, `QUICKGO_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `QUICKGO_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `QUICKGO_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **HTTP 400 Invalid goUsage** — Use exact, descendants, or slim for --go-usage.
- **Slow or timed out annotation queries** — Narrow with --taxon-id or --aspect and lower --limit.

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**bioservices**](https://github.com/cokelaer/bioservices) — Python
- [**ToolUniverse**](https://github.com/mims-harvard/ToolUniverse) — Python
- [**protti**](https://github.com/jpquast/protti) — R

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
