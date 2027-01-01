# Polish (Phase 5.5): thecocktaildb-pp-cli

ship_recommendation: ship. Scorecard 90 -> 90 (88 under shipcheck live-check), verify 100%, gosec hand-written 5 -> 0, tools-audit 0 pending.
Fixes: explicit `_ = db.Close()` on error paths (G104, 4 sites); narrow #nosec G404 on random pick.
Post-polish fix from its plausibility note: a bar fruit (lime, lemon, orange, grapefruit) now covers "<fruit> juice" and "<fruit> peel" (TestNormSetCitrusCoversJuice).
Skipped (generator-owned): 47 gosec findings in generated files; dead generated helpers endpointPositionalArgs, retainCLIQueryParams.
Accepted: scorecard live-check caps Insight at 4/10 because first-use catalog fill (~10s at a polite 5 req/s) meets the 10s live-check budget.
Final tree after polish: shipcheck-6 exit 0 (7/7, 88/100); live dogfood full + allow-destructive (local store only) 169/169 pass after bare `bar` became runnable (shows the bar); no hollow features.
