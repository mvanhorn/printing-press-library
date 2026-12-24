# Phase 5 acceptance: bluesky-pp-cli

Level: full (lane policy rev 2). Auth: none (public AppView).
Command: `cli-printing-press dogfood --live --allow-destructive --level full --research-dir <run> --write-acceptance <proofs>/phase5-acceptance.json`
The runner scopes HOME to a temp dir; the API has no write endpoints, so --allow-destructive only lets local-store writers (fresh, graph diff, framework commands) run for real inside that sandbox.

Result: PASS, 163/163 matrix tests, 0 failed, 191 skipped (no derivable inputs or no positional), no hollow features. Live happy paths recorded for fresh and graph diff.

Fixes made during this phase:
- Run 1: 4 failures (actor search and actor typeahead happy_path/json_fidelity, HTTP 400). The lexicon marks `q` optional, but the AppView rejects requests without it. `q` is now required in the converter, spec, CLI commands, and MCP tools.
- Run 2: 145/145 pass, but fresh and graph diff were hollow because they only ran as dry runs. Both now carry pp:live-happy-path.
- Run 3: 163/163 pass.
