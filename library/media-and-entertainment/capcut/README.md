# CapCut CLI

**Consulta CapCut y prepara una edición desde la terminal.**

Explora plantillas y el catálogo del MCP oficial. Guarda referencias, revisa borradores y compara cotizaciones de CapCut como datos que puedes usar en tus scripts.

## Install

From the local checkout with Go 1.26.11 or newer:

```bash
go build -o capcut-pp-cli ./cmd/capcut-pp-cli
./capcut-pp-cli --version
```

Put the binary on your PATH to run the examples below without the `./` prefix.

## Authentication

Run `capcut-pp-cli auth login` and authorize CapCut in the browser. The CLI registers a public OAuth client and uses PKCE S256 with a local callback. Run `capcut-pp-cli account status --json` to verify protected access. `capcut-pp-cli tools list` is public.

## Quick Start

```bash
# Inspecciona el catálogo oficial.
capcut-pp-cli tools list

```

## Unique Features

### Referencias
- **`shortlist compose`** — Reúne plantillas y materiales en una selección deduplicada.

  _Prepara referencias de una misma pieza para el equipo._

  ```bash
  capcut-pp-cli shortlist compose --templates templates.json --materials materials.json
  ```

### Producción
- **`footage manifest`** — Valida nombres, extensiones y tamaños de los archivos en orden.

  _Revisa los archivos fuente antes de subirlos._

  ```bash
  capcut-pp-cli footage manifest intro.mp4 detalle.mp4 cierre.mp4
  ```
- **`drafts review`** — Comprueba la posición y duración de los segmentos de audio y video seleccionados en dos archivos STDraft.

  _Comprueba las partes que deben preservarse durante una revisión._

  ```bash
  capcut-pp-cli drafts review --before original.json --after revision.json --segment intro
  ```
- **`workflow preflight`** — Valida argumentos con una copia local del catálogo de esquemas de CapCut.

  _Verifica una solicitud antes de enviarla al MCP._

  ```bash
  capcut-pp-cli workflow preflight --tool capcut_template_search --input request.json
  ```

### Costos
- **`credits compare`** — Compara costos observados con un presupuesto.

  _Compara variantes a partir de cotizaciones reales guardadas._

  ```bash
  capcut-pp-cli credits compare --input quotes.json --budget 500
  ```

## Usage

Run `capcut-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `CAPCUT_CONFIG_DIR`, `CAPCUT_DATA_DIR`, `CAPCUT_STATE_DIR`, or `CAPCUT_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `CAPCUT_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export CAPCUT_HOME=/srv/capcut
capcut-pp-cli doctor
```

Under `CAPCUT_HOME=/srv/capcut`, the four dirs resolve to `/srv/capcut/config`, `/srv/capcut/data`, `/srv/capcut/state`, and `/srv/capcut/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:CAPCUT_HOME = "C:\srv\capcut"
capcut-pp-cli doctor
```

Under `$env:CAPCUT_HOME = "C:\srv\capcut"`, the four dirs resolve to `C:\srv\capcut\config`, `C:\srv\capcut\data`, `C:\srv\capcut\state`, and `C:\srv\capcut\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "capcut": {
      "command": "capcut-pp-mcp",
      "env": {
        "CAPCUT_HOME": "/srv/capcut"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `CAPCUT_DATA_DIR` overrides an explicit `--home` for that kind. Use `CAPCUT_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `CAPCUT_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `capcut-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. `capcut-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `capcut-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Disable the HTTP cache:** set `CAPCUT_NO_LOCAL_DATA=1` or pass `--no-cache`. Local workflow commands read the files you pass.
- **Choose the read source without flags:** `CAPCUT_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### oauth

Read CapCut's published OAuth metadata

- **`capcut-pp-cli oauth resource`** - Show the CapCut OAuth resource and scopes
- **`capcut-pp-cli oauth server`** - Show the CapCut OAuth server metadata


### CapCut commands

- `account status` verifies the connected profile with CapCut.
- `tools list` lists live MCP tools. Use `--schema` with a tool name to read its schema.
- `templates find` starts a template search. Use `--wait=false` to return its ID, then `templates status` with that ID to resume.
- `materials find` searches the creative catalog by type. CapCut marks this operation as desktop-only.
- `drafts get` reads an existing cloud draft session. CapCut marks this operation as desktop-only.
- `credits estimate` requests a quote for a JSON file with `media_type`, `parameters`, and `reference_assets`.
- `shortlist compose`, `footage manifest`, `drafts review`, `credits compare`, and `workflow preflight` operate on local inputs.

The standalone CLI identifies itself as a standalone client. CapCut controls access to protected operations by account and client.

## Cookbook

Inspect a schema and validate a request file locally.

```bash
capcut-pp-cli tools list --schema capcut_template_search --json
capcut-pp-cli workflow preflight --tool capcut_template_search --input request.json --json
```

Resume a template search with the search ID from the first call. The default `templates find` waits for results.

```bash
capcut-pp-cli templates find 'Minimal vertical product showcase' --count 3 --wait=false --json
capcut-pp-cli templates status "$SEARCH_ID" --wait --json
```

Compare intentional selections from saved result files.

```bash
capcut-pp-cli shortlist compose --templates templates.json --materials materials.json --format markdown
capcut-pp-cli drafts review --before original.json --after revision.json --segment intro --json
capcut-pp-cli credits compare --input quotes.json --budget 500 --json
```

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
capcut-pp-cli oauth resource

# JSON for scripting and agents
capcut-pp-cli oauth resource --json
# Filter to specific fields by name
capcut-pp-cli oauth resource --json --select <field>[,<field>...]

# Dry run — show the request without sending
capcut-pp-cli oauth resource --dry-run

# Agent mode — JSON + compact + no prompts in one flag
capcut-pp-cli oauth resource --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - `--dry-run` reports the action the CLI would run
- **Read-only by default** - this CLI does not create, update, delete, publish, send, or mutate remote resources
- **Local workflows** - use saved JSON and media files to prepare or review your work
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Health Check

```bash
capcut-pp-cli doctor
```

Reports configuration and connectivity to CapCut's public OAuth metadata. Run `capcut-pp-cli account status --json` to verify protected account access.

## Configuration

Run `capcut-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/capcut-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\capcut-pp-cli\config.toml` on Windows; `--home`, `CAPCUT_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `CAPCUT_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `CAPCUT_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `capcut-pp-cli doctor` to check credentials
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Use `tools list` to inspect the remote catalog

---

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
