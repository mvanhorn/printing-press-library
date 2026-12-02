"""
Re-apply the hand edits to generated files that a spec-changing regen drops.
Run from the CLI directory.
"""
def edit(p, old, new):
    s = open(p).read()
    if new in s:
        return
    assert old in s, (p, old[:60])
    open(p, "w").write(s.replace(old, new, 1))

edit("internal/client/client.go",
     "\t\taddCredential(c.Config.AuthHeader())\n\t\tc.unlockTokenState()",
     "\t\taddCredential(c.Config.AuthHeader())\n\t\t// The premium key travels in the URL path, so mask it everywhere.\n\t\taddCredential(c.Config.PremiumKey())\n\t\tc.unlockTokenState()")
edit("internal/client/url.go", '"apikey": "THESPORTSDB_APIKEY",', '"apikey": "THESPORTSDB_API_KEY",')
edit("internal/cli/helpers.go",
     'var syncScopeTemplateVars = []string{\n\t"apikey",\n}',
     '// TheSportsDB: "apikey" is a credential, so it is left out; otherwise a\n// premium key would be stored in plain text in sync_state.scope_key.\nvar syncScopeTemplateVars = []string{}')
for f in ("README.md", "SKILL.md"):
    s = open(f).read()
    open(f, "w").write(s.replace("THESPORTSDB_APIKEY", "THESPORTSDB_API_KEY"))
print("re-applied")
import re
p = "internal/cli/sync.go"
src = open(p).read()
want = ("func defaultSyncResources() []string {\n\t// TheSportsDB: the catalogue lists are the only lists that need no filter.\n"
        "\treturn []string{\n\t\t\"sports\",\n\t\t\"countries\",\n\t\t\"leagues-all-leagues-php\",\n\t}\n}")
src, n = re.subn(r"func defaultSyncResources\(\) \[\]string \{.*?\n\}", lambda m: want, src, count=1, flags=re.S)
assert n == 1, "defaultSyncResources not found"
open(p, "w").write(src)
print("default sync set")
edit("internal/cli/analytics.go",
     "\t\t\tdb, err := openAnalyticsStore(cmd.Context(), dbPath)\n\t\t\tif err != nil {\n\t\t\t\treturn err\n\t\t\t}",
     "\t\t\t// A missing store is an empty result, not a failure (Printing Press rule).\n"
     "\t\t\tif _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {\n"
     "\t\t\t\tfmt.Fprintf(cmd.ErrOrStderr(), \"no local data at %s\\nrun: thesportsdb-pp-cli sync\\n\", dbPath)\n"
     "\t\t\t\tif !wantsHumanTable(out, flags) {\n"
     "\t\t\t\t\treturn printJSONFiltered(out, map[string]any{\"count\": 0, \"resource_type\": resourceType}, flags)\n"
     "\t\t\t\t}\n"
     "\t\t\t\treturn nil\n"
     "\t\t\t}\n"
     "\t\t\tdb, err := openAnalyticsStore(cmd.Context(), dbPath)\n\t\t\tif err != nil {\n\t\t\t\treturn err\n\t\t\t}")
print("analytics empty-store edit applied")
