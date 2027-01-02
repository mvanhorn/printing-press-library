# adsb.lol CLI

**Keyless live aircraft tracking from the adsb.lol network, plus emergency sweeps, airport views and trace forensics.**

Look up live aircraft by point, hex, callsign, registration, type or squawk, and pull the military, LADD and PIA lists. Compound commands like emergencies, near-airport, notable, whois and flight-legs turn raw readsb JSON into answers. Data is open under ODbL 1.0.

Learn more at [adsb.lol](https://www.adsb.lol).

Created by [@mvanhorn](https://github.com/mvanhorn) (Matt Van Horn).

## Install

The recommended path installs both the `adsb-lol-pp-cli` binary and the `pp-adsb-lol` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install adsb-lol
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install adsb-lol --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install adsb-lol --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install adsb-lol --agent claude-code
npx -y @mvanhorn/printing-press-library install adsb-lol --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.11 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/cmd/adsb-lol-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/adsb-lol-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install adsb-lol --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-adsb-lol --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-adsb-lol --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install adsb-lol --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/adsb-lol-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/travel/adsb-lol/cmd/adsb-lol-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "adsb-lol": {
      "command": "adsb-lol-pp-mcp"
    }
  }
}
```

</details>

### Remote MCP over HTTP

`adsb-lol-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `ADSB_LOL_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `ADSB_LOL_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers.

```bash
export ADSB_LOL_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
adsb-lol-pp-mcp --transport http
```

Set `ADSB_LOL_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

No key is needed. This CLI uses the keyless tier: 500 requests per day per IP, plus short burst windows.

## Quick Start

```bash
# Check config without spending quota
adsb-lol-pp-cli doctor --dry-run

# Aircraft within 25 nm of Frankfurt (put negative coordinates after --, see Troubleshooting)
adsb-lol-pp-cli aircraft point 50.03 8.57 25 --agent --select ac.hex,ac.flight,ac.t,ac.alt_baro

# Any emergency squawks worldwide
adsb-lol-pp-cli emergencies --agent

# Live state plus recent track for one aircraft
adsb-lol-pp-cli whois a03235 --agent

```

## Unique Features

### Situational awareness
- **`emergencies`** — See every aircraft squawking 7500, 7600 or 7700 worldwide in one answer, with what each code means.

  _Reach for this when asked whether any aircraft is declaring an emergency right now._

  ```bash
  adsb-lol-pp-cli emergencies --agent
  ```
- **`near-airport`** — List traffic around an airport by ICAO code, with distance from the field and airborne or ground state.

  _Use when the question names an airport instead of coordinates._

  ```bash
  adsb-lol-pp-cli near-airport KJFK --radius 15 --agent
  ```
- **`notable`** — Find military, privacy-flagged, emergency or chosen-type aircraft near a location.

  _Use for regional OSINT sweeps without pulling every global list._

  ```bash
  adsb-lol-pp-cli notable --lat 38.9 --lon=-77.0 --radius 60 --agent
  ```

### Aircraft forensics
- **`whois`** — One aircraft's live state plus a readable summary of its recent track, from a hex, registration or callsign.

  _Use after any hit from another command to explain what that aircraft is and where it has been._

  ```bash
  adsb-lol-pp-cli whois a03235 --agent
  ```
- **`flight-legs`** — Break an aircraft's full-day trace into separate flights with times, endpoints, max altitude and distance.

  _Use to reconstruct where an airframe went today, leg by leg._

  ```bash
  adsb-lol-pp-cli flight-legs a03235 --agent
  ```

### Local history
- **`seen`** — Review which military, LADD and PIA airframes your synced snapshots recorded, and when each was last recorded.

  _Use for 'what flew by while I was away' questions after running adsb-lol-pp-cli sync --resources military,ladd,pia._

  ```bash
  adsb-lol-pp-cli seen --since 7d --agent
  ```

## Recipes

### Narrow a busy area

```bash
adsb-lol-pp-cli aircraft point 52.31 4.76 30 --agent --select ac.hex,ac.flight,ac.r,ac.t,ac.alt_baro
```

Point queries return dozens of fields per aircraft; select only what you need.

### Emergency sweep

```bash
adsb-lol-pp-cli emergencies --agent
```

One answer for 7500, 7600 and 7700 worldwide.

### Traffic at an airport

```bash
adsb-lol-pp-cli near-airport KSEA --radius 10 --agent
```

Resolves the airport and lists nearby aircraft with distance from the field.

### Where did it fly today

```bash
adsb-lol-pp-cli flight-legs a03235 --agent
```

Splits the full trace into legs.

## Usage

Run `adsb-lol-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data such as `data.db` |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `ADSB_LOL_CONFIG_DIR`, `ADSB_LOL_DATA_DIR`, `ADSB_LOL_STATE_DIR`, or `ADSB_LOL_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `ADSB_LOL_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export ADSB_LOL_HOME=/srv/adsb-lol
adsb-lol-pp-cli doctor
```

Under `ADSB_LOL_HOME=/srv/adsb-lol`, the four dirs resolve to `/srv/adsb-lol/config`, `/srv/adsb-lol/data`, `/srv/adsb-lol/state`, and `/srv/adsb-lol/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:ADSB_LOL_HOME = "C:\srv\adsb-lol"
adsb-lol-pp-cli doctor
```

Under `$env:ADSB_LOL_HOME = "C:\srv\adsb-lol"`, the four dirs resolve to `C:\srv\adsb-lol\config`, `C:\srv\adsb-lol\data`, `C:\srv\adsb-lol\state`, and `C:\srv\adsb-lol\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "adsb-lol": {
      "command": "adsb-lol-pp-mcp",
      "env": {
        "ADSB_LOL_HOME": "/srv/adsb-lol"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `ADSB_LOL_DATA_DIR` overrides an explicit `--home` for that kind. Use `ADSB_LOL_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `ADSB_LOL_HOME` does not move files back to platform defaults, and `doctor` cannot find files left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. Run `adsb-lol-pp-cli doctor --fail-on warn` to check path warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db`) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. The learn journal lives under `learn/` in the state directory. `adsb-lol-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `adsb-lol-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config is kept.
- **Run without a local copy:** set `ADSB_LOL_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `ADSB_LOL_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### aircraft

Manage aircraft

- **`adsb-lol-pp-cli aircraft callsign`** - Aircraft with specific callsign (JBU1942)
- **`adsb-lol-pp-cli aircraft closest`** - Returns the closest aircraft to a point described by the latitude and longitude within a radius up to 250nm.
- **`adsb-lol-pp-cli aircraft hex`** - Aircraft with specific transponder hex code (4CA87C)
- **`adsb-lol-pp-cli aircraft point`** - Returns aircraft located in a circle described by the latitude and longitude of its center and its radius.
- **`adsb-lol-pp-cli aircraft reg`** - Returns aircraft filtered by aircraft registration code.
- **`adsb-lol-pp-cli aircraft squawk`** - Returns aircraft filtered by "squawk" transponder code.
- **`adsb-lol-pp-cli aircraft type`** - Returns aircraft filtered by aircraft type designator code.

### airport

Manage airport

- **`adsb-lol-pp-cli airport <icao>`** - Data by https://github.com/vradarserver/standing-data/

### ladd

Manage ladd

- **`adsb-lol-pp-cli ladd`** - Aircraft on LADD (Limiting Aircraft Data Displayed)

### military

Manage military

- **`adsb-lol-pp-cli military`** - Returns all military registered aircraft.

### network

Manage network

- **`adsb-lol-pp-cli network`** - Information about your receiver and global stats

### pia

Manage pia

- **`adsb-lol-pp-cli pia`** - Aircraft with PIA addresses (Privacy ICAO Address)

### trace

Manage trace

- **`adsb-lol-pp-cli trace full`** - The complete stored trace for one aircraft, exactly as
readsb
writes it. Every point the aircraft reported for the day is returned; use
this for replay and analysis rather than for live positions. `icao_hex` is
the 24-bit ICAO address in 6 hex digits. Responds `404` when no trace was
recorded for that address.
- **`adsb-lol-pp-cli trace recent`** - The tail of one aircraft's trace: the most recent points only, in
the same readsb trace format
as `/1/trace/full/{icao_hex}`. Cheaper than the full trace when you only
need the current flight. `icao_hex` is the 24-bit ICAO address in 6 hex
digits. Responds `404` when no trace was recorded for that address.


### emergencies


- **`adsb-lol-pp-cli emergencies`** - See every aircraft squawking 7500, 7600 or 7700 worldwide in one answer, with what each code means.


### flight-legs


- **`adsb-lol-pp-cli flight-legs`** - Break an aircraft's full-day trace into separate flights with times, endpoints, max altitude and distance.


### near-airport


- **`adsb-lol-pp-cli near-airport`** - List traffic around an airport by ICAO code, with distance from the field and airborne or ground state.


### notable


- **`adsb-lol-pp-cli notable`** - Find military, privacy-flagged, emergency or chosen-type aircraft near a location.


### seen


- **`adsb-lol-pp-cli seen`** - Review which military, LADD and PIA airframes your synced snapshots recorded, and when each was last recorded.


### whois


- **`adsb-lol-pp-cli whois`** - One aircraft's live state plus a readable summary of its recent track, from a hex, registration or callsign.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`adsb-lol-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`adsb-lol-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`adsb-lol-pp-cli learnings list`** - Inspect taught rows
- **`adsb-lol-pp-cli learnings forget <query>`** - Undo a teach
- **`adsb-lol-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`adsb-lol-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`adsb-lol-pp-cli teach-pattern`** - Install a query/resource template up front
- **`adsb-lol-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `ADSB_LOL_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `adsb-lol-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
adsb-lol-pp-cli airport KJFK

# JSON for scripting and agents
adsb-lol-pp-cli airport KJFK --json
# Filter to specific fields by name
adsb-lol-pp-cli airport KJFK --json --select <field>[,<field>...]

# Dry run — show the request without sending
adsb-lol-pp-cli airport KJFK --dry-run

# Agent mode — JSON + compact + no prompts in one flag
adsb-lol-pp-cli airport KJFK --agent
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
adsb-lol-pp-cli doctor
```

Verifies configuration and connectivity to the API.

## Configuration

Run `adsb-lol-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/adsb-lol-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\adsb-lol-pp-cli\config.toml` on Windows; `--home`, `ADSB_LOL_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `ADSB_LOL_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `ADSB_LOL_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

## Data license and attribution

adsb.lol publishes its API and all of its data under the [Open Database License (ODbL 1.0)](https://opendatacommons.org/licenses/odbl/summary/). If you publish or share data you pulled with this CLI, credit "adsb.lol" and keep derived databases under ODbL. This CLI is not affiliated with adsb.lol.

Not for: booking flights or checking fares, airline timetables or gate information, or historical archives older than adsb.lol's stored trace window (use the adsb.lol globe_history releases).

## Troubleshooting
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Check the hex, registration, callsign or ICAO code, or confirm it with `whois` or `airport`

### API-specific
- **HTTP 429 rate limit exceeded** — Wait for the Retry-After seconds; the keyless burst windows reset within a minute, the daily window within 24 hours
- **Empty ac list for a callsign** — Callsigns must be exact (e.g. JBU1942); try the registration or hex instead
- **unknown shorthand flag: '7' in -73.78** — Negative coordinates look like flags; put them after --, e.g. adsb-lol-pp-cli aircraft point --json -- 40.64 -73.78 25

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**adsblol/api**](https://github.com/adsblol/api) — Python (85 stars)
- [**nearPlane**](https://github.com/stevenselcuk/nearPlane) — C++ (25 stars)
- [**ha_adsb_lol**](https://github.com/vingerha/ha_adsb_lol) — Python (19 stars)

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
