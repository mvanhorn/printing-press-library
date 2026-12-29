# ChEMBL CLI

**Core ChEMBL read endpoints plus compound and target dossiers that join molecules, bioactivities, mechanisms and indications in one call.**

Look up molecules, targets, bioactivities, mechanisms and approved drugs from EMBL-EBI's ChEMBL without a key. Composite commands like molecule profile, molecule targets and target ligands rank activities by pChEMBL and join names so agents get one clean answer instead of six raw calls.

## Install

The recommended path installs both the `chembl-pp-cli` binary and the `pp-chembl` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install chembl
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install chembl --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install chembl --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install chembl --agent claude-code
npx -y @mvanhorn/printing-press-library install chembl --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/chembl/cmd/chembl-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/chembl-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install chembl --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-chembl --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-chembl --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install chembl --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/chembl-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/chembl/cmd/chembl-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "chembl": {
      "command": "chembl-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`chembl-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `CHEMBL_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `CHEMBL_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export CHEMBL_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
chembl-pp-mcp --transport http
```

Set `CHEMBL_MCP_READ_ONLY=1` (exactly `1`) to leave only the tools marked read-only. Everything else is dropped, including the learning commands (`teach`, `teach-playbook` and the like) that write this CLI's own learn store, and the raw execute tool refuses state-changing calls.

## Quick Start

```bash
# Check the CLI is wired up; ChEMBL needs no key
chembl-pp-cli doctor --dry-run

# Turn a name into a ChEMBL ID
chembl-pp-cli lookup resolve aspirin

# One-page dossier for aspirin
chembl-pp-cli molecule profile CHEMBL25

# Most potent compounds measured against EGFR
chembl-pp-cli target ligands CHEMBL203 --min-pchembl 9 --limit 10

```

## Unique Features

### Compound and target dossiers
- **`molecule profile`** — One call returns a compound's properties, approval status, mechanisms, indications, safety warnings and its most potent targets.

  _Reach for this first when asked what a drug or compound is, does, or treats._

  ```bash
  chembl-pp-cli molecule profile CHEMBL25 --agent
  ```
- **`molecule targets`** — See every protein target a compound is active on, one row per target ranked by median pChEMBL with replicated measurements first.

  _Use for 'what does this compound hit' instead of paging raw activities._

  ```bash
  chembl-pp-cli molecule targets CHEMBL941 --min-pchembl 6 --agent
  ```
- **`target ligands`** — Find the most potent measured compounds for a target, deduplicated per molecule with names and phase.

  _Use for 'what are the best compounds against this protein'._

  ```bash
  chembl-pp-cli target ligands CHEMBL203 --min-pchembl 8 --limit 20 --agent
  ```

### Agent-native plumbing
- **`lookup resolve`** — Turn a drug name, gene symbol, UniProt accession, InChIKey or ChEMBL ID into the right ChEMBL ID.

  _Run before any other command when you only have a name._

  ```bash
  chembl-pp-cli lookup resolve imatinib --agent
  ```

### Drug landscape
- **`target drugs`** — List approved and clinical drugs with a curated mechanism on a target, with phase and first approval year.

  _Use for druggability questions about a protein._

  ```bash
  chembl-pp-cli target drugs CHEMBL203 --agent
  ```
- **`drug for-indication`** — List drugs for a disease, one row per drug, with their mechanism and highest phase for that indication.

  _Use when asked what drugs treat or are in trials for a condition._

  ```bash
  chembl-pp-cli drug for-indication hypertension --min-phase 4 --agent
  ```

## Recipes

### Compound dossier

```bash
chembl-pp-cli molecule profile CHEMBL941 --agent
```

Imatinib's properties, mechanisms, indications, warnings and top targets in one call.

### Narrow a large molecule record

```bash
chembl-pp-cli molecule get CHEMBL25 --agent --select molecule_chembl_id,pref_name,max_phase,molecule_properties.full_mwt,molecule_properties.alogp
```

Molecule records are large; --select keeps only the fields you need.

### Best compounds for a target

```bash
chembl-pp-cli target ligands CHEMBL203 --min-pchembl 9 --limit 10
```

One row per molecule with its best pChEMBL against EGFR.

### Drugs for a disease

```bash
chembl-pp-cli drug for-indication 'atrial fibrillation' --min-phase 4
```

Approved drugs for the indication with their mechanism of action.

## Usage

Run `chembl-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CHEMBL_CONFIG_DIR`, `CHEMBL_DATA_DIR`, `CHEMBL_STATE_DIR`, or `CHEMBL_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CHEMBL_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CHEMBL_HOME=/srv/chembl
chembl-pp-cli doctor
```

Under `CHEMBL_HOME=/srv/chembl`, the four dirs resolve to `/srv/chembl/config`, `/srv/chembl/data`, `/srv/chembl/state`, and `/srv/chembl/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CHEMBL_HOME = "C:\srv\chembl"
chembl-pp-cli doctor
```

Under `$env:CHEMBL_HOME = "C:\srv\chembl"`, the four dirs resolve to `C:\srv\chembl\config`, `C:\srv\chembl\data`, `C:\srv\chembl\state`, and `C:\srv\chembl\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "chembl": {
      "command": "chembl-pp-mcp",
      "env": {
        "CHEMBL_HOME": "/srv/chembl"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `CHEMBL_DATA_DIR` overrides an explicit `--home` for that kind. Use `CHEMBL_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CHEMBL_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `chembl-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `chembl-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `chembl-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `CHEMBL_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `CHEMBL_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### activity

Bioactivity measurements (IC50, Ki, EC50, Kd, pChEMBL) linking molecules, targets, assays and documents

- **`chembl-pp-cli activity get`** - Get one record by ID
- **`chembl-pp-cli activity list`** - List bioactivity measurements (IC50, Ki, EC50, Kd, pChEMBL) linking molecules, targets, assays and documents
- **`chembl-pp-cli activity search`** - Free-text search
- **`chembl-pp-cli activity set`** - Fetch several records in one call (IDs separated by ;)

### assay

Assays: description, type, target, organism, cell line and source document

- **`chembl-pp-cli assay get`** - Get one record by ID
- **`chembl-pp-cli assay list`** - List assays: description, type, target, organism, cell line and source document
- **`chembl-pp-cli assay search`** - Free-text search
- **`chembl-pp-cli assay set`** - Fetch several records in one call (IDs separated by ;)

### assay-class

BAO assay classification

- **`chembl-pp-cli assay-class get`** - Get one record by ID
- **`chembl-pp-cli assay-class list`** - List BAO assay classification

### atc-class

WHO ATC classification hierarchy

- **`chembl-pp-cli atc-class get`** - Get one record by ID
- **`chembl-pp-cli atc-class list`** - List WHO ATC classification hierarchy

### binding-site

Drug binding sites on targets

- **`chembl-pp-cli binding-site get`** - Get one record by ID
- **`chembl-pp-cli binding-site list`** - List drug binding sites on targets

### biotherapeutic

Biotherapeutic sequences and HELM notation

- **`chembl-pp-cli biotherapeutic get`** - Get one record by ID
- **`chembl-pp-cli biotherapeutic list`** - List biotherapeutic sequences and HELM notation

### cell-line

Cell lines used in assays

- **`chembl-pp-cli cell-line get`** - Get one record by ID
- **`chembl-pp-cli cell-line list`** - List cell lines used in assays

### compound-record

How each compound was recorded in a source document

- **`chembl-pp-cli compound-record get`** - Get one record by ID
- **`chembl-pp-cli compound-record list`** - List how each compound was recorded in a source document

### document

Source publications, patents and datasets

- **`chembl-pp-cli document get`** - Get one record by ID
- **`chembl-pp-cli document list`** - List source publications, patents and datasets
- **`chembl-pp-cli document search`** - Free-text search

### drug

Approved and clinical drugs with ATC classes, applicants, synonyms and research codes

- **`chembl-pp-cli drug get`** - Get one record by ID
- **`chembl-pp-cli drug list`** - List approved and clinical drugs with ATC classes, applicants, synonyms and research codes
- **`chembl-pp-cli drug set`** - Fetch several records in one call (IDs separated by ;)

### drug-indication

Therapeutic indications (EFO and MeSH) per drug with highest phase for that indication

- **`chembl-pp-cli drug-indication get`** - Get one record by ID
- **`chembl-pp-cli drug-indication list`** - List therapeutic indications (EFO and MeSH) per drug with highest phase for that indication

### drug-warning

Safety warnings: withdrawals and boxed warnings by class and country

- **`chembl-pp-cli drug-warning get`** - Get one record by ID
- **`chembl-pp-cli drug-warning list`** - List safety warnings: withdrawals and boxed warnings by class and country

### go-slim

Gene Ontology slim terms mapped to targets

- **`chembl-pp-cli go-slim get`** - Get one record by ID
- **`chembl-pp-cli go-slim list`** - List Gene Ontology slim terms mapped to targets

### lookup

Resolve any ChEMBL ID to its entity type and resource URL

- **`chembl-pp-cli lookup get`** - Get one record by ID
- **`chembl-pp-cli lookup list`** - List ChEMBL ID lookups: resolve any ChEMBL ID to its entity type and resource URL
- **`chembl-pp-cli lookup search`** - Free-text search

### mechanism

Curated mechanisms of action for drugs: action type and target

- **`chembl-pp-cli mechanism get`** - Get one record by ID
- **`chembl-pp-cli mechanism list`** - List curated mechanisms of action for drugs: action type and target

### metabolism

Drug metabolism: substrate to metabolite conversions and enzymes

- **`chembl-pp-cli metabolism get`** - Get one record by ID
- **`chembl-pp-cli metabolism list`** - List drug metabolism: substrate to metabolite conversions and enzymes

### molecule

Small molecules and biotherapeutics: structures, properties, max phase, approvals

- **`chembl-pp-cli molecule get`** - Get one record by ID
- **`chembl-pp-cli molecule list`** - List small molecules and biotherapeutics: structures, properties, max phase, approvals
- **`chembl-pp-cli molecule search`** - Free-text search
- **`chembl-pp-cli molecule set`** - Fetch several records in one call (IDs separated by ;)

### molecule-form

Salt and parent forms of molecules

- **`chembl-pp-cli molecule-form`** - List salt and parent forms of molecules

### organism

Organism taxonomy used for targets

- **`chembl-pp-cli organism get`** - Get one record by ID
- **`chembl-pp-cli organism list`** - List organism taxonomy used for targets

### protein-class

Protein family classification tree (kinase, GPCR, ion channel, ...)

- **`chembl-pp-cli protein-class get`** - Get one record by ID
- **`chembl-pp-cli protein-class list`** - List protein family classification tree (kinase, GPCR, ion channel, ...)
- **`chembl-pp-cli protein-class search`** - Free-text search

### release

ChEMBL release history

- **`chembl-pp-cli release get`** - Get one record by ID
- **`chembl-pp-cli release list`** - List ChEMBL release history

### similarity

Tanimoto similarity search from a SMILES string

- **`chembl-pp-cli similarity <smiles> <similarity>`** - Tanimoto similarity search from a SMILES string

### source

Data sources that deposit into ChEMBL

- **`chembl-pp-cli source get`** - Get one record by ID
- **`chembl-pp-cli source list`** - List data sources that deposit into ChEMBL

### status

Database release and size

- **`chembl-pp-cli status`** - Current ChEMBL release, release date and entity counts

### structural-alert

Structural alerts (PAINS, toxicophores) matched by compounds

- **`chembl-pp-cli structural-alert get`** - Get one record by ID
- **`chembl-pp-cli structural-alert list`** - List structural alerts (PAINS, toxicophores) matched by compounds

### substructure

Substructure search from a SMILES string

- **`chembl-pp-cli substructure <smiles>`** - Substructure search from a SMILES string

### target

Protein targets, complexes, families, organisms and cell-line targets

- **`chembl-pp-cli target get`** - Get one record by ID
- **`chembl-pp-cli target list`** - List protein targets, complexes, families, organisms and cell-line targets
- **`chembl-pp-cli target search`** - Free-text search
- **`chembl-pp-cli target set`** - Fetch several records in one call (IDs separated by ;)

### target-component

Protein/nucleic acid components of targets with sequences and accessions

- **`chembl-pp-cli target-component get`** - Get one record by ID
- **`chembl-pp-cli target-component list`** - List protein/nucleic acid components of targets with sequences and accessions

### target-relation

Relationships between targets (subset of, overlaps with, ...)

- **`chembl-pp-cli target-relation`** - List relationships between targets (subset of, overlaps with, ...)

### tissue

Tissues used in assays

- **`chembl-pp-cli tissue get`** - Get one record by ID
- **`chembl-pp-cli tissue list`** - List tissues used in assays

### xref-source

External cross-reference databases

- **`chembl-pp-cli xref-source get`** - Get one record by ID
- **`chembl-pp-cli xref-source list`** - List external cross-reference databases


### Composite commands

Hand-built commands that join several ChEMBL resources in one call.

- **`chembl-pp-cli drug for-indication`** - List drugs for a disease, one row per drug, with their mechanism and highest phase for that indication.
- **`chembl-pp-cli lookup resolve`** - Turn a drug name, gene symbol, UniProt accession, InChIKey or ChEMBL ID into the right ChEMBL ID.
- **`chembl-pp-cli molecule profile`** - One call returns a compound's properties, approval status, mechanisms, indications, safety warnings and its most potent targets.
- **`chembl-pp-cli molecule targets`** - See every protein target a compound is active on, one row per target ranked by median pChEMBL with replicated measurements first.
- **`chembl-pp-cli molecule druglike`** - Check Lipinski rule-of-five and Veber rules for a compound from ChEMBL's computed properties.
- **`chembl-pp-cli target ligands`** - Find the most potent measured compounds for a target, deduplicated per molecule with names and phase.
- **`chembl-pp-cli target drugs`** - List approved and clinical drugs with a curated mechanism on a target, with phase and first approval year.

### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`chembl-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`chembl-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`chembl-pp-cli learnings list`** - Inspect taught rows
- **`chembl-pp-cli learnings forget <query>`** - Undo a teach
- **`chembl-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`chembl-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`chembl-pp-cli teach-pattern`** - Install a query/resource template up front
- **`chembl-pp-cli teach-lookup`** - Add an entity mapping (e.g. a brand name alias such as Gleevec for imatinib) for pattern substitution

Pass `--no-learn` or set `CHEMBL_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `chembl-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
chembl-pp-cli activity list

# JSON for scripting and agents
chembl-pp-cli activity list --json
# Filter to specific fields by name
chembl-pp-cli activity list --json --select <field>[,<field>...]

# Dry run — show the request without sending
chembl-pp-cli activity list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
chembl-pp-cli activity list --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit confirmation** - `--agent` does not imply `--yes`; pass `--yes` separately only after the target, arguments, and side effects are clear
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
chembl-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `chembl-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/chembl-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\chembl-pp-cli\config.toml` on Windows; `--home`, `CHEMBL_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CHEMBL_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CHEMBL_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **Similarity or substructure search is slow or times out** — Lower --limit and raise --timeout, e.g. chembl-pp-cli similarity 'CC(=O)Oc1ccccc1C(=O)O' 80 --limit 10 --timeout 90s
- **A name returns no molecule** — Run chembl-pp-cli lookup resolve <name> to try synonyms, InChIKeys and free-text search
- **Activity results look inconsistent across assays** — Filter on pChEMBL and one standard type: chembl-pp-cli molecule targets CHEMBL941 --type IC50 --min-pchembl 6

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**ChEMBL-MCP-Server (Augmented-Nature)**](https://github.com/Augmented-Nature/ChEMBL-MCP-Server) — TypeScript (89 stars)
- [**chembl-mcp-server (cyanheads)**](https://github.com/cyanheads/chembl-mcp-server) — TypeScript (2 stars)
- [**chembl_webresource_client**](https://github.com/chembl/chembl_webresource_client) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
