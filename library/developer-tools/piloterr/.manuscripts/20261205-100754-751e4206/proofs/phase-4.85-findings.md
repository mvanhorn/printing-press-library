# Phase 4.85 agentic output review: piloterr-pp-cli

status: PASS (findings: none), with thin coverage.

Live sample probe: history passed; fetch, enrich, serp pages and cost failed with HTTP 401 (no API key in this session, by design); serp track and price track skipped (they write local snapshots and need --allow-destructive in the probe).

Only `history --since 7d --credits --agent` could be judged: clean JSON, correct window start, empty log is expected on a fresh store.

Reviewer note checked afterwards: keyless 401 calls are logged (verified with a scratch --home: one row, status 401, 0 credits, error text, counted under errors). The probe's empty log came from its sandboxed home.

Plausibility of fetch, enrich, serp pages, serp track, price track and cost output is left to the user's phase 18 live dogfood.
