# lichess-pp-cli shipcheck

Run 1: FAIL (validate-narrative: 2 narrative examples used non-existent paths `users get`, `users leaderboard`; live sample: arena-recap --top 10 timed out at 10s).
Fixes: narrative examples -> `user <name>`, `player top-nb-perf-type 10 --perf-type blitz`; arena-recap examples -> --top 3.
Run 2: PASS 7/7 legs (verify, validate-narrative, dogfood, workflow-verify, apify-audit, verify-skill, scorecard). Scorecard 94/100 Grade A. Live sample probe 6/6.
