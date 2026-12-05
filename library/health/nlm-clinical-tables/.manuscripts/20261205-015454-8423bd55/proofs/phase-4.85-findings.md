# Phase 4.85 agentic output review findings

status: WARN (3 warnings, all fixed in-session)

1. format-bugs: identify 250.00 showed undotted code "25000" and a leading-space name. Fixed: Item.DisplayCode prefers code_dotted; Item.Name trims. Used in identify, resolve, codeset.
2. semantic-query-match: rxterms expand lipitor returned ingredients [] (brand names do not match drug_ingredients). Fixed: a `note` field explains and suggests the generic name; help text discloses it.
3. ranking: find keeps upstream per-table order, which can put loosely related items first. Fixed by disclosure in find --help (no local re-rank; order is the service's).
