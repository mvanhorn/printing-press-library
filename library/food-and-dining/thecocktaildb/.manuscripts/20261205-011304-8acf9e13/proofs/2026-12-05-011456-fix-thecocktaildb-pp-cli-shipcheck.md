# Shipcheck: thecocktaildb-pp-cli

Loop 1: exit 1. scorecard 90/100 Grade A. Failing legs: validate-narrative (quickstart `catalog refresh` resolved against a stale staged binary), verify-skill (variadic Use strings `<ingredient...>` parsed as one positional; README troubleshoot prose put `--type` next to `catalog refresh`).
Fixes: Use strings changed to `<x> [x...]` for bar add/remove and shopping-list; troubleshoot fix text reworded; regenerated with --force (hand-authored files preserved).
Loop 2: exit 0, 7/7 legs PASS. verify PASS, dogfood WARN (2 dead generated helpers; defaultSyncResources empty because the API has no list endpoint, covered by `catalog refresh`), scorecard 90/100 Grade A, live sample probe 5/5.

Novel commands sampled live: catalog refresh stored 441 drinks; makeable --missing 1 returned Margarita and Flying Dutchman fully makeable plus near misses with the missing ingredient named; unlock ranked Olive and Pineapple juice (+2 each); pick --non-alcoholic returned a Non alcoholic drink from 40 candidates; recipe margarita --servings 2 scaled 1 1/2 oz tequila to 3 oz; shopping-list margarita mojito --servings 4 --subtract-bar summed and subtracted bar items; drinks filter with no match returns [] instead of the legacy "no data found" string.

Verdict: ship
Loop 3 (after Phase 4.8/4.9 doc fixes): exit 0, 7/7 PASS, 90/100.
Loop 4 (after Phase 4.85/4.95 fixes): exit 0, 7/7 PASS, 88/100.
Loop 6 (final, after polish): exit 0, 7/7 PASS, 88/100 (Insight capped by live-check first-use timeout).
Loop 7 (final tree, bare bar runnable): exit 0, 7/7 PASS, 88/100.
