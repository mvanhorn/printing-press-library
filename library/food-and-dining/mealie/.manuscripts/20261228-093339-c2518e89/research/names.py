import json
import re
import sys

CRUD = [
    ("categories", "/organizers/categories", "category", "categories"),
    ("tags", "/organizers/tags", "tag", "tags"),
    ("tools", "/organizers/tools", "kitchen tool", "kitchen tools"),
    ("foods", "/foods", "food", "foods"),
    ("units", "/units", "unit", "units"),
    ("labels", "/groups/labels", "label", "labels"),
    ("comments", "/comments", "comment", "comments"),
    ("cookbooks", "/households/cookbooks", "cookbook", "cookbooks"),
    ("webhooks", "/households/webhooks", "webhook", "webhooks"),
    ("notifications", "/households/events/notifications", "event notification", "event notifications"),
    ("recipe-actions", "/households/recipe-actions", "recipe action", "recipe actions"),
    ("meal-plan-rules", "/households/mealplans/rules", "meal plan rule", "meal plan rules"),
    ("meal-plans", "/households/mealplans", "meal plan entry", "meal plan entries"),
    ("shopping-lists", "/households/shopping/lists", "shopping list", "shopping lists"),
    ("shopping-items", "/households/shopping/items", "shopping list item", "shopping list items"),
    ("timeline", "/recipes/timeline/events", "timeline event", "timeline events"),
    ("shared-links", "/shared/recipes", "recipe share link", "recipe share links"),
    ("recipes", "/recipes", "recipe", "recipes"),
    ("reports", "/groups/reports", "report", "reports"),
    ("invitations", "/households/invitations", "household invitation", "household invitations"),
    ("admin-users", "/admin/users", "user (admin)", "users (admin)"),
    ("admin-households", "/admin/households", "household (admin)", "households (admin)"),
    ("admin-groups", "/admin/groups", "group (admin)", "groups (admin)"),
    ("admin-backups", "/admin/backups", "backup", "backups"),
]

EXTRA = """
app|get|GET /app/about|Show server version and settings
app|startup-info|GET /app/about/startup-info|Show first-run startup information
app|theme|GET /app/about/theme|Show the server theme colors
app|logo|GET /app/about/branding-logo|Download the branding logo
mealie-auth|token|POST /auth/token|Exchange a username and password for an access token
mealie-auth|oauth-login|GET /auth/oauth|Start an OIDC login
mealie-auth|oauth-callback|GET /auth/oauth/callback|Handle the OIDC callback
mealie-auth|oauth-native-config|GET /auth/oauth/native/config|Show OIDC settings for native apps
mealie-auth|oauth-native-token|POST /auth/oauth/native/token|Exchange an OIDC code for a token
mealie-auth|reverse-proxy|GET /auth/reverse-proxy|Log in through a reverse proxy header
mealie-auth|refresh|POST /auth/refresh|Refresh the current access token
mealie-auth|logout|POST /auth/logout|Log out the current session
users|register|POST /users/register|Register a new user
users|me|GET /users/self|Show the current user
users|my-ratings|GET /users/self/ratings|List your recipe ratings
users|my-rating|GET /users/self/ratings/{}|Show your rating for one recipe
users|my-favorites|GET /users/self/favorites|List your favorite recipes
users|set-password|PUT /users/password|Change your password
users|update|PUT /users/{}|Update a user profile
users|forgot-password|POST /users/forgot-password|Request a password reset email
users|reset-password|POST /users/reset-password|Reset a password with a reset token
users|upload-avatar|POST /users/{}/image|Upload a user avatar
users|ratings|GET /users/{}/ratings|List a user's recipe ratings
users|favorites|GET /users/{}/favorites|List a user's favorite recipes
users|rate|POST /users/{}/ratings/{}|Set a user's rating for a recipe
users|add-favorite|POST /users/{}/favorites/{}|Add a recipe to a user's favorites
users|remove-favorite|DELETE /users/{}/favorites/{}|Remove a recipe from a user's favorites
api-tokens|create|POST /users/api-tokens|Create a long-lived API token
api-tokens|delete|DELETE /users/api-tokens/{}|Delete an API token
cookbooks|update-many|PUT /households/cookbooks|Update several cookbooks
cookbooks|pdf|GET /households/cookbooks/{}/pdf|Download a cookbook as PDF
notifications|test|POST /households/events/notifications/{}/test|Send a test event notification
recipe-actions|trigger|POST /households/recipe-actions/{}/trigger/{}|Trigger a recipe action for a recipe
households|mine|GET /households/self|Show your household
households|recipe|GET /households/self/recipes/{}|Show your household's data for a recipe
households|members|GET /households/members|List household members
households|preferences|GET /households/preferences|Show household preferences
households|set-preferences|PUT /households/preferences|Update household preferences
households|set-permissions|PUT /households/permissions|Set a member's permissions
households|statistics|GET /households/statistics|Show household statistics
invitations|email|POST /households/invitations/email|Email a household invitation
shopping-lists|set-label-order|PUT /households/shopping/lists/{}/label-settings|Set the label order of a shopping list
shopping-lists|add-recipes|POST /households/shopping/lists/{}/recipe|Add ingredients of several recipes to a list
shopping-lists|add-recipe|POST /households/shopping/lists/{}/recipe/{}|Add one recipe's ingredients to a list
shopping-lists|remove-recipe|POST /households/shopping/lists/{}/recipe/{}/delete|Remove a recipe's ingredients from a list
shopping-items|update-many|PUT /households/shopping/items|Update several shopping list items
shopping-items|delete-many|DELETE /households/shopping/items|Delete several shopping list items
shopping-items|create-many|POST /households/shopping/items/create-bulk|Create several shopping list items
webhooks|rerun|POST /households/webhooks/rerun|Rerun today's webhooks
webhooks|test|POST /households/webhooks/{}/test|Fire a webhook test
meal-plan-ical|token|GET /households/mealplans/ical|Show the meal plan calendar feed token
meal-plan-ical|create|POST /households/mealplans/ical|Create a meal plan calendar feed token
meal-plan-ical|delete|DELETE /households/mealplans/ical|Delete the meal plan calendar feed token
meal-plan-ical|feed|GET /households/mealplans/ical/{}|Fetch the meal plan calendar feed
meal-plans|today|GET /households/mealplans/today|List today's planned meals
meal-plans|random|POST /households/mealplans/random|Add a random meal to the plan
meal-plans|reorder|PUT /households/mealplans/reorder|Reorder meal plan entries
ai-providers|create|POST /groups/ai-providers/providers|Add an AI provider
ai-providers|test|POST /groups/ai-providers/providers/test|Test an AI provider configuration
ai-providers|test-saved|POST /groups/ai-providers/providers/{}/test|Test a saved AI provider
ai-providers|get|GET /groups/ai-providers/providers/{}|Get an AI provider
ai-providers|update|PUT /groups/ai-providers/providers/{}|Update an AI provider
ai-providers|delete|DELETE /groups/ai-providers/providers/{}|Delete an AI provider
ai-providers|settings|GET /groups/ai-providers/settings|Show AI provider settings
ai-providers|set-settings|PUT /groups/ai-providers/settings|Update AI provider settings
ai-prompts|list|GET /groups/ai-providers/prompts|List AI prompts
ai-prompts|update|PUT /groups/ai-providers/prompts/{}|Override an AI prompt
ai-prompts|reset|DELETE /groups/ai-providers/prompts/{}|Reset an AI prompt to its default
groups|households|GET /groups/households|List households in your group
groups|household|GET /groups/households/{}|Get a household in your group
groups|mine|GET /groups/self|Show your group
groups|members|GET /groups/members|List group members
groups|member|GET /groups/members/{}|Get a group member
groups|preferences|GET /groups/preferences|Show group preferences
groups|set-preferences|PUT /groups/preferences|Update group preferences
groups|storage|GET /groups/storage|Show group storage use
groups|seed-foods|POST /groups/seeders/foods|Seed the standard food list
groups|seed-units|POST /groups/seeders/units|Seed the standard unit list
migrations|start|POST /groups/migrations|Import recipes from another app
labels|empty|GET /groups/labels/empty|List unused labels
labels|merge|POST /groups/labels/merge|Merge one label into another
categories|empty|GET /organizers/categories/empty|List unused categories
categories|merge|POST /organizers/categories/merge|Merge one category into another
categories|by-slug|GET /organizers/categories/slug/{}|Get a category by slug
tags|empty|GET /organizers/tags/empty|List unused tags
tags|merge|POST /organizers/tags/merge|Merge one tag into another
tags|by-slug|GET /organizers/tags/slug/{}|Get a tag by slug
tools|empty|GET /organizers/tools/empty|List unused kitchen tools
tools|merge|POST /organizers/tools/merge|Merge one kitchen tool into another
tools|by-slug|GET /organizers/tools/slug/{}|Get a kitchen tool by slug
foods|empty|GET /foods/empty|List unused foods
foods|merge|PUT /foods/merge|Merge one food into another
units|merge|PUT /units/merge|Merge one unit into another
parser|ingredient|POST /parser/ingredient|Parse one ingredient line
parser|ingredients|POST /parser/ingredients|Parse several ingredient lines
recipe-exports|formats|GET /recipes/exports|List recipe export formats
recipe-exports|get|GET /recipes/{}/exports|Export one recipe
recipe-exports|pdf|GET /recipes/{}/exports/pdf|Export one recipe as PDF
recipes|test-scrape|POST /recipes/test-scrape-url|Test what the scraper reads from a URL
recipes|import-data|POST /recipes/create/html-or-json|Import a recipe from HTML or JSON
recipes|import-data-stream|POST /recipes/create/html-or-json/stream|Import from HTML or JSON with progress events
recipes|import-url|POST /recipes/create/url|Import a recipe from a URL
recipes|import-url-stream|POST /recipes/create/url/stream|Import from a URL with progress events
recipes|import-urls|POST /recipes/create/url/bulk|Import recipes from several URLs
recipes|import-ai|POST /recipes/create/ai|Create a recipe with AI from text or images (needs an AI provider)
recipes|import-ai-stream|POST /recipes/create/ai/stream|Create a recipe with AI with progress events (needs an AI provider)
recipes|import-zip|POST /recipes/create/zip|Import a recipe from a zip archive
recipes|update-many|PUT /recipes|Replace several recipes
recipes|patch-many|PATCH /recipes|Patch several recipes
recipes|suggest|GET /recipes/suggestions|Suggest recipes from foods and tools on hand
recipes|duplicate|POST /recipes/{}/duplicate|Duplicate a recipe
recipes|last-made|PATCH /recipes/{}/last-made|Set when a recipe was last made
recipes|comments|GET /recipes/{}/comments|List a recipe's comments
recipe-images|fetch|POST /recipes/{}/image|Set a recipe image from a URL
recipe-images|upload|PUT /recipes/{}/image|Upload a recipe image
recipe-images|delete|DELETE /recipes/{}/image|Delete a recipe image
recipe-assets|upload|POST /recipes/{}/assets|Upload a recipe asset file
recipe-assets|fetch|POST /recipes/{}/assets/url|Add a recipe asset from a URL
recipe-bulk|tag|POST /recipes/bulk-actions/tag|Tag many recipes
recipe-bulk|categorize|POST /recipes/bulk-actions/categorize|Categorize many recipes
recipe-bulk|settings|POST /recipes/bulk-actions/settings|Change settings on many recipes
recipe-bulk|delete|POST /recipes/bulk-actions/delete|Delete many recipes
recipe-bulk|export|POST /recipes/bulk-actions/export|Export many recipes
recipe-bulk|exports|GET /recipes/bulk-actions/export|List bulk exports
recipe-bulk|download|GET /recipes/bulk-actions/export/{}/download|Download a bulk export
recipe-bulk|purge-exports|DELETE /recipes/bulk-actions/export/purge|Delete old bulk exports
shared-links|view|GET /recipes/shared/{}|View a shared recipe
shared-links|view-zip|GET /recipes/shared/{}/zip|Download a shared recipe as zip
timeline|set-image|PUT /recipes/timeline/events/{}/image|Set a timeline event image
admin-backups|upload|POST /admin/backups/upload|Upload a backup file
admin-backups|restore|POST /admin/backups/{}/restore|Restore the server from a backup
admin-users|unlock|POST /admin/users/unlock|Unlock locked users
admin-users|reset-token|POST /admin/users/password-reset-token|Create a password reset token for a user
admin-system|about|GET /admin/about|Show server details
admin-system|statistics|GET /admin/about/statistics|Show server statistics
admin-system|check|GET /admin/about/check|Check server configuration
admin-system|email-check|GET /admin/email|Check email configuration
admin-system|email-test|POST /admin/email|Send a test email
admin-system|debug-ai|POST /admin/debug/openai/{}|Debug an AI provider
admin-maintenance|summary|GET /admin/maintenance|Show maintenance summary
admin-maintenance|storage|GET /admin/maintenance/storage|Show storage details
admin-maintenance|clean-images|POST /admin/maintenance/clean/images|Delete unused recipe images
admin-maintenance|clean-temp|POST /admin/maintenance/clean/temp|Delete temporary files
admin-maintenance|clean-recipe-folders|POST /admin/maintenance/clean/recipe-folders|Delete orphaned recipe folders
admin-ai|create-provider|POST /admin/groups/{}/ai-providers/providers|Add an AI provider to a group
admin-ai|get-provider|GET /admin/groups/{}/ai-providers/providers/{}|Get a group's AI provider
admin-ai|update-provider|PUT /admin/groups/{}/ai-providers/providers/{}|Update a group's AI provider
admin-ai|delete-provider|DELETE /admin/groups/{}/ai-providers/providers/{}|Delete a group's AI provider
admin-ai|prompts|GET /admin/groups/{}/ai-providers/prompts|List a group's AI prompts
admin-ai|update-prompt|PUT /admin/groups/{}/ai-providers/prompts/{}|Override a group's AI prompt
admin-ai|reset-prompt|DELETE /admin/groups/{}/ai-providers/prompts/{}|Reset a group's AI prompt
explore|foods|GET /explore/groups/{}/foods|List a public group's foods
explore|food|GET /explore/groups/{}/foods/{}|Get a public food
explore|households|GET /explore/groups/{}/households|List a public group's households
explore|household|GET /explore/groups/{}/households/{}|Get a public household
explore|labels|GET /explore/groups/{}/labels|List a public group's labels
explore|label|GET /explore/groups/{}/labels/{}|Get a public label
explore|categories|GET /explore/groups/{}/organizers/categories|List a public group's categories
explore|category|GET /explore/groups/{}/organizers/categories/{}|Get a public category
explore|tags|GET /explore/groups/{}/organizers/tags|List a public group's tags
explore|tag|GET /explore/groups/{}/organizers/tags/{}|Get a public tag
explore|tools|GET /explore/groups/{}/organizers/tools|List a public group's kitchen tools
explore|tool|GET /explore/groups/{}/organizers/tools/{}|Get a public kitchen tool
explore|cookbooks|GET /explore/groups/{}/cookbooks|List a public group's cookbooks
explore|cookbook|GET /explore/groups/{}/cookbooks/{}|Get a public cookbook
explore|recipes|GET /explore/groups/{}/recipes|List a public group's recipes
explore|suggest|GET /explore/groups/{}/recipes/suggestions|Suggest public recipes
explore|recipe|GET /explore/groups/{}/recipes/{}|Get a public recipe
media|recipe-image|GET /media/recipes/{}/images/{}|Download a recipe image
media|timeline-image|GET /media/recipes/{}/images/timeline/{}/{}|Download a timeline image
media|recipe-asset|GET /media/recipes/{}/assets/{}|Download a recipe asset
media|user-image|GET /media/users/{}/{}|Download a user image
media|validation-text|GET /media/docker/validate.txt|Fetch the media validation file
utils|download|GET /utils/download|Download a file by file token
"""

METHODS = ("get", "post", "put", "patch", "delete")

LIVE_TEST_EXTENSIONS = {
    "app_logo": ("x-live-dogfood-requires-tier", "custom-logo"),
    "mealie_auth_reverse_proxy": ("x-live-dogfood-requires-tier", "reverse-proxy"),
    "mealie_auth_oauth_callback": ("x-live-dogfood-requires-tier", "browser"),
    "mealie_auth_oauth_login": ("x-live-dogfood-requires-tier", "browser"),
    "media_validation_text": ("x-live-dogfood-requires-tier", "docker-validation"),
    "utils_download": ("x-happy-args", "--token=example-value"),
}


def normalize(path):
    return re.sub(r"\{[^}]+\}", "{}", path.removeprefix("/api"))


def article(noun):
    return "an" if noun[0] in "aeiou" else "a"


def build_table():
    table = {}
    for resource, base, one, many in CRUD:
        rows = [
            ("GET", base, "list", f"List {many}"),
            ("POST", base, "create", f"Create {article(one)} {one}"),
            ("GET", base + "/{}", "get", f"Get {article(one)} {one}"),
            ("PUT", base + "/{}", "update", f"Update {article(one)} {one}"),
            ("PATCH", base + "/{}", "patch", f"Patch {article(one)} {one}"),
            ("DELETE", base + "/{}", "delete", f"Delete {article(one)} {one}"),
        ]
        for method, path, verb, summary in rows:
            table[(method, path)] = (resource, verb, summary)
    for line in EXTRA.strip().splitlines():
        resource, verb, operation, summary = line.split("|")
        method, path = operation.split(" ", 1)
        table[(method, path)] = (resource, verb, summary)
    return table


def main():
    source, target = sys.argv[1], sys.argv[2]
    with open(source) as handle:
        spec = json.load(handle)
    table = build_table()
    unmapped = []
    seen = {}
    for path, item in spec["paths"].items():
        for method, operation in item.items():
            if method not in METHODS:
                continue
            entry = table.get((method.upper(), normalize(path)))
            if entry is None:
                unmapped.append(f"{method.upper()} {path}")
                continue
            resource, verb, summary = entry
            identifier = f"{resource}_{verb}".replace("-", "_")
            if identifier in seen:
                sys.exit(f"duplicate name {identifier}: {seen[identifier]} and {method} {path}")
            seen[identifier] = f"{method} {path}"
            operation["x-pp-resource"] = resource.replace("-", "_")
            operation["operationId"] = identifier
            operation["summary"] = summary
            if identifier in LIVE_TEST_EXTENSIONS:
                key, value = LIVE_TEST_EXTENSIONS[identifier]
                operation[key] = value
    if unmapped:
        sys.exit("unmapped operations:\n" + "\n".join(unmapped))
    with open(target, "w") as handle:
        json.dump(spec, handle, indent=1)
    print(f"named {len(seen)} operations")


main()
