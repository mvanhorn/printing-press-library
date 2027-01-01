# Polish: figshare-pp-cli

ship_recommendation: ship. Scorecard 96 -> 96, verify 100 -> 100, static dogfood FAIL -> PASS, tools-audit 2 -> 0 pending, gosec (hand-written) 3 -> 0. Live dogfood re-run on final tree: PASS 149/149, acceptance marker rewritten.

Fixes:
- parseFigshareRef strips a leading www. after the scheme instead of hardcoding www.doi.org prefixes (clears unverified-host dogfood failure).
- mcp-descriptions.json overrides for categories_list and licenses_list; mcp-sync run.
- verify.go: narrow #nosec for MD5 (Figshare publishes MD5 checksums) and filepath.Clean on the joined path.

Skipped (generator retro): gosec findings in generator-emitted files; which.go left unformatted by dogfood whichIndex resync; articles_files sync walker warning.
