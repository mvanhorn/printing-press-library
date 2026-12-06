# ENA CLI

**Search the European Nucleotide Archive with JSON output, FASTQ manifests and query linting, without downloading data.**

Wraps the keyless ENA Portal API: search studies, samples, runs, assemblies, sequences and taxa with ENA's query language, count matches, and list returnable and searchable fields. On top, runs-for builds FTP manifests and samplesheets, tally breaks counts down by facet, fields check lints queries, resolve identifies accessions and audit scores metadata completeness.

Learn more at [ENA](https://www.ebi.ac.uk/ena/browser/support).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `ebi-ena-pp-cli` binary and the `pp-ebi-ena` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install ebi-ena
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ena --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ena --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ena --agent claude-code
npx -y @mvanhorn/printing-press-library install ebi-ena --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/ebi-ena/cmd/ebi-ena-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ebi-ena-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install ebi-ena --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-ebi-ena --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-ebi-ena --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install ebi-ena --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/ebi-ena-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/ebi-ena/cmd/ebi-ena-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "ebi-ena": {
      "command": "ebi-ena-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`ebi-ena-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `EBI_ENA_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `EBI_ENA_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export EBI_ENA_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
ebi-ena-pp-mcp --transport http
```

Set `EBI_ENA_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Confirm the CLI is installed; plain doctor runs the health checks
ebi-ena-pp-cli doctor --dry-run

# See every result type and its record count
ebi-ena-pp-cli results

# Size a dataset before pulling rows
ebi-ena-pp-cli records count --result read_run --query 'tax_tree(9606) AND library_strategy="RNA-Seq"'

# Get FASTQ FTP links, md5s and sizes for a study
ebi-ena-pp-cli runs-for PRJNA335681 --as manifest

```

## Unique Features

### Pipeline-ready output
- **`runs-for`** — Turn a study, sample, experiment or run accession into a per-file FASTQ manifest, md5 list or nf-core style samplesheet with total bytes.

  _Reach for this when a pipeline needs FASTQ links or a samplesheet for accessions; it never downloads data._

  ```bash
  ebi-ena-pp-cli runs-for PRJNA335681 --as manifest --limit 3 --agent
  ```
- **`resolve`** — Identify what kind of ENA, SRA or DDBJ record an accession is and fetch its core fields in one step.

  _Use this first when handed an unknown accession._

  ```bash
  ebi-ena-pp-cli resolve SRR1553610 ERP001736 SAMEA2627327 --agent
  ```

### Query confidence
- **`fields check`** — Check field names and ENA query terms against the live field catalog and controlled vocabularies before running a search.

  _Run this before search to catch typos in fields or vocabulary values instead of getting an opaque 400._

  ```bash
  ebi-ena-pp-cli fields check read_run --fields run_accession,fastq_ftp --query 'library_strategy="RNA-Seq"' --agent
  ```
- **`tally`** — Count matches for a query broken down by every value of a facet field such as library_strategy or instrument_platform.

  _Use this to size a dataset by category before pulling rows._

  ```bash
  ebi-ena-pp-cli tally read_run --query 'tax_tree(9606)' --by library_layout --agent
  ```
- **`audit`** — Report per-field fill rate, distinct values and missing accessions for a study's sample or run metadata.

  _Use this to decide whether a public study's metadata is usable before reanalysis._

  ```bash
  ebi-ena-pp-cli audit PRJEB1787 --result sample --agent
  ```

## Recipes

### Human RNA-Seq runs with FASTQ links

```bash
ebi-ena-pp-cli records search --result read_run --query 'tax_tree(9606) AND library_strategy="RNA-Seq"' --fields run_accession,fastq_ftp --limit 5 --agent --select run_accession,fastq_ftp
```

Narrow a search to two fields so agents read only what they need.

### Samplesheet for a study

```bash
ebi-ena-pp-cli runs-for PRJNA335681 --as samplesheet
```

Emit an nf-core style sample,fastq_1,fastq_2,single_end CSV.

### Break down a taxon by assay

```bash
ebi-ena-pp-cli tally read_run --query 'tax_tree(10090)' --by library_layout --agent
```

One count per library layout plus the remainder.

## Usage

Run `ebi-ena-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `EBI_ENA_CONFIG_DIR`, `EBI_ENA_DATA_DIR`, `EBI_ENA_STATE_DIR`, or `EBI_ENA_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `EBI_ENA_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export EBI_ENA_HOME=/srv/ebi-ena
ebi-ena-pp-cli doctor
```

Under `EBI_ENA_HOME=/srv/ebi-ena`, the four dirs resolve to `/srv/ebi-ena/config`, `/srv/ebi-ena/data`, `/srv/ebi-ena/state`, and `/srv/ebi-ena/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:EBI_ENA_HOME = "C:\srv\ebi-ena"
ebi-ena-pp-cli doctor
```

Under `$env:EBI_ENA_HOME = "C:\srv\ebi-ena"`, the four dirs resolve to `C:\srv\ebi-ena\config`, `C:\srv\ebi-ena\data`, `C:\srv\ebi-ena\state`, and `C:\srv\ebi-ena\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "ebi-ena": {
      "command": "ebi-ena-pp-mcp",
      "env": {
        "EBI_ENA_HOME": "/srv/ebi-ena"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `EBI_ENA_DATA_DIR` overrides an explicit `--home` for that kind. Use `EBI_ENA_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `EBI_ENA_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `ebi-ena-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `ebi-ena-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `ebi-ena-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `EBI_ENA_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `EBI_ENA_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### accession_types

Manage accession types

- **`ebi-ena-pp-cli accession-types`** - Get a list of accession types that can be used in the search query.

### fields

Manage fields

- **`ebi-ena-pp-cli fields returnable`** - Get a list of fields that can be returned for a result type.
- **`ebi-ena-pp-cli fields searchable`** - Get a list of searchable fields for a result type.

### filereport

Manage filereport

- **`ebi-ena-pp-cli filereport count`** - Get row count for file report from warehouse search
- **`ebi-ena-pp-cli filereport get`** - Get file report from warehouse search

### links

Manage links

- **`ebi-ena-pp-cli links <dataType>`** - Get links

### records

Manage records

- **`ebi-ena-pp-cli records count`** - Count rows matching search parameters
- **`ebi-ena-pp-cli records search`** - Perform a warehouse search

### relations

Manage relations

- **`ebi-ena-pp-cli relations get`** - Get the relations for the given record to display in the UI.
- **`ebi-ena-pp-cli relations taxon`** - Get the relations for the given taxon to display in the UI.

### results

Manage results

- **`ebi-ena-pp-cli results`** - Get a list of available result types (data sets) to search against.

### vocab

Manage vocab

- **`ebi-ena-pp-cli vocab`** - Get a list of available values for a controlled vocabulary field.


### audit


- **`ebi-ena-pp-cli audit`** - Report per-field fill rate, distinct values and missing accessions for a study's sample or run metadata.


### fields


- **`ebi-ena-pp-cli fields check`** - Check field names and ENA query terms against the live field catalog and controlled vocabularies before running a search.


### resolve


- **`ebi-ena-pp-cli resolve`** - Identify what kind of ENA, SRA or DDBJ record an accession is and fetch its core fields in one step.


### runs-for


- **`ebi-ena-pp-cli runs-for`** - Turn a study, sample, experiment or run accession into a per-file FASTQ manifest, md5 list or nf-core style samplesheet with total bytes.


### tally


- **`ebi-ena-pp-cli tally`** - Count matches for a query broken down by every value of a facet field such as library_strategy or instrument_platform.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`ebi-ena-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`ebi-ena-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`ebi-ena-pp-cli learnings list`** - Inspect taught rows
- **`ebi-ena-pp-cli learnings forget <query>`** - Undo a teach
- **`ebi-ena-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`ebi-ena-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`ebi-ena-pp-cli teach-pattern`** - Install a query/resource template up front
- **`ebi-ena-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `EBI_ENA_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `ebi-ena-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
ebi-ena-pp-cli accession-types --result read_run

# JSON for scripting and agents
ebi-ena-pp-cli accession-types --result read_run --json
# Filter to specific fields by name
ebi-ena-pp-cli accession-types --result read_run --json --select <field>[,<field>...]

# Dry run — show the request without sending
ebi-ena-pp-cli accession-types --result read_run --dry-run

# Agent mode — JSON + compact + no prompts in one flag
ebi-ena-pp-cli accession-types --result read_run --agent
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
ebi-ena-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `ebi-ena-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/ebi-ena-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\ebi-ena-pp-cli\config.toml` on Windows; `--home`, `EBI_ENA_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `EBI_ENA_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `EBI_ENA_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run `ebi-ena-pp-cli results` or `ebi-ena-pp-cli fields returnable --result <type>` to see valid result types and fields

### API-specific
- **HTTP 400 on search or count** — Run ebi-ena-pp-cli fields check <result> --fields <csv> --query '<q>' to find the bad field or value
- **Search returns only 10 rows** — Pass --limit 0 for all rows or a larger --limit

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**enaBrowserTools**](https://github.com/enasequence/enaBrowserTools) — Python
- [**pysradb**](https://github.com/saketkc/pysradb) — Python
- [**ffq**](https://github.com/pachterlab/ffq) — Python
- [**nf-core/fetchngs**](https://github.com/nf-core/fetchngs) — Nextflow

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
