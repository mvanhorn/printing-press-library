---
name: pp-mealie
description: "Manage a Mealie library from a terminal or an agent: recipes, meal plans, shopping lists and administration. Trigger phrases: `what's for dinner`, `add to the shopping list`, `plan this week's meals`, `import this recipe`, `use mealie`, `run mealie`."
author: "Aaron Ky-Riesenbach"
license: "Apache-2.0"
argument-hint: "<command> [args] | install cli|mcp"
allowed-tools: "Read Bash"
metadata:
  openclaw:
    requires:
      bins:
        - mealie-pp-cli
    install:
      - kind: go
        bins: [mealie-pp-cli]
        module: github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/cmd/mealie-pp-cli
---
<!-- GENERATED FILE — DO NOT EDIT.
     This file is a verbatim mirror of library/food-and-dining/mealie/SKILL.md,
     regenerated post-merge by tools/generate-skills/. Hand-edits here are
     silently overwritten on the next regen. Edit the library/ source instead.
     See the repository agent guide, section "Generated artifacts: registry.json, cli-skills/". -->

# Mealie — Printing Press CLI

## Prerequisites: Install the CLI

This skill drives the `mealie-pp-cli` binary. **You must verify the CLI is installed before invoking any command from this skill.** If it is missing, install it first:

1. Install via the Printing Press installer. It defaults binaries to `$HOME/.local/bin` on macOS/Linux and `%LOCALAPPDATA%\Programs\PrintingPress\bin` on Windows:
   ```bash
   npx -y @mvanhorn/printing-press-library install mealie --cli-only
   ```
2. Verify: `mealie-pp-cli --version`
3. Ensure the reported install directory is on `$PATH` for the agent/runtime that will invoke this skill.

If the `npx` install fails (no Node, offline, etc.), fall back to a direct Go install (requires Go 1.26.12 or newer). This installs into `$GOPATH/bin` (default `$HOME/go/bin`), so add that directory to `$PATH` instead:

```bash
go install github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/cmd/mealie-pp-cli@latest
```

If `--version` reports "command not found" after install, the runtime cannot see the binary directory on `$PATH`. Do not proceed with skill commands until verification succeeds.

Covers the whole Mealie API, and everyday commands take names instead of IDs. tonight, scale, rediscover and dupes answer questions the web app makes you click through.

## When to Use This CLI

Use it to read or change a self-hosted Mealie library: recipes, meal plans, shopping lists, organizers and instance administration.

## Anti-triggers

Do not use this CLI for:
- Searching public recipe websites for new ideas
- Ordering groceries from a store

## Unique Capabilities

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

`--ca-cert`, `MEALIE_CA_CERT`, or `ca_cert` adds a PEM CA bundle to the system trust roots. `--tls-server-name`, `MEALIE_TLS_SERVER_NAME`, or `tls_server_name` is the name checked against the certificate. Precedence is flag, then environment, then the config file. A config file other users can change does not supply these settings. `doctor` reports the trust in use and names the setting that fixes a chain or hostname failure.

## Everyday Commands

These take names instead of IDs. Writes run immediately; `--dry-run` only reports which command would run.

- `mealie-pp-cli shopping add <item>` — add free text to a shopping list
- `mealie-pp-cli shopping check <item>...` — check off items (`--undo` to uncheck)
- `mealie-pp-cli shopping clear-checked` — delete checked items from a list
- `mealie-pp-cli plan add <recipe>` — plan a meal (`--date`, `--type`)
- `mealie-pp-cli plan week` — the plan day by day, including empty days
- `mealie-pp-cli plan shopping-list` — preview merged ingredients; `--list` adds them to a list
- `mealie-pp-cli cook --have <food>` — suggestions from what you have
- `mealie-pp-cli recipes untagged` — recipes missing a tag, category or image
- `mealie-pp-cli recipes organize <recipe>` — add tags, categories or tools (`--create` for new ones)
- `mealie-pp-cli recipes note <recipe> --text <note>` — append a note
- `mealie-pp-cli recipes parse-ingredients <recipe>` — preview parsing; `--apply` saves

## Command Reference

**admin_ai** — Manage admin ai

- `mealie-pp-cli admin-ai create-provider` — Add an AI provider to a group
- `mealie-pp-cli admin-ai delete-provider` — Delete a group's AI provider
- `mealie-pp-cli admin-ai get-provider` — Get a group's AI provider
- `mealie-pp-cli admin-ai prompts` — List a group's AI prompts
- `mealie-pp-cli admin-ai reset-prompt` — Reset a prompt to the default
- `mealie-pp-cli admin-ai update-prompt` — Append to or override a prompt. The group-wide instructions (`global`) can only be appended.
- `mealie-pp-cli admin-ai update-provider` — Update a group's AI provider

**admin_backups** — Manage admin backups

- `mealie-pp-cli admin-backups create` — Create a backup
- `mealie-pp-cli admin-backups delete` — Delete a backup
- `mealie-pp-cli admin-backups get` — Returns a token to download a file
- `mealie-pp-cli admin-backups list` — List backups
- `mealie-pp-cli admin-backups restore` — Restore the server from a backup
- `mealie-pp-cli admin-backups upload` — Upload a .zip File to later be imported into Mealie

**admin_groups** — Manage admin groups

- `mealie-pp-cli admin-groups create` — Create a group (admin)
- `mealie-pp-cli admin-groups delete` — Delete a group (admin)
- `mealie-pp-cli admin-groups get` — Get a group (admin)
- `mealie-pp-cli admin-groups list` — List groups (admin)
- `mealie-pp-cli admin-groups update` — Update a group (admin)

**admin_households** — Manage admin households

- `mealie-pp-cli admin-households create` — Create a household (admin)
- `mealie-pp-cli admin-households delete` — Delete a household (admin)
- `mealie-pp-cli admin-households get` — Get a household (admin)
- `mealie-pp-cli admin-households list` — List households (admin)
- `mealie-pp-cli admin-households update` — Update a household (admin)

**admin_maintenance** — Manage admin maintenance

- `mealie-pp-cli admin-maintenance clean-images` — Purges all the images from the filesystem that aren't .webp
- `mealie-pp-cli admin-maintenance clean-recipe-folders` — Deletes all the recipe folders that don't have names that are valid UUIDs
- `mealie-pp-cli admin-maintenance clean-temp` — Delete temporary files
- `mealie-pp-cli admin-maintenance storage` — Show storage details
- `mealie-pp-cli admin-maintenance summary` — Get the maintenance summary

**admin_system** — Manage admin system

- `mealie-pp-cli admin-system about` — Get general application information
- `mealie-pp-cli admin-system check` — Check server configuration
- `mealie-pp-cli admin-system debug-ai` — Debug an AI provider
- `mealie-pp-cli admin-system email-check` — Get general application information
- `mealie-pp-cli admin-system email-test` — Send a test email
- `mealie-pp-cli admin-system statistics` — Show server statistics

**admin_users** — Manage admin users

- `mealie-pp-cli admin-users create` — Create an user (admin)
- `mealie-pp-cli admin-users delete` — Delete an user (admin)
- `mealie-pp-cli admin-users get` — Get an user (admin)
- `mealie-pp-cli admin-users list` — List users (admin)
- `mealie-pp-cli admin-users reset-token` — Generates a reset token and returns it. This is an authenticated endpoint
- `mealie-pp-cli admin-users unlock` — Unlock locked users
- `mealie-pp-cli admin-users update` — Update an user (admin)

**ai_prompts** — Manage ai prompts

- `mealie-pp-cli ai-prompts list` — List AI prompts
- `mealie-pp-cli ai-prompts reset` — Reset an AI prompt to its default
- `mealie-pp-cli ai-prompts update` — Append to or override a prompt. The group-wide instructions (`global`) can only be appended.

**ai_providers** — Manage ai providers

- `mealie-pp-cli ai-providers create` — Add an AI provider
- `mealie-pp-cli ai-providers delete` — Delete an AI provider
- `mealie-pp-cli ai-providers get` — Get an AI provider
- `mealie-pp-cli ai-providers set-settings` — Update AI provider settings
- `mealie-pp-cli ai-providers settings` — Show AI provider settings
- `mealie-pp-cli ai-providers test` — Test connectivity for a provider configuration before it has been saved.
- `mealie-pp-cli ai-providers test-saved` — Test connectivity for an already-saved provider.
- `mealie-pp-cli ai-providers update` — Update an AI provider

**api_tokens** — Manage api tokens

- `mealie-pp-cli api-tokens tokens-create` — Create api_token in the Database
- `mealie-pp-cli api-tokens tokens-delete` — Delete api_token from the Database

**app** — Manage app

- `mealie-pp-cli app get` — Get general application information
- `mealie-pp-cli app logo` — Get's the custom branding logo, if configured
- `mealie-pp-cli app startup-info` — returns helpful startup information
- `mealie-pp-cli app theme` — Get's the current theme settings

**categories** — Manage categories

- `mealie-pp-cli categories by-slug` — Returns a category object with the associated recieps relating to the category
- `mealie-pp-cli categories create` — Creates a Category in the database
- `mealie-pp-cli categories delete` — Removes a recipe category from the database. Deleting a category does not impact a recipe.
- `mealie-pp-cli categories empty` — Returns a list of categories that do not contain any recipes
- `mealie-pp-cli categories get` — Get a category
- `mealie-pp-cli categories list` — Returns a list of available categories in the database
- `mealie-pp-cli categories merge` — Merges the from_id category into the to_id category, then deletes from_id.
- `mealie-pp-cli categories update` — Updates an existing Category in the database

**comments** — Manage comments

- `mealie-pp-cli comments create` — Create a comment
- `mealie-pp-cli comments delete` — Delete a comment
- `mealie-pp-cli comments get` — Get a comment
- `mealie-pp-cli comments list` — List comments
- `mealie-pp-cli comments update` — Update a comment

**cookbooks** — Manage cookbooks

- `mealie-pp-cli cookbooks create` — Create a cookbook
- `mealie-pp-cli cookbooks delete` — Delete a cookbook
- `mealie-pp-cli cookbooks get` — Get a cookbook
- `mealie-pp-cli cookbooks list` — List cookbooks
- `mealie-pp-cli cookbooks pdf` — Download a cookbook as PDF
- `mealie-pp-cli cookbooks update` — Update a cookbook
- `mealie-pp-cli cookbooks update-many` — Update several cookbooks

**explore** — Manage explore

- `mealie-pp-cli explore categories` — List a public group's categories
- `mealie-pp-cli explore category` — Get a public category
- `mealie-pp-cli explore cookbook` — Get a public cookbook
- `mealie-pp-cli explore cookbooks` — List a public group's cookbooks
- `mealie-pp-cli explore food` — Get a public food
- `mealie-pp-cli explore foods` — List a public group's foods
- `mealie-pp-cli explore household` — Get a public household
- `mealie-pp-cli explore households` — List a public group's households
- `mealie-pp-cli explore label` — Get a public label
- `mealie-pp-cli explore labels` — List a public group's labels
- `mealie-pp-cli explore recipe` — Get a public recipe
- `mealie-pp-cli explore recipes` — List a public group's recipes
- `mealie-pp-cli explore suggest` — Suggest public recipes
- `mealie-pp-cli explore tag` — Get a public tag
- `mealie-pp-cli explore tags` — List a public group's tags
- `mealie-pp-cli explore tool` — Get a public kitchen tool
- `mealie-pp-cli explore tools` — List a public group's kitchen tools

**foods** — Manage foods

- `mealie-pp-cli foods create` — Create a food
- `mealie-pp-cli foods delete` — Delete a food
- `mealie-pp-cli foods empty` — Returns a list of foods that are not used by any recipe
- `mealie-pp-cli foods get` — Get a food
- `mealie-pp-cli foods list` — List foods
- `mealie-pp-cli foods merge` — Merge one food into another
- `mealie-pp-cli foods update` — Update a food

**groups** — Manage groups

- `mealie-pp-cli groups household` — Get a household in your group
- `mealie-pp-cli groups households` — List households in your group
- `mealie-pp-cli groups member` — Returns a single user belonging to the current group
- `mealie-pp-cli groups members` — Returns all users belonging to the current group
- `mealie-pp-cli groups mine` — Returns the Group Data for the Current User
- `mealie-pp-cli groups preferences` — Show group preferences
- `mealie-pp-cli groups seed-foods` — Seed the standard food list
- `mealie-pp-cli groups seed-units` — Seed the standard unit list
- `mealie-pp-cli groups set-preferences` — Update group preferences
- `mealie-pp-cli groups storage` — Show group storage use

**households** — Manage households

- `mealie-pp-cli households members` — Returns all users belonging to the current household
- `mealie-pp-cli households mine` — Returns the Household Data for the Current User
- `mealie-pp-cli households preferences` — Show household preferences
- `mealie-pp-cli households recipe` — Returns recipe data for the current household
- `mealie-pp-cli households set-permissions` — Set a member's permissions
- `mealie-pp-cli households set-preferences` — Update household preferences
- `mealie-pp-cli households statistics` — Show household statistics

**invitations** — Manage invitations

- `mealie-pp-cli invitations create` — Create a household invitation
- `mealie-pp-cli invitations email` — Email a household invitation
- `mealie-pp-cli invitations list` — List household invitations

**labels** — Manage labels

- `mealie-pp-cli labels create` — Create a label
- `mealie-pp-cli labels delete` — Delete a label
- `mealie-pp-cli labels empty` — Returns a list of labels that are not used by any food or shopping list item
- `mealie-pp-cli labels get` — Get a label
- `mealie-pp-cli labels list` — List labels
- `mealie-pp-cli labels merge` — Merges the from_id label into the to_id label, then deletes from_id.
- `mealie-pp-cli labels update` — Update a label

**meal_plan_ical** — Manage meal plan ical

- `mealie-pp-cli meal-plan-ical create` — Enables the meal plan iCal feed, replacing any existing token so old feed URLs stop working
- `mealie-pp-cli meal-plan-ical delete` — Delete the meal plan calendar feed token
- `mealie-pp-cli meal-plan-ical feed` — Public iCal feed of the household's meal plan.
- `mealie-pp-cli meal-plan-ical token` — Returns the token for the household's meal plan iCal feed, or null if the feed is disabled

**meal_plan_rules** — Manage meal plan rules

- `mealie-pp-cli meal-plan-rules create` — Create a meal plan rule
- `mealie-pp-cli meal-plan-rules delete` — Delete a meal plan rule
- `mealie-pp-cli meal-plan-rules get` — Get a meal plan rule
- `mealie-pp-cli meal-plan-rules list` — List meal plan rules
- `mealie-pp-cli meal-plan-rules update` — Update a meal plan rule

**meal_plans** — Manage meal plans

- `mealie-pp-cli meal-plans create` — Create a meal plan entry
- `mealie-pp-cli meal-plans delete` — Delete a meal plan entry
- `mealie-pp-cli meal-plans get` — Get a meal plan entry
- `mealie-pp-cli meal-plans list` — List meal plan entries
- `mealie-pp-cli meal-plans random` — `create_random_meal` is a route that provides the randomized functionality for meal planners.
- `mealie-pp-cli meal-plans reorder` — Reorder meal plan entries
- `mealie-pp-cli meal-plans today` — List today's planned meals
- `mealie-pp-cli meal-plans update` — Update a meal plan entry

**mealie_auth** — Manage mealie auth

- `mealie-pp-cli mealie-auth logout` — Log out the current session
- `mealie-pp-cli mealie-auth oauth-callback` — Handle the OIDC callback
- `mealie-pp-cli mealie-auth oauth-login` — Start an OIDC login
- `mealie-pp-cli mealie-auth oauth-native-config` — Return the parameters a native client needs to build its own OIDC authorization request.
- `mealie-pp-cli mealie-auth oauth-native-token` — Exchange a native client's authorization code for a Mealie token.
- `mealie-pp-cli mealie-auth refresh` — Exchange a valid session token for a fresh one.
- `mealie-pp-cli mealie-auth reverse-proxy` — Authenticate a user using a username forwarded by a trusted reverse proxy header
- `mealie-pp-cli mealie-auth token` — Exchange a username and password for an access token

**media** — Manage media

- `mealie-pp-cli media recipe-asset` — Download a recipe asset
- `mealie-pp-cli media recipe-image` — Takes in a recipe id, returns the static image.
- `mealie-pp-cli media timeline-image` — Takes in a recipe id and event timeline id, returns the static image.
- `mealie-pp-cli media user-image` — Takes in a recipe slug, returns the static image.
- `mealie-pp-cli media validation-text` — Fetch the media validation file

**migrations** — Manage migrations

- `mealie-pp-cli migrations` — Import recipes from another app

**notifications** — Manage notifications

- `mealie-pp-cli notifications create` — Create an event notification
- `mealie-pp-cli notifications delete` — Delete an event notification
- `mealie-pp-cli notifications get` — Get an event notification
- `mealie-pp-cli notifications list` — List event notifications
- `mealie-pp-cli notifications test` — Send a test event notification
- `mealie-pp-cli notifications update` — Update an event notification

**parser** — Manage parser

- `mealie-pp-cli parser ingredient` — Parse one ingredient line
- `mealie-pp-cli parser ingredients` — Parse several ingredient lines

**recipe_actions** — Manage recipe actions

- `mealie-pp-cli recipe-actions create` — Create a recipe action
- `mealie-pp-cli recipe-actions delete` — Delete a recipe action
- `mealie-pp-cli recipe-actions get` — Get a recipe action
- `mealie-pp-cli recipe-actions list` — List recipe actions
- `mealie-pp-cli recipe-actions trigger` — Trigger a recipe action for a recipe
- `mealie-pp-cli recipe-actions update` — Update a recipe action

**recipe_assets** — Manage recipe assets

- `mealie-pp-cli recipe-assets fetch` — Download an image from a URL and store it as a recipe asset.
- `mealie-pp-cli recipe-assets upload` — Upload a file to store as a recipe asset

**recipe_bulk** — Manage recipe bulk

- `mealie-pp-cli recipe-bulk categorize` — Categorize many recipes
- `mealie-pp-cli recipe-bulk delete` — Delete many recipes
- `mealie-pp-cli recipe-bulk download` — Returns a token to download a file
- `mealie-pp-cli recipe-bulk export` — Export many recipes
- `mealie-pp-cli recipe-bulk exports` — List bulk exports
- `mealie-pp-cli recipe-bulk purge-exports` — Remove all exports data, including items on disk without database entry
- `mealie-pp-cli recipe-bulk settings` — Change settings on many recipes
- `mealie-pp-cli recipe-bulk tag` — Tag many recipes

**recipe_exports** — Manage recipe exports

- `mealie-pp-cli recipe-exports formats` — List recipe export formats
- `mealie-pp-cli recipe-exports get` — `template_name`: The name of the template to use to use in the exports listed.
- `mealie-pp-cli recipe-exports pdf` — Export one recipe as PDF

**recipe_images** — Manage recipe images

- `mealie-pp-cli recipe-images delete` — Delete a recipe image
- `mealie-pp-cli recipe-images fetch` — Set a recipe image from a URL
- `mealie-pp-cli recipe-images upload` — Upload a recipe image

**recipes** — Manage recipes

- `mealie-pp-cli recipes comments` — Get all comments for a recipe
- `mealie-pp-cli recipes create` — Takes in a JSON string and loads data into the database as a new entry
- `mealie-pp-cli recipes delete` — Deletes a recipe by slug
- `mealie-pp-cli recipes duplicate` — Duplicates a recipe with a new custom name if given
- `mealie-pp-cli recipes get` — Takes in a recipe's slug or id and returns all data for a recipe
- `mealie-pp-cli recipes import-ai` — Create a recipe from any combination of content (HTML, JSON, or text), images, a URL, and uploaded documents (PDF, Word
- `mealie-pp-cli recipes import-ai-stream` — Create a recipe from any combination of content (HTML, JSON, or text), images, a URL, and uploaded documents, using AI
- `mealie-pp-cli recipes import-data` — Takes in raw HTML or a https://schema.org/Recipe object as a JSON string and parses it like a URL.
- `mealie-pp-cli recipes import-data-stream` — Takes in raw HTML or a https://schema.
- `mealie-pp-cli recipes import-url` — Takes in a URL and attempts to scrape data and load it into the database
- `mealie-pp-cli recipes import-url-stream` — Takes in a URL and attempts to scrape data and load it into the database, streaming progress via SSE
- `mealie-pp-cli recipes import-urls` — Takes in a URL and attempts to scrape data and load it into the database
- `mealie-pp-cli recipes import-zip` — Import a recipe from a zip archive
- `mealie-pp-cli recipes last-made` — Update a recipe's last made timestamp
- `mealie-pp-cli recipes list` — List recipes
- `mealie-pp-cli recipes patch` — Updates a recipe by existing slug and data.
- `mealie-pp-cli recipes patch-many` — Patch several recipes
- `mealie-pp-cli recipes suggest` — Suggest recipes from foods and tools on hand
- `mealie-pp-cli recipes test-scrape` — Test what the scraper reads from a URL
- `mealie-pp-cli recipes update` — Updates a recipe by existing slug and data.
- `mealie-pp-cli recipes update-many` — Replace several recipes

**reports** — Manage reports

- `mealie-pp-cli reports delete` — Delete a report
- `mealie-pp-cli reports get` — Get a report
- `mealie-pp-cli reports list` — List reports

**shared_links** — Manage shared links

- `mealie-pp-cli shared-links create` — Create a recipe share link
- `mealie-pp-cli shared-links delete` — Delete a recipe share link
- `mealie-pp-cli shared-links get` — Get a recipe share link
- `mealie-pp-cli shared-links list` — List recipe share links
- `mealie-pp-cli shared-links view` — View a shared recipe
- `mealie-pp-cli shared-links view-zip` — Get a recipe and its original image as a Zip file

**shopping_items** — Manage shopping items

- `mealie-pp-cli shopping-items create` — Create a shopping list item
- `mealie-pp-cli shopping-items create-many` — Create several shopping list items
- `mealie-pp-cli shopping-items delete` — Delete a shopping list item
- `mealie-pp-cli shopping-items delete-many` — Delete several shopping list items
- `mealie-pp-cli shopping-items get` — Get a shopping list item
- `mealie-pp-cli shopping-items list` — List shopping list items
- `mealie-pp-cli shopping-items update` — Update a shopping list item
- `mealie-pp-cli shopping-items update-many` — Update several shopping list items

**shopping_lists** — Manage shopping lists

- `mealie-pp-cli shopping-lists add-recipe` — Add one recipe's ingredients to a list
- `mealie-pp-cli shopping-lists add-recipes` — Add ingredients of several recipes to a list
- `mealie-pp-cli shopping-lists create` — Create a shopping list
- `mealie-pp-cli shopping-lists delete` — Delete a shopping list
- `mealie-pp-cli shopping-lists get` — Get a shopping list
- `mealie-pp-cli shopping-lists list` — List shopping lists
- `mealie-pp-cli shopping-lists remove-recipe` — Remove a recipe's ingredients from a list
- `mealie-pp-cli shopping-lists set-label-order` — Set the label order of a shopping list
- `mealie-pp-cli shopping-lists update` — Update a shopping list

**tags** — Manage tags

- `mealie-pp-cli tags by-slug` — Get a tag by slug
- `mealie-pp-cli tags create` — Creates a Tag in the database
- `mealie-pp-cli tags delete` — Removes a recipe tag from the database. Deleting a tag does not impact a recipe.
- `mealie-pp-cli tags empty` — Returns a list of tags that do not contain any recipes
- `mealie-pp-cli tags get` — Returns a list of recipes associated with the provided tag.
- `mealie-pp-cli tags list` — Returns a list of available tags in the database
- `mealie-pp-cli tags merge` — Merges the from_id tag into the to_id tag, then deletes from_id.
- `mealie-pp-cli tags update` — Updates an existing Tag in the database

**timeline** — Manage timeline

- `mealie-pp-cli timeline create` — Create a timeline event
- `mealie-pp-cli timeline delete` — Delete a timeline event
- `mealie-pp-cli timeline get` — Get a timeline event
- `mealie-pp-cli timeline list` — List timeline events
- `mealie-pp-cli timeline set-image` — Set a timeline event image
- `mealie-pp-cli timeline update` — Update a timeline event

**tools** — Manage tools

- `mealie-pp-cli tools by-slug` — Get a kitchen tool by slug
- `mealie-pp-cli tools create` — Create a kitchen tool
- `mealie-pp-cli tools delete` — Delete a kitchen tool
- `mealie-pp-cli tools empty` — Returns a list of tools that are not used by any recipe
- `mealie-pp-cli tools get` — Get a kitchen tool
- `mealie-pp-cli tools list` — List kitchen tools
- `mealie-pp-cli tools merge` — Merges the from_id tool into the to_id tool, then deletes from_id.
- `mealie-pp-cli tools update` — Update a kitchen tool

**units** — Manage units

- `mealie-pp-cli units create` — Create an unit
- `mealie-pp-cli units delete` — Delete an unit
- `mealie-pp-cli units get` — Get an unit
- `mealie-pp-cli units list` — List units
- `mealie-pp-cli units merge` — Merge one unit into another
- `mealie-pp-cli units update` — Update an unit

**users** — Manage users

- `mealie-pp-cli users add-favorite` — Adds a recipe to the user's favorites
- `mealie-pp-cli users favorites` — List a user's favorite recipes
- `mealie-pp-cli users forgot-password` — Sends an email with a reset link to the user
- `mealie-pp-cli users me` — Show the current user
- `mealie-pp-cli users my-favorites` — List your favorite recipes
- `mealie-pp-cli users my-rating` — Show your rating for one recipe
- `mealie-pp-cli users my-ratings` — List your recipe ratings
- `mealie-pp-cli users rate` — Sets the user's rating for a recipe
- `mealie-pp-cli users ratings` — List a user's recipe ratings
- `mealie-pp-cli users register` — Register a new user
- `mealie-pp-cli users remove-favorite` — Removes a recipe from the user's favorites
- `mealie-pp-cli users reset-password` — Reset a password with a reset token
- `mealie-pp-cli users set-password` — Resets the User Password
- `mealie-pp-cli users update` — Update a user profile
- `mealie-pp-cli users upload-avatar` — Updates a User Image

**utils** — Manage utils

- `mealie-pp-cli utils` — Uses a file token obtained by an active user to retrieve a file from the operating system.

**webhooks** — Manage webhooks

- `mealie-pp-cli webhooks create` — Create a webhook
- `mealie-pp-cli webhooks delete` — Delete a webhook
- `mealie-pp-cli webhooks get` — Get a webhook
- `mealie-pp-cli webhooks list` — List webhooks
- `mealie-pp-cli webhooks rerun` — Manually re-fires all previously scheduled webhooks for today
- `mealie-pp-cli webhooks test` — Fire a webhook test
- `mealie-pp-cli webhooks update` — Update a webhook


**backup**


- `mealie-pp-cli backup` — Create a server backup, download it and prune old local copies. Requires an admin token.


**dupes**


- `mealie-pp-cli dupes` — Find foods, units, tags, categories, kitchen tools and recipes that look like duplicates.


**made**


- `mealie-pp-cli made` — Record that a recipe was cooked, by name, with an optional note.


**plan**


- `mealie-pp-cli plan` — Plan meals by recipe name and turn the plan into a shopping list


**recipes**


- `mealie-pp-cli recipes ingest` — Import a recipe from a URL once, with ingredients parsed and tags applied.


**rediscover**


- `mealie-pp-cli rediscover` — Surface good recipes you have not planned or cooked lately.


**scale**


- `mealie-pp-cli scale` — Scale a recipe to any number of servings; use --factor when it records none. Lines without quantities stay unchanged.


**shopping**


- `mealie-pp-cli shopping` — Add, check off and clear shopping list items by name


**tonight**


- `mealie-pp-cli tonight` — See what is planned today with ingredients and steps in one view.


**unparsed**


- `mealie-pp-cli unparsed` — List recipes whose ingredients are not linked to foods yet.




## Freshness Contract

This printed CLI owns bounded freshness only for registered store-backed read command paths. In `--data-source auto` mode, those paths check `sync_state` and may run a bounded refresh before reading local data. `--data-source local` never refreshes. `--data-source live` reads the API and does not mutate the local store. Set `MEALIE_NO_AUTO_REFRESH=1` to skip the freshness hook without changing source selection.

Covered paths. The names below are store resource names: type hyphens where they show underscores (`meal_plans` is `meal-plans`), read `tags-empty` as `tags empty`, and use the top-level `mealie-pp-cli search` where they show a `search` subcommand.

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

When JSON output uses the generated provenance envelope, freshness metadata appears at `meta.freshness`. Treat it as current-cache freshness for the covered command path, not a guarantee of complete historical backfill or API-specific enrichment.

### Finding the right command

When you know what you want to do but not which command does it, ask the CLI directly:

```bash
mealie-pp-cli which "<capability in your own words>"
```

`which` resolves a natural-language capability query to the best matching runnable command. Curated features and promoted commands keep their descriptions as ranking boosts, and an exact command path or name outranks a fuzzy match. Exit code `0` means at least one match; exit code `2` means no confident match — fall back to `--help` or use a narrower query. `--json` (and other machine formats) keep that exit-2 contract and write `{"matches":[]}` on stdout so agents can inspect the envelope without treating a miss as success.

## Auth Setup

Create a long-lived API token in Mealie under your profile's API Tokens page. Set `MEALIE_BASE_URL` to your Mealie origin without `/api` (default `http://localhost:9925`), then export `MEALIE_API_TOKEN` or pipe the token into `mealie-pp-cli auth set-token` to store it.

Run `mealie-pp-cli doctor` to verify setup.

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
  mealie-pp-cli recipes list --agent --select name,slug
  ```
- **Previewable** — for API commands, `--dry-run` shows the request without sending. Name-based commands only report which command would run. A completed dry run exits 0 with `"success": true` and `"dry_run": true` and no HTTP `status`; validation failures still exit non-zero with `"success": false`.
- **Offline-friendly** — sync/search commands can use the local SQLite store when available
- **Non-interactive** — never prompts, every input is a flag
- **No confirmation prompt** — delete, merge and restore commands run immediately. Check the target with `--dry-run` first. `--agent` does not imply `--yes`.
- **Explicit retries** — use `--idempotent` only when an already-existing create should count as success, and use `--ignore-missing` only when a missing delete target should count as success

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

- Use `--home <dir>` for one invocation, or set `MEALIE_HOME=<dir>` to relocate all four path kinds under one root.
- Use per-kind env vars only when a specific kind must diverge: `MEALIE_CONFIG_DIR`, `MEALIE_DATA_DIR`, `MEALIE_STATE_DIR`, `MEALIE_CACHE_DIR`.
- Resolution order is per-kind env var, `--home`, `MEALIE_HOME`, XDG (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), then platform defaults.
- `config` contains settings like `config.toml` and profiles. `data` contains `credentials.toml`, `data.db`, cookies, and auth sidecars. `state` contains persisted queries, jobs, and `teach.log`. `cache` contains regenerable HTTP/cache files.
- Stored secrets live in `credentials.toml` under the data dir. Existing legacy `config.toml` secrets are read for compatibility and leave `config.toml` on the first auth write.
- Run `mealie-pp-cli doctor --fail-on warn` to surface path and credential-location warnings. `agent-context` exposes a schema v4 `paths` block for agents that need the resolved dirs.
- For MCP, pass relocation through the MCP host config. The MCP binary does not inherit CLI flags:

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

Fleet precedence: an inherited per-kind env var overrides an explicit `--home` for that kind. Use `MEALIE_HOME` or per-kind vars as durable fleet levers, and use `--home` only for a single invocation. Relocation is not reversible by unsetting env vars; move files manually before clearing `MEALIE_HOME`, or `doctor` will not find credentials left under the former root.

Local data is unencrypted and relies on OS account permissions plus disk encryption. Reads in the default `--data-source auto` mode are written to the SQLite store; GET responses are cached for five minutes under the cache dir. `local-data purge` previews what it would erase (store files, response cache, learn journal) and deletes only with `--yes`; it is not exposed over MCP. `MEALIE_NO_LOCAL_DATA=1` disables the response cache and store writes, turns `auto` reads into live reads, and blocks `sync` and `workflow archive`; `--data-source local` still reads an existing store, and `MEALIE_DATA_SOURCE` sets the `--data-source` default.

## Automatic learning

This CLI journals every invocation and learns from it: `recall` returns stored answers, playbooks, and auto-derived candidates; `teach` records your final answer. Pass the user's question to `mealie-pp-cli recall --agent` before discovery as an argv or MCP argument, never spliced into shell text, and `teach` the answer afterward.

Read [references/automatic-learning.md](references/automatic-learning.md) before you act on a `recall` response, run `teach`, `teach-playbook`, `playbook amend`, or `learnings confirm`/`reject`, or answer a question about this CLI's learnings. It holds the recall envelope, the decision tree, warning meanings, the teach and playbook contracts, and PII rules. If the file is missing, `mealie-pp-cli agent-context` carries the core rules under `learn_protocol`.

Disable with `--no-learn` on one command or `MEALIE_NO_LEARN=true` for the environment.

## Agent Feedback

When you (or the agent) notice something off about this CLI, record it:

```
mealie-pp-cli feedback "the --since flag is inclusive but docs say exclusive"
mealie-pp-cli feedback --stdin < notes.txt
mealie-pp-cli feedback list --json --limit 10
```

Entries are stored locally as `feedback.jsonl` under the resolved data dir. They are never POSTed unless `MEALIE_FEEDBACK_ENDPOINT` is set AND either `--send` is passed or `MEALIE_FEEDBACK_AUTO_SEND=true`. Default behavior is local-only.

Write what *surprised* you, not a bug report. Short, specific, one line: that is the part that compounds.

## Output Delivery

Every command accepts `--deliver <sink>`. The output goes to the named sink in addition to (or instead of) stdout, so agents can route command results without hand-piping. Four sinks are supported. `spacefast:<name>` publishes the output as a live web page, so never use it with private data.

| Sink | Effect |
|------|--------|
| `stdout` | Default; write to stdout only |
| `spacefast:<name>` | Publish the output to a live web page |
| `file:<path>` | Atomically write output to `<path>` as a private 0600 file (exclusive randomly named temp in the destination directory, then rename; a planted symlink is not followed). Binary-response commands write decoded payload bytes (not the base64 JSON envelope) and print a small JSON receipt on stdout; `--json`/`--csv` do not refuse when this sink is set. |
| `webhook:<url>` | POST the output body to the URL (`application/json`). Redirects are not followed; a 3xx response fails the delivery and the body is not sent to the `Location`. |

Unknown schemes are refused with a structured error naming the supported set. Webhook failures, including redirects, return non-zero and log the URL and HTTP status on stderr.

## Named Profiles

A profile is a saved set of flag values, reused across invocations. Use it when a scheduled or recurring agent reuses the same saved flags while providing different input each run.

```
mealie-pp-cli profile save briefing --json
mealie-pp-cli --profile briefing admin-backups list
mealie-pp-cli profile list --json
mealie-pp-cli profile show briefing
mealie-pp-cli profile delete briefing --yes
```

Explicit flags always win over profile values; profile values win over defaults. `agent-context` lists all available profiles under `available_profiles` so introspecting agents discover them at runtime.

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 2 | Usage error (wrong arguments) |
| 3 | Resource not found |
| 4 | Authentication required |
| 5 | API error (upstream issue) |
| 6 | Partial failure |
| 7 | Rate limited (wait and retry) |
| 10 | Config error |

## Argument Parsing

Parse `$ARGUMENTS`:

1. **Empty, `help`, or `--help`** → show `mealie-pp-cli --help` output
2. **Starts with `install`** → ends with `mcp` → MCP installation; otherwise → see Prerequisites above
3. **Anything else** → Direct Use (execute as CLI command with `--agent`)

## MCP Server Installation

1. Install the MCP server:
   ```bash
   go install github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/cmd/mealie-pp-mcp@latest
   ```
2. Register with Claude Code:
   ```bash
   claude mcp add mealie-pp-mcp -e MEALIE_BASE_URL=https://recipes.example.com -e MEALIE_API_TOKEN=<your-token> -- mealie-pp-mcp
   ```
3. Verify: `claude mcp list`

For a remote host, `mealie-pp-mcp --transport http` requires `MEALIE_MCP_HTTP_TOKEN` set to at least 32 characters (callers send `Authorization: Bearer <token>`; `openssl rand -hex 32` prints 64 hex characters and meets that minimum), binds `127.0.0.1:7777` by default, and needs `--tls-cert`/`--tls-key` for any non-loopback `--addr`. Requests with no `Origin` header are accepted. Loopback origins are accepted; any other `Origin` is refused unless listed in `MEALIE_MCP_HTTP_ALLOWED_ORIGINS` (comma-separated `scheme://host[:port]` values). Behind a same-machine reverse proxy (Tailscale Funnel, cloudflared), list its public hostnames in `MEALIE_MCP_HTTP_ALLOWED_HOSTS` (comma-separated bare hostnames) or every proxied request gets `403 invalid Host header`. `MEALIE_MCP_READ_ONLY=1` drops mirrored write commands (local-write commands that only touch the CLI's own learn store stay) and makes the raw execute tool refuse state-changing calls.

## Direct Use

1. Check if installed: `which mealie-pp-cli`
   If not found, offer to install (see Prerequisites at the top of this skill).
2. Match the user query to the best command from the Unique Capabilities and Command Reference above.
3. Execute with the `--agent` flag:
   ```bash
   mealie-pp-cli <command> [subcommand] [args] --agent
   ```
4. If ambiguous, drill into subcommand help: `mealie-pp-cli <command> --help`.
