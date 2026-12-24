# NLM Clinical Tables CLI

**Free text to ICD-10, LOINC, RxTerms, HPO and more, with named fields instead of positional arrays.**

Search any NLM Clinical Table Search Service table with the shared terms, q, and paging parameters and get named records back. On top: cross-table find, batch resolve of code lists, code-system identify, LOINC answer lists, RxTerms strength rows, and value-set pulls that warn on truncation.

## Install

The recommended path installs both the `nlm-clinical-tables-pp-cli` binary and the `pp-nlm-clinical-tables` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install nlm-clinical-tables
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install nlm-clinical-tables --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install nlm-clinical-tables --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install nlm-clinical-tables --agent claude-code
npx -y @mvanhorn/printing-press-library install nlm-clinical-tables --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/cmd/nlm-clinical-tables-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/nlm-clinical-tables-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install nlm-clinical-tables --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-nlm-clinical-tables --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-nlm-clinical-tables --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install nlm-clinical-tables --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/nlm-clinical-tables-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/health/nlm-clinical-tables/cmd/nlm-clinical-tables-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "nlm-clinical-tables": {
      "command": "nlm-clinical-tables-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`nlm-clinical-tables-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `NLM_CLINICAL_TABLES_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `NLM_CLINICAL_TABLES_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export NLM_CLINICAL_TABLES_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
nlm-clinical-tables-pp-mcp --transport http
```

Set `NLM_CLINICAL_TABLES_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Quick Start

```bash
# Check the CLI is wired up; no key is needed.
nlm-clinical-tables-pp-cli doctor --dry-run

# See every table and its code field.
nlm-clinical-tables-pp-cli tables

# Autocomplete a diagnosis phrase to ICD-10-CM.
nlm-clinical-tables-pp-cli icd10cm --terms diab --max-list 5

# Search one phrase across several code systems.
nlm-clinical-tables-pp-cli find "asthma"

# Name and validate known codes.
nlm-clinical-tables-pp-cli resolve icd10cm E11.9 I10

```

## Unique Features

### Free text to codes
- **`find`** — Search one phrase across ICD-10-CM, ICD-11, conditions, HPO, LOINC, and RxTerms at once, with hits grouped by table.

  _Reach for this when you have free text and do not know which code system it belongs to._

  ```bash
  nlm-clinical-tables-pp-cli find "type 2 diabetes" --agent
  ```
- **`tables`** — List every table with its API version, code field, default display and search fields, and extra fields.

  _Check this before querying an unfamiliar table so you pass valid field names._

  ```bash
  nlm-clinical-tables-pp-cli tables icd10cm --agent
  ```

### Code validation
- **`resolve`** — Name and validate one or many codes from args, stdin, or a CSV column, flagging unknown codes.

  _Use it to validate a claims column or name a list of codes in one call instead of one request per code._

  ```bash
  nlm-clinical-tables-pp-cli resolve icd10cm E11.9 I10 E119 --agent
  ```
- **`identify`** — Tell which code system a bare code belongs to and what it means.

  _Use it when an agent sees a code without a system label._

  ```bash
  nlm-clinical-tables-pp-cli identify 2345-7 HP:0001250 E11.9 --agent
  ```
- **`codeset`** — Pull a complete, deduplicated list of codes under a prefix or matching terms, with a warning when results are truncated.

  _Use it to build cohort or value-set code lists without silent truncation._

  ```bash
  nlm-clinical-tables-pp-cli codeset icd10cm --prefix E11 --agent
  ```
- **`crosswalk`** — Map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes.

  _Use it for legacy data migration; it is a suggestion source, not CMS GEMs._

  ```bash
  nlm-clinical-tables-pp-cli crosswalk 250.00 --agent
  ```

### Form and order building
- **`loinc expand`** — Go from a question phrase or LOINC number to the code plus its answer list in one step.

  _Use it when building forms that need coded answer lists._

  ```bash
  nlm-clinical-tables-pp-cli loinc expand 45592-3 --agent
  ```
- **`rxterms expand`** — Get one row per strength and form with its RXCUI for a drug name.

  _Use it to fill medication pick-lists or map a drug name to RXCUIs._

  ```bash
  nlm-clinical-tables-pp-cli rxterms expand lipitor --agent
  ```

## Recipes

### Validate a claims column

```bash
nlm-clinical-tables-pp-cli resolve icd10cm --file claims.csv --column dx --fail-on-unknown
```

Names every code in the dx column and exits non-zero if any is unknown.

### Narrow a big search to codes and names

```bash
nlm-clinical-tables-pp-cli icd10cm --terms diabetes --max-list 50 --agent --select items.code,items.name
```

Keeps only the fields an agent needs.

### Question plus answers for a form

```bash
nlm-clinical-tables-pp-cli loinc expand "pain severity" --max 2
```

Finds LOINC questions and inlines their answer lists.

### Drug strengths and RXCUIs

```bash
nlm-clinical-tables-pp-cli rxterms expand metformin
```

One row per strength and form with its RXCUI.

## Usage

Run `nlm-clinical-tables-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `NLM_CLINICAL_TABLES_CONFIG_DIR`, `NLM_CLINICAL_TABLES_DATA_DIR`, `NLM_CLINICAL_TABLES_STATE_DIR`, or `NLM_CLINICAL_TABLES_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `NLM_CLINICAL_TABLES_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export NLM_CLINICAL_TABLES_HOME=/srv/nlm-clinical-tables
nlm-clinical-tables-pp-cli doctor
```

Under `NLM_CLINICAL_TABLES_HOME=/srv/nlm-clinical-tables`, the four dirs resolve to `/srv/nlm-clinical-tables/config`, `/srv/nlm-clinical-tables/data`, `/srv/nlm-clinical-tables/state`, and `/srv/nlm-clinical-tables/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:NLM_CLINICAL_TABLES_HOME = "C:\srv\nlm-clinical-tables"
nlm-clinical-tables-pp-cli doctor
```

Under `$env:NLM_CLINICAL_TABLES_HOME = "C:\srv\nlm-clinical-tables"`, the four dirs resolve to `C:\srv\nlm-clinical-tables\config`, `C:\srv\nlm-clinical-tables\data`, `C:\srv\nlm-clinical-tables\state`, and `C:\srv\nlm-clinical-tables\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "nlm-clinical-tables": {
      "command": "nlm-clinical-tables-pp-mcp",
      "env": {
        "NLM_CLINICAL_TABLES_HOME": "/srv/nlm-clinical-tables"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `NLM_CLINICAL_TABLES_DATA_DIR` overrides an explicit `--home` for that kind. Use `NLM_CLINICAL_TABLES_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `NLM_CLINICAL_TABLES_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `nlm-clinical-tables-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `nlm-clinical-tables-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `nlm-clinical-tables-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `NLM_CLINICAL_TABLES_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `NLM_CLINICAL_TABLES_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### conditions

Consumer-friendly medical conditions with ICD crosswalk fields

- **`nlm-clinical-tables-pp-cli conditions`** - Search Consumer-friendly medical conditions with ICD crosswalk fields

### cosmic

COSMIC somatic mutations

- **`nlm-clinical-tables-pp-cli cosmic`** - Search COSMIC somatic mutations

### cosmic-struct

COSMIC structural genomic rearrangements

- **`nlm-clinical-tables-pp-cli cosmic-struct`** - Search COSMIC structural genomic rearrangements

### cytogenetic-locs

Cytogenetic band locations

- **`nlm-clinical-tables-pp-cli cytogenetic-locs`** - Search Cytogenetic band locations

### dbvar

dbVar germline structural variants

- **`nlm-clinical-tables-pp-cli dbvar`** - Search dbVar germline structural variants

### disease-names

Genetic disease names (MedGen)

- **`nlm-clinical-tables-pp-cli disease-names`** - Search Genetic disease names (MedGen)

### drug-ingredients

Prescribable drug ingredients from RxTerms

- **`nlm-clinical-tables-pp-cli drug-ingredients`** - Search Prescribable drug ingredients from RxTerms

### genes

HGNC human gene nomenclature

- **`nlm-clinical-tables-pp-cli genes`** - Search HGNC human gene nomenclature

### hcpcs

HCPCS Level II procedure and supply codes

- **`nlm-clinical-tables-pp-cli hcpcs`** - Search HCPCS Level II procedure and supply codes

### hla

HLA alleles

- **`nlm-clinical-tables-pp-cli hla`** - Search HLA alleles

### hpo

Human Phenotype Ontology terms

- **`nlm-clinical-tables-pp-cli hpo`** - Search Human Phenotype Ontology terms

### icd10cm

ICD-10-CM diagnosis codes (US clinical modification)

- **`nlm-clinical-tables-pp-cli icd10cm`** - Search ICD-10-CM diagnosis codes (US clinical modification)

### icd11

ICD-11 codes (WHO)

- **`nlm-clinical-tables-pp-cli icd11`** - Search ICD-11 codes (WHO)

### icd9cm-dx

ICD-9-CM diagnosis codes (legacy)

- **`nlm-clinical-tables-pp-cli icd9cm-dx`** - Search ICD-9-CM diagnosis codes (legacy)

### icd9cm-sg

ICD-9-CM procedure codes (legacy)

- **`nlm-clinical-tables-pp-cli icd9cm-sg`** - Search ICD-9-CM procedure codes (legacy)

### loinc

LOINC questions, forms, answer lists and form definitions

- **`nlm-clinical-tables-pp-cli loinc answers`** - Get the answer list for a LOINC question
- **`nlm-clinical-tables-pp-cli loinc form`** - Get the LHC-Forms definition for a LOINC form
- **`nlm-clinical-tables-pp-cli loinc search`** - Search LOINC questions and forms

### ncbi-genes

NCBI Gene records

- **`nlm-clinical-tables-pp-cli ncbi-genes`** - Search NCBI Gene records

### npi-idv

NPI records for individual providers

- **`nlm-clinical-tables-pp-cli npi-idv`** - Search NPI records for individual providers

### npi-org

NPI records for organizations

- **`nlm-clinical-tables-pp-cli npi-org`** - Search NPI records for organizations

### procedures

Major surgeries and implants

- **`nlm-clinical-tables-pp-cli procedures`** - Search Major surgeries and implants

### refseqs

NCBI RefSeq transcripts

- **`nlm-clinical-tables-pp-cli refseqs`** - Search NCBI RefSeq transcripts

### rxterms

RxTerms drug names with strengths, forms and RXCUIs

- **`nlm-clinical-tables-pp-cli rxterms`** - Search RxTerms drug names with strengths, forms and RXCUIs

### snps

dbSNP variants (rsIDs, GRCh38 positions)

- **`nlm-clinical-tables-pp-cli snps`** - Search dbSNP variants (rsIDs, GRCh38 positions)

### star-alleles

PharmVar star alleles

- **`nlm-clinical-tables-pp-cli star-alleles`** - Search PharmVar star alleles

### ucum

UCUM units of measure

- **`nlm-clinical-tables-pp-cli ucum`** - Search UCUM units of measure

### variants

ClinVar variants

- **`nlm-clinical-tables-pp-cli variants`** - Search ClinVar variants


### codeset


- **`nlm-clinical-tables-pp-cli codeset`** - Pull a complete, deduplicated list of codes under a prefix or matching terms, with a warning when results are truncated.


### crosswalk


- **`nlm-clinical-tables-pp-cli crosswalk`** - Map a legacy ICD-9 code or consumer condition name to suggested ICD-10-CM codes.


### find


- **`nlm-clinical-tables-pp-cli find`** - Search one phrase across ICD-10-CM, ICD-11, conditions, HPO, LOINC, and RxTerms at once, with hits grouped by table.


### identify


- **`nlm-clinical-tables-pp-cli identify`** - Tell which code system a bare code belongs to and what it means.


### loinc


- **`nlm-clinical-tables-pp-cli loinc expand`** - Go from a question phrase or LOINC number to the code plus its answer list in one step.


### resolve


- **`nlm-clinical-tables-pp-cli resolve`** - Name and validate one or many codes from args, stdin, or a CSV column, flagging unknown codes.


### rxterms


- **`nlm-clinical-tables-pp-cli rxterms expand`** - Get one row per strength and form with its RXCUI for a drug name.


### tables


- **`nlm-clinical-tables-pp-cli tables`** - List every table with its API version, code field, default display and search fields, and extra fields.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`nlm-clinical-tables-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`nlm-clinical-tables-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`nlm-clinical-tables-pp-cli learnings list`** - Inspect taught rows
- **`nlm-clinical-tables-pp-cli learnings forget <query>`** - Undo a teach
- **`nlm-clinical-tables-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`nlm-clinical-tables-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`nlm-clinical-tables-pp-cli teach-pattern`** - Install a query/resource template up front
- **`nlm-clinical-tables-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `NLM_CLINICAL_TABLES_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `nlm-clinical-tables-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
nlm-clinical-tables-pp-cli conditions --terms asthma

# JSON for scripting and agents
nlm-clinical-tables-pp-cli conditions --terms asthma --json
# Filter to specific fields by name
nlm-clinical-tables-pp-cli conditions --terms asthma --json --select items.code,items.consumer_name

# Dry run — show the request without sending
nlm-clinical-tables-pp-cli conditions --terms asthma --dry-run

# Agent mode — JSON + compact + no prompts in one flag
nlm-clinical-tables-pp-cli conditions --terms asthma --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Local cache** - successful reads are cached to the local SQLite store; this API has no syncable tables, so `sync`, `export`, and `workflow archive` have nothing to pull
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `5` API error, `7` rate limited or blocked, `10` config error.

## Health Check

```bash
nlm-clinical-tables-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `nlm-clinical-tables-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/nlm-clinical-tables-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\nlm-clinical-tables-pp-cli\config.toml` on Windows; `--home`, `NLM_CLINICAL_TABLES_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `NLM_CLINICAL_TABLES_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `NLM_CLINICAL_TABLES_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Not found errors (exit code 3)**
- `resolve --fail-on-unknown` exits 3 when any code is not found; check the table with `tables <table>` or run `identify <code>`

### API-specific
- **requires input (exit 2)** — Every table search needs --terms.
- **Fewer results than the total** — Use --offset and --count (offset+count must stay at or under 7500), or codeset for full pulls.
- **resolve reports a code as unknown** — Check the table with 'tables <table>' and try identify to find the right code system.
