# Polish

Run by a worker agent following the printing-press-polish skill, mid-pipeline.

Scorecard 97 -> 98. Verify 100% -> 100%. Tools-audit pending 0 -> 0. gosec findings only in generated files.
Fixes: README Cookbook section; admin-only output examples replaced; auth text mentions MEALIE_BASE_URL; restored the CA/TLS paragraph removed by dogfood resync.
No .go file changed. ship_recommendation: ship.

Skipped/notes: dupes merge direction for alias matches is questionable (suggest-only); output review was done inline by the worker, the independent review ran in phase 4.85; dogfood SKILL resync drops the CA/TLS paragraph (retro candidate).
