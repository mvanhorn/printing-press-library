---
name: pp-freelancer
description: "Read Freelancer.com from the command line: fresh postings, one posting in full, and how its bids arrived. Read only, no account. Trigger phrases: `new freelancer postings`, `freelancer.com projects`, `bids on a freelancer project`, `search freelancer jobs`."
author: "fellowship-dev"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - freelancer-pp-cli
    install:
      - kind: go
        bins: [freelancer-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/cmd/freelancer-pp-cli
---

# Freelancer.com — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `freelancer-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install freelancer --cli-only
   ```
2. Verify: `freelancer-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.12 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/cmd/freelancer-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

A read-only CLI and MCP server over the public Freelancer.com REST API. It finds postings as they appear, applies a pass rule in one call, shows bid timing on a posting and keeps a local SQLite copy for offline search. It sends GET requests only and needs no sign-in or token.

## When to Use This CLI

Use this CLI to read public Freelancer.com data: new postings, a posting's details, the bids on it, skills, categories and currencies. It cannot bid, message, post a project or change an account.

## Anti-triggers

Do not use this CLI for:
- Placing a bid, sending a message or posting a project: this CLI is read only.
- Anything about your own Freelancer account: those endpoints need a token and are not included.

## Unique Capabilities

### Reading the board as it moves
- **`fresh`** — List postings from the last N minutes, newest first, with age, bid count, average bid, budget and employer details, and keep only those that pass a rule: project type, budget range in USD, a share of the average bid, payment verified, bid count.

  _Use it to watch the board without a signed-in session; add --explain to see which check each posting failed._

  ```bash
  freelancer-pp-cli fresh --minutes 25 --type fixed --max-budget-usd 750 --payment-verified --json
  ```
- **`find`** — Search active postings by words, skills, language, type and budget with the same filters and output as fresh, without a time window.

  _Use it when the question is about a topic instead of a moment._

  ```bash
  freelancer-pp-cli find --query "wordpress" --type fixed --limit 5 --json
  ```
- **`project`** — Show one posting with its description, budget, bid count and average, the employer's country, reviews and payment verification, and whether only Preferred Freelancers may bid.

  _Use it to read a posting found by fresh or find before deciding anything._

  ```bash
  freelancer-pp-cli project 40883604 --json
  ```
- **`bids`** — List the bids on a posting with amount, minutes after posting and the bidder's reviews, plus average, median, lowest, highest, how many bids came in the first ten minutes and how many are sealed.

  _Use it to see how contested a posting already is._

  ```bash
  freelancer-pp-cli bids 40883604 --json
  ```

## Command Reference

**common** — Manage common

- `freelancer-pp-cli common list-countries` — List countries
- `freelancer-pp-cli common list-timezones` — List timezones

**contests** — Manage contests

- `freelancer-pp-cli contests` — Search contests that are open for entries

**projects** — Manage projects

- `freelancer-pp-cli projects get` — Get one project with its description, budget, bid statistics and employer
- `freelancer-pp-cli projects list-bids` — List the bids placed on a project
- `freelancer-pp-cli projects list-budgets` — List the standard budget ranges per currency and project type
- `freelancer-pp-cli projects list-categories` — List top-level work categories
- `freelancer-pp-cli projects list-currencies` — List currencies with their exchange rate to USD
- `freelancer-pp-cli projects list-jobs` — List skills (jobs), optionally by name, id or category
- `freelancer-pp-cli projects list-reviews` — List reviews given to users or left on projects
- `freelancer-pp-cli projects search-active` — Search projects that are open for bidding
- `freelancer-pp-cli projects search-jobs` — Search skills (jobs) by text

**users** — Manage users

- `freelancer-pp-cli users get` — Get a public user profile
- `freelancer-pp-cli users get-reputations` — Get reputation figures for one or more users
- `freelancer-pp-cli users search-freelancers` — Search the freelancer directory


**bids**


- `freelancer-pp-cli bids` — List the bids on a posting with amount, minutes after posting and the bidder's reviews, plus average, median, lowest, highest, how many bids came in the first ten minutes and how many are sealed.


**find**


- `freelancer-pp-cli find` — Search active postings by words, skills, language, type and budget with the same filters and output as fresh, without a time window.


**fresh**


- `freelancer-pp-cli fresh` — List postings from the last N minutes, newest first, with age, bid count, average bid, budget and employer details, and keep only those that pass a rule: project type, budget range in USD, a share of the average bid, payment verified, bid count.


**project**


- `freelancer-pp-cli project` — Show one posting with its description, budget, bid count and average, the employer's country, reviews and payment verification, and whether only Preferred Freelancers may bid.




### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
freelancer-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Recipes

### Postings that pass a rule

```bash
freelancer-pp-cli fresh --minutes 25 --type fixed --max-budget-usd 750 --avg-share 0.65 --share-min-usd 60 --share-max-usd 250 --payment-verified --json
```

Only passing postings come back; add --explain to see every posting with the checks it failed.

### Search offline

```bash
freelancer-pp-cli sync && freelancer-pp-cli search "laravel" --data-source local --json
```

Copy open projects and skills into SQLite, then search without the network.

## Auth Setup

No credential is needed. Every endpoint in this CLI answers without a token; endpoints that need one are left out.

Run `freelancer-pp-cli doctor` to verify setup.

## Agent Mode

Add `--agent` to any command. Expands to: `--json --compact --no-input --no-color`.

Global format flags share one contract on promoted, novel, sync, and `--deliver` paths:

- `--json` — one JSON document on stdout (sync progress events go to stderr)
- `--compact` — keep identity/status/timestamp fields; does not change the document vs stream shape
- `--csv` / `--plain` — tabular rows (collection envelopes unwrap to the row array). `--csv` prefixes `'` on a cell or header key that starts with `=`, `+`, `-`, `@`, tab, CR, or LF (fullwidth `＝＋－＠` too) so a spreadsheet does not run it as a formula; a plain signed number such as `-5` or `+2.5e3` is unchanged.
- `--quiet` — one identity value per row, no envelope

- **Pipeable** — JSON on stdout, errors on stderr
- **Filterable** — `--select` keeps a subset of fields. Dotted paths descend into nested structures; arrays traverse element-wise. Critical for keeping context small on verbose APIs:

  ```bash
  freelancer-pp-cli projects get mock-value --agent --select result,status
  ```
- **Previewable** — `--dry-run` shows the request without sending. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — sync/search commands can use the local SQLite store when available
- **Non-interactive** — never prompts, every input is a flag
- **Read-only** — do not use this CLI for create, update, delete, publish, comment, upvote, invite, order, send, or other mutating requests

### Response envelope

Commands that read from the local store or the API wrap output in a provenance envelope:

```json
{
  "meta": {"source": "live" | "local", "synced_at": "...", "reason": "..."},
  "results": <data>
}
```

Parse `.results` for data and `.meta.source` to know whether it's live or local. A human-readable `N results (live)` summary is printed to stderr only when stdout is a terminal AND no machine-format flag (`--json`, `--csv`, `--compact`, `--quiet`, `--plain`, `--select`) is set — piped/agent consumers and explicit-format runs get pure JSON on stdout.

On a single list page, `meta.count` is the response `count` when that field is a non-negative integer, and the collection total otherwise. When the response has both a page-size `count` and a separate total, `meta.count` stays the page size and `meta.total_count` is that total. `meta.total_count` stays unset when the response has only one of them.

## Paths and state

Agents should treat the CLI's path resolver as part of the runtime contract:

- Use `--home <dir>` for one invocation, or set `FREELANCER_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `FREELANCER_CONFIG_DIR`, `FREELANCER_DATA_DIR`, `FREELANCER_STATE_DIR`, `FREELANCER_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `FREELANCER_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains durable local data such as `data.db`. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Run `freelancer-pp-cli doctor --fail-on warn` to surface path warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

  ```json
  {
    "mcpServers": {
      "freelancer": {
        "command": "freelancer-pp-mcp",
        "env": {
          "FREELANCER_HOME": "/srv/freelancer"
        }
      }
    }
  }
  ```

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `FREELANCER_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `FREELANCER_HOME`, or `doctor` will not find files left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `FREELANCER_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `FREELANCER_DATA_SOURCE` sets the `--data-source` default.

## Automatic learning

This CLI journals every invocation and learns from it: `recall` returns stored answers, playbooks, and auto-derived candidates; `teach` records your final answer. Pass the user's question to `freelancer-pp-cli recall --agent` before discovery as an argv or MCP argument, never spliced into shell text, and `teach` the answer afterward.

Read [references/automatic-learning.md](references/automatic-learning.md) before you act on a `recall` response, run `teach`, `teach-playbook`, `playbook amend`, or `learnings confirm`/`reject`, or answer a question about this CLI's learnings. It holds the recall envelope, the decision tree, warning meanings, the teach and playbook contracts, and PII rules. If the file is missing, `freelancer-pp-cli agent-context` carries the core rules under `learn_protocol`.

Disable with `--no-learn` on one command or `FREELANCER_NO_LEARN=true` for the environment.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
freelancer-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
freelancer-pp-cli feedback --stdin < notes.txt
freelancer-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `FREELANCER_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `FREELANCER_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Three sinks are supported:

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
freelancer-pp-cli profile save briefing --json
freelancer-pp-cli --profile briefing projects get mock-value
freelancer-pp-cli profile list --json
freelancer-pp-cli profile show briefing
freelancer-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 5 | API error (upstream issue) |
| 7 | Rate limited or blocked by a firewall or bot challenge (back off; do not retry immediately) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `freelancer-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/cmd/freelancer-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add freelancer-pp-mcp -- freelancer-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `freelancer-pp-mcp --transport http` requires `FREELANCER_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `FREELANCER_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). Behind a same-machine reverse proxy (Tailscale Funnel, cloudflared), list its public hostnames in `FREELANCER_MCP_HTTP_ALLOWED_HOSTS` (comma-separated bare hostnames) or every proxied request gets `403 invalid Host header`. `FREELANCER_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which freelancer-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   freelancer-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `freelancer-pp-cli <command> --help`.
