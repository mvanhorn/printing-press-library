import json, sys
src, dst = sys.argv[1], sys.argv[2]
spec = json.load(open(src))
methods = ("get", "post", "put", "patch", "delete")
spec["servers"] = [{"url": "http://localhost:9925", "description": "Set MEALIE_BASE_URL to your instance"}]
spec["info"]["x-display-name"] = "Mealie"
spec["info"]["x-website"] = "https://mealie.io"
spec["components"]["securitySchemes"] = {
    "bearerAuth": {
        "type": "http",
        "scheme": "bearer",
        "x-auth-env-vars": ["MEALIE_API_TOKEN"],
        "x-auth-instructions": "Create a long-lived API token in Mealie under your profile's API Tokens page.",
    }
}
for path, item in spec["paths"].items():
    for method, op in item.items():
        if method not in methods:
            continue
        op["security"] = [{"bearerAuth": []}] if op.get("security") else []
        if "parameters" in op:
            op["parameters"] = [p for p in op["parameters"] if p.get("name") != "accept-language"]
spec["x-cache"] = {"enabled": True, "stale_after": "6h"}
spec["x-learn"] = {
    "entity_lookup_seeds": {
        "meal_type": [
            {"canonical": "breakfast", "aliases": ["brekkie"]},
            {"canonical": "lunch", "aliases": ["midday meal"]},
            {"canonical": "dinner", "aliases": ["supper", "tea time"]},
            {"canonical": "side", "aliases": ["side dish"]},
        ]
    },
    "synonyms": {"groceries": "shopping", "grocery": "shopping"},
}
json.dump(spec, open(dst, "w"), indent=1)
