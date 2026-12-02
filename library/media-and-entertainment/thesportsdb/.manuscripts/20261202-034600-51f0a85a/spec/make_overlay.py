"""
Build the TheSportsDB v1 overlay spec from the official v1 OpenAPI file.
"""
import sys, yaml, copy

src, out = sys.argv[1], sys.argv[2]
d = yaml.safe_load(open(src))

d["info"]["title"] = "TheSportsDB"
d["info"]["x-api-name"] = "thesportsdb"
d["info"]["x-display-name"] = "TheSportsDB"
d["info"]["x-website"] = "https://www.thesportsdb.com"
d["info"]["description"] = (
    "TheSportsDB v1 API: leagues, teams, players, events, venues, tables, TV and highlights. "
    "The free shared key 123 works without sign-up; set THESPORTSDB_API_KEY to use a premium key."
)
d["servers"] = [{
    "url": "https://www.thesportsdb.com/api/v1/json/{apikey}",
    "description": "TheSportsDB API v1",
    "variables": {"apikey": {"default": "123", "description": "Free shared key 123, or a premium key."}},
}]
d["x-path-template-env-vars"] = {"apikey": {"env": "THESPORTSDB_API_KEY"}}
d["x-pp-default-rate-limit"] = 0.5  # free tier: 30 requests per minute
d["category"] = "media-and-entertainment"

# operation path -> (resource, operationId, {wire: (public name, required or None)})
plan = {
    "/searchteams.php": ("teams", "search", {"t": ("name", None)}),
    "/lookupteam.php": ("teams", "get", {}),
    "/lookupequipment.php": ("teams", "equipment", {}),
    "/search_all_teams.php": ("teams", "list", {"l": ("league", False), "c": ("country", None), "s": ("sport", None)}),
    "/lookup_all_players.php": ("teams", "players", {}),
    "/eventsnext.php": ("teams", "next", {}),
    "/eventslast.php": ("teams", "last", {}),
    "/searchplayers.php": ("players", "search", {"p": ("name", None)}),
    "/lookupplayer.php": ("players", "get", {}),
    "/lookuphonours.php": ("players", "honours", {}),
    "/lookupformerteams.php": ("players", "former_teams", {}),
    "/lookupmilestones.php": ("players", "milestones", {}),
    "/lookupcontracts.php": ("players", "contracts", {}),
    "/searchevents.php": ("events", "search", {"e": ("name", None), "s": ("season", None), "d": ("date", None), "f": ("filename", None)}),
    "/lookupevent.php": ("events", "get", {}),
    "/eventresults.php": ("events", "results", {}),
    "/lookuplineup.php": ("events", "lineup", {}),
    "/lookuptimeline.php": ("events", "timeline", {}),
    "/lookupeventstats.php": ("events", "stats", {}),
    "/lookuptv.php": ("events", "tv", {}),
    "/eventsday.php": ("events", "day", {"d": ("date", None), "s": ("sport", None), "l": ("league", None)}),
    "/eventsseason.php": ("events", "season", {"s": ("season", None)}),
    "/eventstv.php": ("events", "tv_schedule", {"d": ("date", True), "a": ("country", None), "s": ("sport", None)}),
    "/eventshighlights.php": ("events", "highlights", {"d": ("date", None), "l": ("league", None), "s": ("sport", None)}),
    "/lookupleague.php": ("leagues", "get", {}),
    "/lookuptable.php": ("leagues", "table", {"l": ("league", None), "s": ("season", None)}),
    "/all_leagues.php": ("leagues", "all", {}),
    "/search_all_leagues.php": ("leagues", "list", {"s": ("sport", None), "c": ("country", None)}),
    "/search_all_seasons.php": ("leagues", "seasons", {}),
    "/eventsnextleague.php": ("leagues", "next", {}),
    "/eventspastleague.php": ("leagues", "past", {}),
    "/searchvenues.php": ("venues", "search", {"v": ("name", None)}),
    "/lookupvenue.php": ("venues", "get", {}),
    "/all_sports.php": ("sports", "list", {}),
    "/all_countries.php": ("countries", "list", {}),
}

def id_param(desc, example):
    return {"name": "id", "in": "query", "required": True, "schema": {"type": "integer"},
            "description": desc, "example": example}

generic = {"200": {"description": "Successful Response",
                   "content": {"application/json": {"schema": {"type": "object", "additionalProperties": True}}}}}
# Documented on the docs page but missing from the official v1 spec.
d["paths"]["/playerresults.php"] = {"get": {"summary": "Player Results", "description": "All results for a player by player ID.",
    "parameters": [id_param("Unique identifier for the player.", 34160573)], "responses": generic}}
d["paths"]["/lookupplayerstats.php"] = {"get": {"summary": "Player Statistics", "description": "Statistics for a player by player ID.",
    "parameters": [id_param("Unique identifier for the player.", 34146304)], "responses": generic}}
plan["/playerresults.php"] = ("players", "results", {})
plan["/lookupplayerstats.php"] = ("players", "stats", {})

missing = set(d["paths"]) - set(plan)
assert not missing, missing

for path, (res, opid, renames) in plan.items():
    op = d["paths"][path]["get"]
    op["operationId"] = opid
    op["x-pp-resource"] = res
    op.pop("tags", None)
    for p in op.get("parameters", []):
        wire = p["name"]
        if wire in renames:
            public, req = renames[wire]
            p["name"] = public
            p["x-url-name"] = wire
            if req is not None:
                p["required"] = req

# eventstv: documented channel filters missing from the spec.
d["paths"]["/eventstv.php"]["get"]["parameters"] += [
    {"name": "channel", "in": "query", "required": False, "x-url-name": "c", "schema": {"type": "string"},
     "description": "Channel name, for example Peacock_Premium.", "example": "Peacock_Premium"},
    {"name": "channel_id", "in": "query", "required": False, "x-url-name": "id", "schema": {"type": "integer"},
     "description": "Channel ID.", "example": 7000},
]

yaml.safe_dump(d, open(out, "w"), sort_keys=False, allow_unicode=True, width=200)
print("wrote", out, len(d["paths"]), "paths")

# Learn vocabulary. Canonical names were checked against lookupleague on 2026-12-02.
d = yaml.safe_load(open(out))
d["x-learn"] = {
    "entity_lookup_seeds": {
        "league": [
            {"canonical": "English Premier League", "aliases": ["premier league", "epl"]},
            {"canonical": "NBA", "aliases": ["national basketball association"]},
            {"canonical": "NFL", "aliases": ["national football league"]},
            {"canonical": "MLB", "aliases": ["major league baseball"]},
            {"canonical": "NHL", "aliases": ["national hockey league"]},
            {"canonical": "Spanish La Liga", "aliases": ["la liga", "laliga"]},
            {"canonical": "German Bundesliga", "aliases": ["bundesliga"]},
            {"canonical": "Italian Serie A", "aliases": ["serie a"]},
            {"canonical": "French Ligue 1", "aliases": ["ligue 1"]},
            {"canonical": "UEFA Champions League", "aliases": ["champions league", "ucl"]},
        ]
    },
    "synonyms": {"fixtures": "schedule", "standings": "table"},
}
yaml.safe_dump(d, open(out, "w"), sort_keys=False, allow_unicode=True, width=200)
print("added x-learn")

# Fix spec descriptions that were copied wrong in the official spec.
d = yaml.safe_load(open(out))
fixes = {
    "/eventshighlights.php": "YouTube highlight links for events on a date, optionally filtered by league ID or sport.",
    "/lookuptable.php": "League table for a league ID, optionally for a season (seasons only for featured soccer leagues).",
    "/lookupequipment.php": "Current and past kits of a team, by team ID.",
    "/lookuphonours.php": "Honours a player won, by player ID.",
    "/lookupformerteams.php": "Teams a player played for before, by player ID.",
    "/lookupmilestones.php": "Milestones of a player, by player ID.",
    "/lookupcontracts.php": "Contracts of a player, by player ID.",
    "/lookuptv.php": "TV channels showing an event, by event ID.",
    "/eventsnext.php": "Next events for a team, by team ID. The free key lists home games only.",
    "/eventslast.php": "Last events for a team, by team ID. The free key lists home games only.",
    "/lookupvenue.php": "Details of a venue, by venue ID.",
}
for path, text in fixes.items():
    d["paths"][path]["get"]["description"] = text
    d["paths"][path]["get"]["summary"] = text.split(",")[0].split(".")[0]
for path, item in d["paths"].items():
    op = item["get"]
    for k in ("description", "summary"):
        if isinstance(op.get(k), str):
            op[k] = op[k].replace("it's ", "its ").replace("schedual", "schedule")
yaml.safe_dump(d, open(out, "w"), sort_keys=False, allow_unicode=True, width=200)
print("fixed descriptions")

# Date params: plain YYYY-MM-DD examples. With "format: date" the generator
# builds a test value with a time part, and TheSportsDB answers that with an empty body.
d = yaml.safe_load(open(out))
for path, item in d["paths"].items():
    for p in item["get"].get("parameters", []):
        sch = p.get("schema", {})
        if sch.get("format") == "date":
            sch.pop("format")
            sch["pattern"] = r"^\d{4}-\d{2}-\d{2}$"
            p["example"] = "2026-12-01"
yaml.safe_dump(d, open(out, "w"), sort_keys=False, allow_unicode=True, width=200)
print("date examples set")

# eventstv with no filter returns an empty body; the test call needs a date.
d = yaml.safe_load(open(out))
op = d["paths"]["/eventstv.php"]["get"]
op["x-happy-args"] = "--date=2026-12-01"
op["description"] = op["description"].rstrip(".") + ". A date is required: without filters TheSportsDB returns an empty body."
yaml.safe_dump(d, open(out, "w"), sort_keys=False, allow_unicode=True, width=200)
print("eventstv happy args set")

# The catalogue lists need no filter, so the default sync can use them.
d = yaml.safe_load(open(out))
for path in ("/all_sports.php", "/all_countries.php", "/all_leagues.php"):
    d["paths"][path]["x-pp-syncable"] = True
yaml.safe_dump(d, open(out, "w"), sort_keys=False, allow_unicode=True, width=200)
print("catalogue lists syncable")

# Tell the generator each list's ID field, so rows are stored by their real ID.
d = yaml.safe_load(open(out))
ids = {"events": "idEvent", "teams": "idTeam", "players": "idPlayer", "venues": "idVenue", "leagues": "idLeague"}
for path, item in d["paths"].items():
    res = item["get"].get("x-pp-resource")
    if res in ids and path not in ("/lookuptable.php", "/search_all_seasons.php"):
        item["x-resource-id"] = ids[res]
d["paths"]["/eventsnext.php"]["x-resource-id"] = "idEvent"
d["paths"]["/eventslast.php"]["x-resource-id"] = "idEvent"
d["paths"]["/eventsnextleague.php"]["x-resource-id"] = "idEvent"
d["paths"]["/eventspastleague.php"]["x-resource-id"] = "idEvent"
d["paths"]["/lookup_all_players.php"]["x-resource-id"] = "idPlayer"
d["paths"]["/all_sports.php"]["x-resource-id"] = "idSport"
yaml.safe_dump(d, open(out, "w"), sort_keys=False, allow_unicode=True, width=200)
print("resource ids set")
