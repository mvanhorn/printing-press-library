# Mealie CLI

**Manage a Mealie library from a terminal or an agent: recipes, meal plans, shopping lists and administration**

Covers the whole Mealie API, and everyday commands take names instead of IDs. tonight, scale, rediscover and dupes answer questions the web app makes you click through.

Learn more at [Mealie](https://mealie.io).

Created by [@aaronkyriesenbach](https://github.com/aaronkyriesenbach) (Aaron Ky-Riesenbach).

## Install

The recommended path installs both the `mealie-pp-cli` binary and the `pp-mealie` agent skill (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, and other agents supported by the upstream [`skills`](https://github.com/vercel-labs/skills) CLI) in one shot:

```bash
npx -y @mvanhorn/printing-press-library install mealie
```

For CLI only (no skill):

```bash
npx -y @mvanhorn/printing-press-library install mealie --cli-only
```

For skill only — installs the skill into the same agents as the default command above, but skips the CLI binary (use this to update or reinstall just the skill):

```bash
npx -y @mvanhorn/printing-press-library install mealie --skill-only
```

To constrain the skill install to one or more specific agents (repeatable — agent names match the [`skills`](https://github.com/vercel-labs/skills) CLI):

```bash
npx -y @mvanhorn/printing-press-library install mealie --agent claude-code
npx -y @mvanhorn/printing-press-library install mealie --agent claude-code --agent codex
```

### Without Node (Go fallback)

If `npx` isn't available (no Node, offline), install the CLI directly via Go (requires Go 1.26.12 or newer):

```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/cmd/mealie-pp-cli@latest
```

This installs the CLI only — no skill.

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/mealie-current). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

<!-- pp-hermes-install-anchor -->
## Install for Hermes

Install the CLI binary first. The installer writes binaries to a per-user managed bin directory by default: `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows.

```bash
npx -y @mvanhorn/printing-press-library install mealie --cli-only
```

Then install the focused Hermes skill.

From the Hermes CLI:

```bash
hermes skills install mvanhorn/printing-press-library/cli-skills/pp-mealie --force
```

Inside a Hermes chat session:

```bash
/skills install mvanhorn/printing-press-library/cli-skills/pp-mealie --force
```

Restart the Hermes session or gateway if the newly installed skill is not visible immediately.

## Install for OpenClaw
Install both the CLI binary and the focused OpenClaw skill. The installer defaults binaries to a per-user bin directory (`$HOME/.local/bin` on macOS/Linux, `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows):

```bash
npx -y @mvanhorn/printing-press-library install mealie --agent openclaw
```

Restart the OpenClaw session or gateway if the newly installed skill is not visible immediately.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/mvanhorn/printing-press-library/releases/tag/mealie-current).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `MEALIE_API_TOKEN` and `MEALIE_BASE_URL` (your Mealie origin) when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/cmd/mealie-pp-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS, `%APPDATA%\Claude\claude_desktop_config.json` on Windows):

```json
{
  "mcpServers": {
    "mealie": {
      "command": "mealie-pp-mcp",
      "env": {
        "MEALIE_BASE_URL": "https://recipes.example.com",
        "MEALIE_API_TOKEN": "<your-key>"
      }
    }
  }
}
```

</details>

### Remote MCP over HTTP

`mealie-pp-mcp --transport http` (or `PP_MCP_TRANSPORT=http`) serves streamable HTTP at `http://127.0.0.1:7777/mcp`. It refuses to start until `MEALIE_MCP_HTTP_TOKEN` is set to at least 32 characters, and every request must send `Authorization: Bearer <token>`. The command below prints 64 hex characters and meets that minimum. Plain HTTP is allowed only on a loopback `--addr`; any other bind, including `:7777` (every interface), also needs `--tls-cert` and `--tls-key`. Requests with no `Origin` header are accepted, as are loopback origins (`localhost`, `127.0.0.1`, or `[::1]`, any port). Any other `Origin` is refused unless it is listed in `MEALIE_MCP_HTTP_ALLOWED_ORIGINS`, a comma-separated list of `scheme://host[:port]` values with no path. That list is not a CORS policy; the server does not emit CORS headers. A reverse proxy on the same machine (Tailscale Funnel, cloudflared) forwards its public `Host` to the loopback listener; list those hostnames in `MEALIE_MCP_HTTP_ALLOWED_HOSTS` (comma-separated bare hostnames, no scheme or port) or every proxied request gets `403 invalid Host header`. Loopback hosts are always accepted.

```bash
export MEALIE_MCP_HTTP_TOKEN="$(openssl rand -hex 32)"
mealie-pp-mcp --transport http
```

Set `MEALIE_MCP_READ_ONLY=1` (exactly `1`) to drop mirrored commands that are not marked read-only and make the raw execute tool refuse state-changing calls. Commands marked local-write, which write only this CLI's own learn store, stay available.

## Authentication

Create a long-lived API token in Mealie under your profile's API Tokens page. Set `MEALIE_BASE_URL` to your Mealie origin without `/api` (default `http://localhost:9925`), then export `MEALIE_API_TOKEN` or pipe the token into `mealie-pp-cli auth set-token` to store it.

## Quick Start

```bash
# Confirm the install; run 'doctor' on its own to check your server and token
mealie-pp-cli doctor --dry-run


# Mirror your library locally
mealie-pp-cli sync


# See what is planned
mealie-pp-cli plan week


# Get tonight's ingredients and steps
mealie-pp-cli tonight

```

## Unique Features

### Library upkeep

- **`recipes ingest`** — Import a recipe from a URL once, with ingredients parsed and tags applied.

  _Use it when saving a recipe found online._

  ```bash
  mealie-pp-cli recipes ingest https://example.com/lasagne --tag Dinner --agent
  ```
- **`dupes`** — Find foods, units, tags, categories, kitchen tools and recipes that look like duplicates.

  _Use it before merging foods or units._

  ```bash
  mealie-pp-cli dupes --agent
  ```
- **`unparsed`** — List recipes whose ingredients are not linked to foods yet.

  _Use it to drive an ingredient cleanup._

  ```bash
  mealie-pp-cli unparsed --agent
  ```

### Cooking

- **`tonight`** — See what is planned today with ingredients and steps in one view.

  _Use it to answer what is for dinner._

  ```bash
  mealie-pp-cli tonight --agent
  ```
- **`scale`** — Scale a recipe to any number of servings; use --factor when it records none. Lines without quantities stay unchanged.

  _Use it when cooking for a different number of people._

  ```bash
  mealie-pp-cli scale lasagne --servings 6 --agent
  ```
- **`made`** — Record that a recipe was cooked, by name, with an optional note.

  _Use it after a meal to keep history accurate. The --dry-run in the example only previews._

  ```bash
  mealie-pp-cli made lasagne --note "extra basil" --dry-run
  ```

### Planning

- **`rediscover`** — Surface good recipes you have not planned or cooked lately.

  _Use it when planning a week without repeats._

  ```bash
  mealie-pp-cli rediscover --weeks 6 --agent
  ```

### Administration

- **`backup`** — Create a server backup, download it and prune old local copies. Requires an admin token.

  _Use it for scheduled off-server backups. The --dry-run in the example only previews._

  ```bash
  mealie-pp-cli backup --output ./backups --keep 7 --dry-run
  ```

## Usage

Run `mealie-pp-cli --help` for the full command reference and flag list.

## Paths & environment variables

This CLI separates local files into four path kinds:

| Kind | Contents |
|------|----------|
| `config` | User-editable settings such as `config.toml` and saved profiles |
| `data` | Durable local data: `credentials.toml`, `data.db`, cookies, browser-session proof files, and other auth sidecars |
| `state` | Runtime state such as persisted queries, jobs, and `teach.log` |
| `cache` | Regenerable HTTP/cache files |

Each kind resolves independently. The ladder is:

1. Per-kind env var: `MEALIE_CONFIG_DIR`, `MEALIE_DATA_DIR`, `MEALIE_STATE_DIR`, or `MEALIE_CACHE_DIR`
2. `--home <dir>` for this invocation
3. `MEALIE_HOME` for a flat relocated root
4. XDG env vars: `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`
5. Platform defaults matching existing installs

For containers and agent sandboxes, prefer a single relocated root:

```bash
export MEALIE_HOME=/srv/mealie
mealie-pp-cli doctor
```

Under `MEALIE_HOME=/srv/mealie`, the four dirs resolve to `/srv/mealie/config`, `/srv/mealie/data`, `/srv/mealie/state`, and `/srv/mealie/cache`.

On Windows, set the same variable in PowerShell:

```powershell
$env:MEALIE_HOME = "C:\srv\mealie"
mealie-pp-cli doctor
```

Under `$env:MEALIE_HOME = "C:\srv\mealie"`, the four dirs resolve to `C:\srv\mealie\config`, `C:\srv\mealie\data`, `C:\srv\mealie\state`, and `C:\srv\mealie\cache`.

MCP servers do not receive CLI flags from the host. Put relocation in the host `env` block:

```json
{
  "mcpServers": {
    "mealie": {
      "command": "mealie-pp-mcp",
      "env": {
        "MEALIE_HOME": "/srv/mealie"
      }
    }
  }
}
```

Precedence matters in fleets: an ambient per-kind variable such as `MEALIE_DATA_DIR` overrides an explicit `--home` for that kind. Use `MEALIE_HOME` or the per-kind variables for durable fleet relocation; treat `--home` as the weaker per-invocation lever.

Relocation is one-way. Unsetting `MEALIE_HOME` does not move files back to platform defaults, and `doctor` cannot find credentials left under a former root. Move the files manually before unsetting relocation variables.

Existing installs keep working because the platform-default rung matches the legacy layout. On the first auth write, stored secrets leave `config.toml` and are consolidated into `credentials.toml` under the data directory. Run `mealie-pp-cli doctor --fail-on warn` to check path and credential-location warnings in automation.

### Local data

Reads are saved locally by default: in `--data-source auto` mode every successful read is also written to the SQLite store (`data.db`, or `data-<hash>.db` per credential) in the data directory. GET responses are cached for five minutes under `http/` in the cache directory. Credentials live in `credentials.toml` in the data directory. The learn journal lives under `learn/` in the state directory. `mealie-pp-cli doctor` prints the resolved paths, every store file, and the response-cache size.

None of it is encrypted. New files are created owner-only; beyond that the data relies on OS account permissions and full-disk encryption (FileVault, BitLocker, LUKS).

- **Erase it:** `mealie-pp-cli local-data purge` lists the store files, response cache, and learn journal it would delete; add `--yes` to delete them, or `--only store|cache|journal` to narrow it. Config and credentials are kept.
- **Run without a local copy:** set `MEALIE_NO_LOCAL_DATA=1`. Reads go to the API (`--data-source live`; `--data-source local` still reads an existing store), the response cache is off (`--no-cache`), nothing new is written to the store, and `sync` and `workflow archive` refuse to run. Set it in an MCP host's `env` block and every command the server runs inherits it.
- **Choose the read source without flags:** `MEALIE_DATA_SOURCE=auto|live|local` sets the `--data-source` default; an explicit flag wins.

## Commands

### Everyday commands

These take names instead of IDs. Writes run immediately; `--dry-run` only reports which command would run.

- **`shopping add <item>`** - add free text to a shopping list
- **`shopping check <item>...`** - check off items (`--undo` to uncheck)
- **`shopping clear-checked`** - delete checked items from a list
- **`plan add <recipe>`** - plan a meal (`--date`, `--type`)
- **`plan week`** - the plan day by day, including empty days
- **`plan shopping-list`** - preview merged ingredients; `--list` adds them to a list
- **`cook --have <food>`** - suggestions from what you have
- **`recipes untagged`** - recipes missing a tag, category or image
- **`recipes organize <recipe>`** - add tags, categories or tools (`--create` for new ones)
- **`recipes note <recipe> --text <note>`** - append a note
- **`recipes parse-ingredients <recipe>`** - preview parsing; `--apply` saves

### admin-ai

Manage admin ai

- **`mealie-pp-cli admin-ai create-provider`** - Add an AI provider to a group
- **`mealie-pp-cli admin-ai delete-provider`** - Delete a group's AI provider
- **`mealie-pp-cli admin-ai get-provider`** - Get a group's AI provider
- **`mealie-pp-cli admin-ai prompts`** - List a group's AI prompts
- **`mealie-pp-cli admin-ai reset-prompt`** - Reset a prompt to the default
- **`mealie-pp-cli admin-ai update-prompt`** - Append to or override a prompt. The group-wide instructions (`global`) can only be appended.
- **`mealie-pp-cli admin-ai update-provider`** - Update a group's AI provider

### admin-backups

Manage admin backups

- **`mealie-pp-cli admin-backups create`** - Create a backup
- **`mealie-pp-cli admin-backups delete`** - Delete a backup
- **`mealie-pp-cli admin-backups get`** - Returns a token to download a file
- **`mealie-pp-cli admin-backups list`** - List backups
- **`mealie-pp-cli admin-backups restore`** - Restore the server from a backup
- **`mealie-pp-cli admin-backups upload`** - Upload a .zip File to later be imported into Mealie

### admin-groups

Manage admin groups

- **`mealie-pp-cli admin-groups create`** - Create a group (admin)
- **`mealie-pp-cli admin-groups delete`** - Delete a group (admin)
- **`mealie-pp-cli admin-groups get`** - Get a group (admin)
- **`mealie-pp-cli admin-groups list`** - List groups (admin)
- **`mealie-pp-cli admin-groups update`** - Update a group (admin)

### admin-households

Manage admin households

- **`mealie-pp-cli admin-households create`** - Create a household (admin)
- **`mealie-pp-cli admin-households delete`** - Delete a household (admin)
- **`mealie-pp-cli admin-households get`** - Get a household (admin)
- **`mealie-pp-cli admin-households list`** - List households (admin)
- **`mealie-pp-cli admin-households update`** - Update a household (admin)

### admin-maintenance

Manage admin maintenance

- **`mealie-pp-cli admin-maintenance clean-images`** - Purges all the images from the filesystem that aren't .webp
- **`mealie-pp-cli admin-maintenance clean-recipe-folders`** - Deletes all the recipe folders that don't have names that are valid UUIDs
- **`mealie-pp-cli admin-maintenance clean-temp`** - Delete temporary files
- **`mealie-pp-cli admin-maintenance storage`** - Show storage details
- **`mealie-pp-cli admin-maintenance summary`** - Get the maintenance summary

### admin-system

Manage admin system

- **`mealie-pp-cli admin-system about`** - Get general application information
- **`mealie-pp-cli admin-system check`** - Check server configuration
- **`mealie-pp-cli admin-system debug-ai`** - Debug an AI provider
- **`mealie-pp-cli admin-system email-check`** - Get general application information
- **`mealie-pp-cli admin-system email-test`** - Send a test email
- **`mealie-pp-cli admin-system statistics`** - Show server statistics

### admin-users

Manage admin users

- **`mealie-pp-cli admin-users create`** - Create an user (admin)
- **`mealie-pp-cli admin-users delete`** - Delete an user (admin)
- **`mealie-pp-cli admin-users get`** - Get an user (admin)
- **`mealie-pp-cli admin-users list`** - List users (admin)
- **`mealie-pp-cli admin-users reset-token`** - Generates a reset token and returns it. This is an authenticated endpoint
- **`mealie-pp-cli admin-users unlock`** - Unlock locked users
- **`mealie-pp-cli admin-users update`** - Update an user (admin)

### ai-prompts

Manage ai prompts

- **`mealie-pp-cli ai-prompts list`** - List AI prompts
- **`mealie-pp-cli ai-prompts reset`** - Reset an AI prompt to its default
- **`mealie-pp-cli ai-prompts update`** - Append to or override a prompt. The group-wide instructions (`global`) can only be appended.

### ai-providers

Manage ai providers

- **`mealie-pp-cli ai-providers create`** - Add an AI provider
- **`mealie-pp-cli ai-providers delete`** - Delete an AI provider
- **`mealie-pp-cli ai-providers get`** - Get an AI provider
- **`mealie-pp-cli ai-providers set-settings`** - Update AI provider settings
- **`mealie-pp-cli ai-providers settings`** - Show AI provider settings
- **`mealie-pp-cli ai-providers test`** - Test connectivity for a provider configuration before it has been saved.
- **`mealie-pp-cli ai-providers test-saved`** - Test connectivity for an already-saved provider.

Accepts optional unsaved edits to test against instead of what's in the database - e.g.
while editing a provider, the caller may have changed the model/base_url but left the API
key blank (meaning "keep the existing one"), so a plain "unsaved" test can't be used since
it has no way to supply that key. The saved key and header/param values are only used while
the base URL is unchanged; otherwise the caller must supply new ones.
- **`mealie-pp-cli ai-providers update`** - Update an AI provider

### api-tokens

Manage api tokens

- **`mealie-pp-cli api-tokens tokens-create`** - Create api_token in the Database
- **`mealie-pp-cli api-tokens tokens-delete`** - Delete api_token from the Database

### app

Manage app

- **`mealie-pp-cli app get`** - Get general application information
- **`mealie-pp-cli app logo`** - Get's the custom branding logo, if configured
- **`mealie-pp-cli app startup-info`** - returns helpful startup information
- **`mealie-pp-cli app theme`** - Get's the current theme settings

### categories

Manage categories

- **`mealie-pp-cli categories by-slug`** - Returns a category object with the associated recieps relating to the category
- **`mealie-pp-cli categories create`** - Creates a Category in the database
- **`mealie-pp-cli categories delete`** - Removes a recipe category from the database. Deleting a
category does not impact a recipe. The category will be removed
from any recipes that contain it
- **`mealie-pp-cli categories empty`** - Returns a list of categories that do not contain any recipes
- **`mealie-pp-cli categories get`** - Get a category
- **`mealie-pp-cli categories list`** - Returns a list of available categories in the database
- **`mealie-pp-cli categories merge`** - Merges the from_id category into the to_id category, then deletes from_id.
- **`mealie-pp-cli categories update`** - Updates an existing Category in the database

### comments

Manage comments

- **`mealie-pp-cli comments create`** - Create a comment
- **`mealie-pp-cli comments delete`** - Delete a comment
- **`mealie-pp-cli comments get`** - Get a comment
- **`mealie-pp-cli comments list`** - List comments
- **`mealie-pp-cli comments update`** - Update a comment

### cookbooks

Manage cookbooks

- **`mealie-pp-cli cookbooks create`** - Create a cookbook
- **`mealie-pp-cli cookbooks delete`** - Delete a cookbook
- **`mealie-pp-cli cookbooks get`** - Get a cookbook
- **`mealie-pp-cli cookbooks list`** - List cookbooks
- **`mealie-pp-cli cookbooks pdf`** - Download a cookbook as PDF
- **`mealie-pp-cli cookbooks update`** - Update a cookbook
- **`mealie-pp-cli cookbooks update-many`** - Update several cookbooks

### explore

Manage explore

- **`mealie-pp-cli explore categories`** - List a public group's categories
- **`mealie-pp-cli explore category`** - Get a public category
- **`mealie-pp-cli explore cookbook`** - Get a public cookbook
- **`mealie-pp-cli explore cookbooks`** - List a public group's cookbooks
- **`mealie-pp-cli explore food`** - Get a public food
- **`mealie-pp-cli explore foods`** - List a public group's foods
- **`mealie-pp-cli explore household`** - Get a public household
- **`mealie-pp-cli explore households`** - List a public group's households
- **`mealie-pp-cli explore label`** - Get a public label
- **`mealie-pp-cli explore labels`** - List a public group's labels
- **`mealie-pp-cli explore recipe`** - Get a public recipe
- **`mealie-pp-cli explore recipes`** - List a public group's recipes
- **`mealie-pp-cli explore suggest`** - Suggest public recipes
- **`mealie-pp-cli explore tag`** - Get a public tag
- **`mealie-pp-cli explore tags`** - List a public group's tags
- **`mealie-pp-cli explore tool`** - Get a public kitchen tool
- **`mealie-pp-cli explore tools`** - List a public group's kitchen tools

### foods

Manage foods

- **`mealie-pp-cli foods create`** - Create a food
- **`mealie-pp-cli foods delete`** - Delete a food
- **`mealie-pp-cli foods empty`** - Returns a list of foods that are not used by any recipe
- **`mealie-pp-cli foods get`** - Get a food
- **`mealie-pp-cli foods list`** - List foods
- **`mealie-pp-cli foods merge`** - Merge one food into another
- **`mealie-pp-cli foods update`** - Update a food

### groups

Manage groups

- **`mealie-pp-cli groups household`** - Get a household in your group
- **`mealie-pp-cli groups households`** - List households in your group
- **`mealie-pp-cli groups member`** - Returns a single user belonging to the current group
- **`mealie-pp-cli groups members`** - Returns all users belonging to the current group
- **`mealie-pp-cli groups mine`** - Returns the Group Data for the Current User
- **`mealie-pp-cli groups preferences`** - Show group preferences
- **`mealie-pp-cli groups seed-foods`** - Seed the standard food list
- **`mealie-pp-cli groups seed-units`** - Seed the standard unit list
- **`mealie-pp-cli groups set-preferences`** - Update group preferences
- **`mealie-pp-cli groups storage`** - Show group storage use

### households

Manage households

- **`mealie-pp-cli households members`** - Returns all users belonging to the current household
- **`mealie-pp-cli households mine`** - Returns the Household Data for the Current User
- **`mealie-pp-cli households preferences`** - Show household preferences
- **`mealie-pp-cli households recipe`** - Returns recipe data for the current household
- **`mealie-pp-cli households set-permissions`** - Set a member's permissions
- **`mealie-pp-cli households set-preferences`** - Update household preferences
- **`mealie-pp-cli households statistics`** - Show household statistics

### invitations

Manage invitations

- **`mealie-pp-cli invitations create`** - Create a household invitation
- **`mealie-pp-cli invitations email`** - Email a household invitation
- **`mealie-pp-cli invitations list`** - List household invitations

### labels

Manage labels

- **`mealie-pp-cli labels create`** - Create a label
- **`mealie-pp-cli labels delete`** - Delete a label
- **`mealie-pp-cli labels empty`** - Returns a list of labels that are not used by any food or shopping list item
- **`mealie-pp-cli labels get`** - Get a label
- **`mealie-pp-cli labels list`** - List labels
- **`mealie-pp-cli labels merge`** - Merges the from_id label into the to_id label, then deletes from_id.
- **`mealie-pp-cli labels update`** - Update a label

### meal-plan-ical

Manage meal plan ical

- **`mealie-pp-cli meal-plan-ical create`** - Enables the meal plan iCal feed, replacing any existing token so old feed URLs stop working
- **`mealie-pp-cli meal-plan-ical delete`** - Delete the meal plan calendar feed token
- **`mealie-pp-cli meal-plan-ical feed`** - Public iCal feed of the household's meal plan. No authentication is required;
access is controlled by the secret token in the URL.
- **`mealie-pp-cli meal-plan-ical token`** - Returns the token for the household's meal plan iCal feed, or null if the feed is disabled

### meal-plan-rules

Manage meal plan rules

- **`mealie-pp-cli meal-plan-rules create`** - Create a meal plan rule
- **`mealie-pp-cli meal-plan-rules delete`** - Delete a meal plan rule
- **`mealie-pp-cli meal-plan-rules get`** - Get a meal plan rule
- **`mealie-pp-cli meal-plan-rules list`** - List meal plan rules
- **`mealie-pp-cli meal-plan-rules update`** - Update a meal plan rule

### meal-plans

Manage meal plans

- **`mealie-pp-cli meal-plans create`** - Create a meal plan entry
- **`mealie-pp-cli meal-plans delete`** - Delete a meal plan entry
- **`mealie-pp-cli meal-plans get`** - Get a meal plan entry
- **`mealie-pp-cli meal-plans list`** - List meal plan entries
- **`mealie-pp-cli meal-plans random`** - `create_random_meal` is a route that provides the randomized functionality for meal planners.
It operates by following the rules set out in the household's meal plan settings. If no settings
are set, it will return any random meal.

Refer to the meal plan settings routes for more information on how rules can be applied
to the random meal selector.
- **`mealie-pp-cli meal-plans reorder`** - Reorder meal plan entries
- **`mealie-pp-cli meal-plans today`** - List today's planned meals
- **`mealie-pp-cli meal-plans update`** - Update a meal plan entry

### mealie-auth

Manage mealie auth

- **`mealie-pp-cli mealie-auth logout`** - Log out the current session
- **`mealie-pp-cli mealie-auth oauth-callback`** - Handle the OIDC callback
- **`mealie-pp-cli mealie-auth oauth-login`** - Start an OIDC login
- **`mealie-pp-cli mealie-auth oauth-native-config`** - Return the parameters a native client needs to build its own OIDC authorization request.
- **`mealie-pp-cli mealie-auth oauth-native-token`** - Exchange a native client's authorization code for a Mealie token.

The native client owns PKCE and state, so the exchange happens server-side without a browser
session cookie. This lets passkey-capable system-browser logins (e.g. Pocket ID) work, which
the cookie-coupled web callback cannot support.
- **`mealie-pp-cli mealie-auth refresh`** - Exchange a valid session token for a fresh one.

The new token carries over the remember-me choice recorded on the old one, so refreshing doesn't
downgrade a remembered session to one that dies with the browser.
- **`mealie-pp-cli mealie-auth reverse-proxy`** - Authenticate a user using a username forwarded by a trusted reverse proxy header
- **`mealie-pp-cli mealie-auth token`** - Exchange a username and password for an access token

### media

Manage media

- **`mealie-pp-cli media recipe-asset`** - Download a recipe asset
- **`mealie-pp-cli media recipe-image`** - Takes in a recipe id, returns the static image. This route is proxied in the docker image
and should not hit the API in production
- **`mealie-pp-cli media timeline-image`** - Takes in a recipe id and event timeline id, returns the static image. This route is proxied in the docker image
and should not hit the API in production
- **`mealie-pp-cli media user-image`** - Takes in a recipe slug, returns the static image. This route is proxied in the docker image
and should not hit the API in production
- **`mealie-pp-cli media validation-text`** - Fetch the media validation file

### migrations

Manage migrations

- **`mealie-pp-cli migrations`** - Import recipes from another app

### notifications

Manage notifications

- **`mealie-pp-cli notifications create`** - Create an event notification
- **`mealie-pp-cli notifications delete`** - Delete an event notification
- **`mealie-pp-cli notifications get`** - Get an event notification
- **`mealie-pp-cli notifications list`** - List event notifications
- **`mealie-pp-cli notifications test`** - Send a test event notification
- **`mealie-pp-cli notifications update`** - Update an event notification

### parser

Manage parser

- **`mealie-pp-cli parser ingredient`** - Parse one ingredient line
- **`mealie-pp-cli parser ingredients`** - Parse several ingredient lines

### recipe-actions

Manage recipe actions

- **`mealie-pp-cli recipe-actions create`** - Create a recipe action
- **`mealie-pp-cli recipe-actions delete`** - Delete a recipe action
- **`mealie-pp-cli recipe-actions get`** - Get a recipe action
- **`mealie-pp-cli recipe-actions list`** - List recipe actions
- **`mealie-pp-cli recipe-actions trigger`** - Trigger a recipe action for a recipe
- **`mealie-pp-cli recipe-actions update`** - Update a recipe action

### recipe-assets

Manage recipe assets

- **`mealie-pp-cli recipe-assets fetch`** - Download an image from a URL and store it as a recipe asset.
- **`mealie-pp-cli recipe-assets upload`** - Upload a file to store as a recipe asset

### recipe-bulk

Manage recipe bulk

- **`mealie-pp-cli recipe-bulk categorize`** - Categorize many recipes
- **`mealie-pp-cli recipe-bulk delete`** - Delete many recipes
- **`mealie-pp-cli recipe-bulk download`** - Returns a token to download a file
- **`mealie-pp-cli recipe-bulk export`** - Export many recipes
- **`mealie-pp-cli recipe-bulk exports`** - List bulk exports
- **`mealie-pp-cli recipe-bulk purge-exports`** - Remove all exports data, including items on disk without database entry
- **`mealie-pp-cli recipe-bulk settings`** - Change settings on many recipes
- **`mealie-pp-cli recipe-bulk tag`** - Tag many recipes

### recipe-exports

Manage recipe exports

- **`mealie-pp-cli recipe-exports formats`** - List recipe export formats
- **`mealie-pp-cli recipe-exports get`** - ## Parameters
`template_name`: The name of the template to use to use in the exports listed. Template type will automatically
be set on the backend. Because of this, it's important that your templates have unique names. See available
names and formats in the /api/recipes/exports endpoint.
- **`mealie-pp-cli recipe-exports pdf`** - Export one recipe as PDF

### recipe-images

Manage recipe images

- **`mealie-pp-cli recipe-images delete`** - Delete a recipe image
- **`mealie-pp-cli recipe-images fetch`** - Set a recipe image from a URL
- **`mealie-pp-cli recipe-images upload`** - Upload a recipe image

### recipes

Manage recipes

- **`mealie-pp-cli recipes comments`** - Get all comments for a recipe
- **`mealie-pp-cli recipes create`** - Takes in a JSON string and loads data into the database as a new entry
- **`mealie-pp-cli recipes delete`** - Deletes a recipe by slug
- **`mealie-pp-cli recipes duplicate`** - Duplicates a recipe with a new custom name if given
- **`mealie-pp-cli recipes get`** - Takes in a recipe's slug or id and returns all data for a recipe
- **`mealie-pp-cli recipes import-ai`** - Create a recipe from any combination of content (HTML, JSON, or text), images, a URL, and
uploaded documents (PDF, Word, ODT, Markdown, plain text, RTF, or HTML), using AI.
Optionally specify a language for it to translate the recipe to.
- **`mealie-pp-cli recipes import-ai-stream`** - Create a recipe from any combination of content (HTML, JSON, or text), images, a URL, and
uploaded documents, using AI, streaming progress via SSE
- **`mealie-pp-cli recipes import-data`** - Takes in raw HTML or a https://schema.org/Recipe object as a JSON string and parses it like a URL.

A complete recipe exported from Mealie (the JSON from an export zip, or the recipe as
returned by the API) is imported with its full structure instead of being parsed as
schema.org.
- **`mealie-pp-cli recipes import-data-stream`** - Takes in raw HTML or a https://schema.org/Recipe object as a JSON string and parses it like a URL,
streaming progress via SSE.

A complete recipe exported from Mealie (the JSON from an export zip, or the recipe as
returned by the API) is imported with its full structure instead of being parsed as
schema.org.
- **`mealie-pp-cli recipes import-url`** - Takes in a URL and attempts to scrape data and load it into the database
- **`mealie-pp-cli recipes import-url-stream`** - Takes in a URL and attempts to scrape data and load it into the database,
streaming progress via SSE
- **`mealie-pp-cli recipes import-urls`** - Takes in a URL and attempts to scrape data and load it into the database
- **`mealie-pp-cli recipes import-zip`** - Import a recipe from a zip archive
- **`mealie-pp-cli recipes last-made`** - Update a recipe's last made timestamp
- **`mealie-pp-cli recipes list`** - List recipes
- **`mealie-pp-cli recipes patch`** - Updates a recipe by existing slug and data.
- **`mealie-pp-cli recipes patch-many`** - Patch several recipes
- **`mealie-pp-cli recipes suggest`** - Suggest recipes from foods and tools on hand
- **`mealie-pp-cli recipes test-scrape`** - Test what the scraper reads from a URL
- **`mealie-pp-cli recipes update`** - Updates a recipe by existing slug and data.
- **`mealie-pp-cli recipes update-many`** - Replace several recipes

### reports

Manage reports

- **`mealie-pp-cli reports delete`** - Delete a report
- **`mealie-pp-cli reports get`** - Get a report
- **`mealie-pp-cli reports list`** - List reports

### shared-links

Manage shared links

- **`mealie-pp-cli shared-links create`** - Create a recipe share link
- **`mealie-pp-cli shared-links delete`** - Delete a recipe share link
- **`mealie-pp-cli shared-links get`** - Get a recipe share link
- **`mealie-pp-cli shared-links list`** - List recipe share links
- **`mealie-pp-cli shared-links view`** - View a shared recipe
- **`mealie-pp-cli shared-links view-zip`** - Get a recipe and its original image as a Zip file

### shopping-items

Manage shopping items

- **`mealie-pp-cli shopping-items create`** - Create a shopping list item
- **`mealie-pp-cli shopping-items create-many`** - Create several shopping list items
- **`mealie-pp-cli shopping-items delete`** - Delete a shopping list item
- **`mealie-pp-cli shopping-items delete-many`** - Delete several shopping list items
- **`mealie-pp-cli shopping-items get`** - Get a shopping list item
- **`mealie-pp-cli shopping-items list`** - List shopping list items
- **`mealie-pp-cli shopping-items update`** - Update a shopping list item
- **`mealie-pp-cli shopping-items update-many`** - Update several shopping list items

### shopping-lists

Manage shopping lists

- **`mealie-pp-cli shopping-lists add-recipe`** - Add one recipe's ingredients to a list
- **`mealie-pp-cli shopping-lists add-recipes`** - Add ingredients of several recipes to a list
- **`mealie-pp-cli shopping-lists create`** - Create a shopping list
- **`mealie-pp-cli shopping-lists delete`** - Delete a shopping list
- **`mealie-pp-cli shopping-lists get`** - Get a shopping list
- **`mealie-pp-cli shopping-lists list`** - List shopping lists
- **`mealie-pp-cli shopping-lists remove-recipe`** - Remove a recipe's ingredients from a list
- **`mealie-pp-cli shopping-lists set-label-order`** - Set the label order of a shopping list
- **`mealie-pp-cli shopping-lists update`** - Update a shopping list

### tags

Manage tags

- **`mealie-pp-cli tags by-slug`** - Get a tag by slug
- **`mealie-pp-cli tags create`** - Creates a Tag in the database
- **`mealie-pp-cli tags delete`** - Removes a recipe tag from the database. Deleting a
tag does not impact a recipe. The tag will be removed
from any recipes that contain it
- **`mealie-pp-cli tags empty`** - Returns a list of tags that do not contain any recipes
- **`mealie-pp-cli tags get`** - Returns a list of recipes associated with the provided tag.
- **`mealie-pp-cli tags list`** - Returns a list of available tags in the database
- **`mealie-pp-cli tags merge`** - Merges the from_id tag into the to_id tag, then deletes from_id.
- **`mealie-pp-cli tags update`** - Updates an existing Tag in the database

### timeline

Manage timeline

- **`mealie-pp-cli timeline create`** - Create a timeline event
- **`mealie-pp-cli timeline delete`** - Delete a timeline event
- **`mealie-pp-cli timeline get`** - Get a timeline event
- **`mealie-pp-cli timeline list`** - List timeline events
- **`mealie-pp-cli timeline set-image`** - Set a timeline event image
- **`mealie-pp-cli timeline update`** - Update a timeline event

### tools

Manage tools

- **`mealie-pp-cli tools by-slug`** - Get a kitchen tool by slug
- **`mealie-pp-cli tools create`** - Create a kitchen tool
- **`mealie-pp-cli tools delete`** - Delete a kitchen tool
- **`mealie-pp-cli tools empty`** - Returns a list of tools that are not used by any recipe
- **`mealie-pp-cli tools get`** - Get a kitchen tool
- **`mealie-pp-cli tools list`** - List kitchen tools
- **`mealie-pp-cli tools merge`** - Merges the from_id tool into the to_id tool, then deletes from_id.
- **`mealie-pp-cli tools update`** - Update a kitchen tool

### units

Manage units

- **`mealie-pp-cli units create`** - Create an unit
- **`mealie-pp-cli units delete`** - Delete an unit
- **`mealie-pp-cli units get`** - Get an unit
- **`mealie-pp-cli units list`** - List units
- **`mealie-pp-cli units merge`** - Merge one unit into another
- **`mealie-pp-cli units update`** - Update an unit

### users

Manage users

- **`mealie-pp-cli users add-favorite`** - Adds a recipe to the user's favorites
- **`mealie-pp-cli users favorites`** - List a user's favorite recipes
- **`mealie-pp-cli users forgot-password`** - Sends an email with a reset link to the user
- **`mealie-pp-cli users me`** - Show the current user
- **`mealie-pp-cli users my-favorites`** - List your favorite recipes
- **`mealie-pp-cli users my-rating`** - Show your rating for one recipe
- **`mealie-pp-cli users my-ratings`** - List your recipe ratings
- **`mealie-pp-cli users rate`** - Sets the user's rating for a recipe
- **`mealie-pp-cli users ratings`** - List a user's recipe ratings
- **`mealie-pp-cli users register`** - Register a new user
- **`mealie-pp-cli users remove-favorite`** - Removes a recipe from the user's favorites
- **`mealie-pp-cli users reset-password`** - Reset a password with a reset token
- **`mealie-pp-cli users set-password`** - Resets the User Password
- **`mealie-pp-cli users update`** - Update a user profile
- **`mealie-pp-cli users upload-avatar`** - Updates a User Image

### utils

Manage utils

- **`mealie-pp-cli utils`** - Uses a file token obtained by an active user to retrieve a file from the operating
system.

### webhooks

Manage webhooks

- **`mealie-pp-cli webhooks create`** - Create a webhook
- **`mealie-pp-cli webhooks delete`** - Delete a webhook
- **`mealie-pp-cli webhooks get`** - Get a webhook
- **`mealie-pp-cli webhooks list`** - List webhooks
- **`mealie-pp-cli webhooks rerun`** - Manually re-fires all previously scheduled webhooks for today
- **`mealie-pp-cli webhooks test`** - Fire a webhook test
- **`mealie-pp-cli webhooks update`** - Update a webhook


### backup


- **`mealie-pp-cli backup`** - Create a server backup, download it and prune old local copies. Requires an admin token.


### dupes


- **`mealie-pp-cli dupes`** - Find foods, units, tags, categories, kitchen tools and recipes that look like duplicates.


### made


- **`mealie-pp-cli made`** - Record that a recipe was cooked, by name, with an optional note.


### plan


- **`mealie-pp-cli plan`** - Plan meals by recipe name and turn the plan into a shopping list


### recipes


- **`mealie-pp-cli recipes ingest`** - Import a recipe from a URL once, with ingredients parsed and tags applied.


### rediscover


- **`mealie-pp-cli rediscover`** - Surface good recipes you have not planned or cooked lately.


### scale


- **`mealie-pp-cli scale`** - Scale a recipe to any number of servings; use --factor when it records none. Lines without quantities stay unchanged.


### shopping


- **`mealie-pp-cli shopping`** - Add, check off and clear shopping list items by name


### tonight


- **`mealie-pp-cli tonight`** - See what is planned today with ingredients and steps in one view.


### unparsed


- **`mealie-pp-cli unparsed`** - List recipes whose ingredients are not linked to foods yet.




### Self-learning loop

This CLI caches per-question discovery so repeat queries skip the walk and structurally similar queries get answered via entity substitution. The loop also self-captures: every invocation is journaled locally, and failed-flag corrections plus fresh teaches surface as candidates on the next `recall` for confirm/reject judgment. Agents call `recall` before discovery and fire `teach &` after answering. See the `## Automatic learning` section in `SKILL.md` for the full protocol.

- **`mealie-pp-cli recall <query>`** - Look up cached resources for a query before running discovery
- **`mealie-pp-cli teach`** - Record a query -> resource mapping (silent on success, safe to background with `&`)
- **`mealie-pp-cli learnings list`** - Inspect taught rows
- **`mealie-pp-cli learnings forget <query> --all`** - Undo a teach
- **`mealie-pp-cli learnings candidates`** - List auto-captured candidates awaiting confirm/reject
- **`mealie-pp-cli learnings stats`** - Local loop metrics: recall hit rate, teach-to-reuse, playbook resolution, candidate counts
- **`mealie-pp-cli teach-pattern`** - Install a query/resource template up front
- **`mealie-pp-cli teach-lookup`** - Add an entity mapping (e.g. country code, team alias) for pattern substitution

Pass `--no-learn` or set `MEALIE_NO_LEARN=true` to disable the loop for deterministic flows.

The local store's schema version stamp is one-way: once this version of `mealie-pp-cli` opens the database, older binaries refuse it with a version error — upgrade the binary rather than downgrading.

## Cookbook

Commands that take a name print only which command would run under `--dry-run`, so use it to check a write before running it.

```bash
# Save a recipe from the web once, tagged, creating any foods and units the parser finds
mealie-pp-cli recipes ingest https://example.com/lasagne --tag Dinner --create-missing

# Preview matched ingredients, then save them
mealie-pp-cli recipes parse-ingredients lasagne
mealie-pp-cli recipes parse-ingredients lasagne --apply

# Tag and categorize a recipe, creating missing organizers
mealie-pp-cli recipes organize lasagne --tag Weeknight --category Dinner --create

# Add a note without replacing the existing ones
mealie-pp-cli recipes note lasagne --title Tip --text 'Rest ten minutes before slicing'

# Plan dinner, then put the week's ingredients on a shopping list
mealie-pp-cli plan add lasagne --date tomorrow --type dinner
mealie-pp-cli plan shopping-list --days 7
mealie-pp-cli plan shopping-list --days 7 --list Groceries

# Shop by name
mealie-pp-cli shopping add '2 cups milk' --list Groceries
mealie-pp-cli shopping check milk eggs --list Groceries
mealie-pp-cli shopping clear-checked --list Groceries --dry-run

# Find something to cook from what you have, or something you have not made lately
mealie-pp-cli cook --have eggs --have flour --max-missing 3
mealie-pp-cli rediscover --weeks 8 --min-rating 4
mealie-pp-cli tonight --servings 6

# Tidy the library
mealie-pp-cli recipes untagged --missing category
mealie-pp-cli dupes --type foods,units
mealie-pp-cli recipes list --agent --select name,slug

# Back up off the server, keeping the newest seven copies (admin token)
mealie-pp-cli backup --output ./backups --keep 7
```

## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
mealie-pp-cli recipes list

# JSON for scripting and agents
mealie-pp-cli recipes list --json
# Filter to specific fields
mealie-pp-cli recipes list --json --select name,slug

# Dry run — show the request without sending
mealie-pp-cli recipes list --dry-run

# Agent mode — JSON + compact + no prompts in one flag
mealie-pp-cli recipes list --agent
```

`--csv` prefixes a leading `'` on cells and header keys that start with `=`, `+`, `-`, `@`, a tab, or a line break (including fullwidth `＝＋－＠`) so a spreadsheet does not run them as formulas. Plain signed numbers such as `-5` and `+2.5e3` are left unchanged.

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select <field>[,<field>...]` returns only fields you need
- **Previewable** - for API commands, `--dry-run` shows the request without sending; name-based commands only report which command would run
- **Explicit retries** - add `--idempotent` to create retries and add `--ignore-missing` to delete retries when a no-op success is acceptable
- **No confirmation prompt** - delete, merge and restore commands run immediately. Check the target with `--dry-run` first. `--agent` does not imply `--yes`.
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `6` partial failure, `7` rate limited, `10` config error.

## Freshness

This CLI owns bounded freshness for registered store-backed read command paths. In `--data-source auto` mode, covered commands check the local SQLite store before serving results; stale or missing resources trigger a bounded refresh, and refresh failures fall back to the existing local data with a warning. `--data-source local` never refreshes, and `--data-source live` reads the API without mutating the local store.

Set `MEALIE_NO_AUTO_REFRESH=1` to disable the pre-read freshness hook while preserving the selected data source.

Covered command paths. The names below are store resource names: type hyphens where they show underscores (`meal_plans` is `meal-plans`), read `tags-empty` as `tags empty`, and use the top-level `mealie-pp-cli search` where they show a `search` subcommand.
- `mealie-pp-cli admin_backups`
- `mealie-pp-cli admin_backups get`
- `mealie-pp-cli admin_backups list`
- `mealie-pp-cli admin_backups search`
- `mealie-pp-cli admin_groups`
- `mealie-pp-cli admin_groups get`
- `mealie-pp-cli admin_groups list`
- `mealie-pp-cli admin_groups search`
- `mealie-pp-cli admin_households`
- `mealie-pp-cli admin_households get`
- `mealie-pp-cli admin_households list`
- `mealie-pp-cli admin_households search`
- `mealie-pp-cli admin_users`
- `mealie-pp-cli admin_users get`
- `mealie-pp-cli admin_users list`
- `mealie-pp-cli admin_users search`
- `mealie-pp-cli ai_prompts`
- `mealie-pp-cli ai_prompts get`
- `mealie-pp-cli ai_prompts list`
- `mealie-pp-cli ai_prompts search`
- `mealie-pp-cli categories`
- `mealie-pp-cli categories get`
- `mealie-pp-cli categories list`
- `mealie-pp-cli categories search`
- `mealie-pp-cli categories-empty`
- `mealie-pp-cli categories-empty get`
- `mealie-pp-cli categories-empty list`
- `mealie-pp-cli categories-empty search`
- `mealie-pp-cli comments`
- `mealie-pp-cli comments get`
- `mealie-pp-cli comments list`
- `mealie-pp-cli comments search`
- `mealie-pp-cli cookbooks`
- `mealie-pp-cli cookbooks get`
- `mealie-pp-cli cookbooks list`
- `mealie-pp-cli cookbooks search`
- `mealie-pp-cli explore`
- `mealie-pp-cli explore get`
- `mealie-pp-cli explore list`
- `mealie-pp-cli explore search`
- `mealie-pp-cli foods`
- `mealie-pp-cli foods get`
- `mealie-pp-cli foods list`
- `mealie-pp-cli foods search`
- `mealie-pp-cli foods-empty`
- `mealie-pp-cli foods-empty get`
- `mealie-pp-cli foods-empty list`
- `mealie-pp-cli foods-empty search`
- `mealie-pp-cli groups`
- `mealie-pp-cli groups get`
- `mealie-pp-cli groups list`
- `mealie-pp-cli groups search`
- `mealie-pp-cli groups-members`
- `mealie-pp-cli groups-members get`
- `mealie-pp-cli groups-members list`
- `mealie-pp-cli groups-members search`
- `mealie-pp-cli households`
- `mealie-pp-cli households get`
- `mealie-pp-cli households list`
- `mealie-pp-cli households search`
- `mealie-pp-cli invitations`
- `mealie-pp-cli invitations get`
- `mealie-pp-cli invitations list`
- `mealie-pp-cli invitations search`
- `mealie-pp-cli labels`
- `mealie-pp-cli labels get`
- `mealie-pp-cli labels list`
- `mealie-pp-cli labels search`
- `mealie-pp-cli labels-empty`
- `mealie-pp-cli labels-empty get`
- `mealie-pp-cli labels-empty list`
- `mealie-pp-cli labels-empty search`
- `mealie-pp-cli meal_plan_rules`
- `mealie-pp-cli meal_plan_rules get`
- `mealie-pp-cli meal_plan_rules list`
- `mealie-pp-cli meal_plan_rules search`
- `mealie-pp-cli meal_plans`
- `mealie-pp-cli meal_plans get`
- `mealie-pp-cli meal_plans list`
- `mealie-pp-cli meal_plans search`
- `mealie-pp-cli notifications`
- `mealie-pp-cli notifications get`
- `mealie-pp-cli notifications list`
- `mealie-pp-cli notifications search`
- `mealie-pp-cli recipe_actions`
- `mealie-pp-cli recipe_actions get`
- `mealie-pp-cli recipe_actions list`
- `mealie-pp-cli recipe_actions search`
- `mealie-pp-cli recipe_bulk`
- `mealie-pp-cli recipe_bulk get`
- `mealie-pp-cli recipe_bulk list`
- `mealie-pp-cli recipe_bulk search`
- `mealie-pp-cli recipes`
- `mealie-pp-cli recipes get`
- `mealie-pp-cli recipes list`
- `mealie-pp-cli recipes search`
- `mealie-pp-cli recipes-suggestions`
- `mealie-pp-cli recipes-suggestions get`
- `mealie-pp-cli recipes-suggestions list`
- `mealie-pp-cli recipes-suggestions search`
- `mealie-pp-cli reports`
- `mealie-pp-cli reports get`
- `mealie-pp-cli reports list`
- `mealie-pp-cli reports search`
- `mealie-pp-cli shared_links`
- `mealie-pp-cli shared_links get`
- `mealie-pp-cli shared_links list`
- `mealie-pp-cli shared_links search`
- `mealie-pp-cli shopping_items`
- `mealie-pp-cli shopping_items get`
- `mealie-pp-cli shopping_items list`
- `mealie-pp-cli shopping_items search`
- `mealie-pp-cli shopping_lists`
- `mealie-pp-cli shopping_lists get`
- `mealie-pp-cli shopping_lists list`
- `mealie-pp-cli shopping_lists search`
- `mealie-pp-cli tags`
- `mealie-pp-cli tags get`
- `mealie-pp-cli tags list`
- `mealie-pp-cli tags search`
- `mealie-pp-cli tags-empty`
- `mealie-pp-cli tags-empty get`
- `mealie-pp-cli tags-empty list`
- `mealie-pp-cli tags-empty search`
- `mealie-pp-cli tools`
- `mealie-pp-cli tools get`
- `mealie-pp-cli tools list`
- `mealie-pp-cli tools search`
- `mealie-pp-cli tools-empty`
- `mealie-pp-cli tools-empty get`
- `mealie-pp-cli tools-empty list`
- `mealie-pp-cli tools-empty search`
- `mealie-pp-cli units`
- `mealie-pp-cli units get`
- `mealie-pp-cli units list`
- `mealie-pp-cli units search`
- `mealie-pp-cli users`
- `mealie-pp-cli users get`
- `mealie-pp-cli users list`
- `mealie-pp-cli users search`
- `mealie-pp-cli users-self-ratings`
- `mealie-pp-cli users-self-ratings get`
- `mealie-pp-cli users-self-ratings list`
- `mealie-pp-cli users-self-ratings search`
- `mealie-pp-cli webhooks`
- `mealie-pp-cli webhooks get`
- `mealie-pp-cli webhooks list`
- `mealie-pp-cli webhooks search`

JSON outputs that use the generated provenance envelope include freshness metadata at `meta.freshness`. This metadata describes the freshness decision for the covered command path; it does not claim full historical backfill or API-specific enrichment.

## Health Check

```bash
mealie-pp-cli doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Run `mealie-pp-cli doctor` to see the resolved config, data, state, and cache directories. The platform-default config path is `~/.config/mealie-pp-cli/config.toml` on macOS/Linux and `%USERPROFILE%\.config\mealie-pp-cli\config.toml` on Windows; `--home`, `MEALIE_HOME`, and per-kind env vars can relocate it.

Static request headers can be configured under `headers`; per-command header overrides take precedence.

`--ca-cert`, `MEALIE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `MEALIE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate when the dialed address does not match it. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. Certificate verification failures are not retried.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `MEALIE_API_TOKEN` | per_call | Yes | Set to your API credential. |
| `MEALIE_BASE_URL` | per_call | Yes | Your Mealie origin, without `/api`. Defaults to `http://localhost:9925`. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `mealie-pp-cli doctor` reports `agentcookie: detected` and `auth status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `mealie-pp-cli doctor` to check credentials
- Verify the environment variable is set: `echo $MEALIE_API_TOKEN`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific

- **401 Unauthorized** — Create a new API token and set MEALIE_API_TOKEN
- **Connection errors or HTML responses** — Set MEALIE_BASE_URL to your instance origin without /api

---

## Sources & Inspiration

This CLI was built by studying these projects and resources:

- [**mealie-mcp-server**](https://github.com/rldiao/mealie-mcp-server) — Python (176 stars)
- [**mealie-mcp-server (TypeScript)**](https://github.com/timo-reymann/mealie-mcp-server) — TypeScript (25 stars)
- [**better-mealie-mcp**](https://github.com/djwmarcx/better-mealie-mcp) — Python (23 stars)
- [**mealie-mcp**](https://github.com/mdlopresti/mealie-mcp) — Python (11 stars)
- [**mealie-cli (jez500)**](https://github.com/jez500/mealie-cli) — Go (3 stars)
- [**mealie-cli (gloos)**](https://github.com/gloos/mealie-cli) — Go (1 stars)
- [**python-mealie**](https://github.com/joostlek/python-mealie) — Python

Generated by [CLI Printing Press](https://github.com/mvanhorn/cli-printing-press)
