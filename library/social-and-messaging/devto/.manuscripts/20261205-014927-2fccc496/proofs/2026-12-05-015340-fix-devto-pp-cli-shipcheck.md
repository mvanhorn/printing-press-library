# devto-pp-cli shipcheck

- Loop 1: 6/7 legs PASS; validate-narrative FAIL (stale build/stage binary left over from a refused regen; sources had older mtimes after restoring the preserved snapshot, so the leg sampled scaffold commands without --limit). Scorecard leg rebuilt the stage.
- Loop 2: 7/7 legs PASS (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard).
- Verify: PASS. Dogfood: PASS (5/5 paths valid, 0 dead flags/functions, 9/9 examples, 7/7 novel features). Live sample probe: 7/7.
- Scorecard: 96/100 Grade A (Cache Freshness 5/10 by design: cache freshness left disabled for a rate-limited API; MCP token efficiency 7/10).
- Novel-feature behavior sampled live (see build log acceptance section).

Verdict: ship

## Re-run after review fixes (phases 14-17)
shipcheck4: Verdict PASS (7/7 legs), scorecard 96/100 Grade A. One intermediate fail (unverified host literal www.dev.to in parseArticleRef) fixed by normalizing the www. prefix.
