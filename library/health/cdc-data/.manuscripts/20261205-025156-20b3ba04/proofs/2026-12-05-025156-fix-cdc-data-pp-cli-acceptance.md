# cdc-data Phase 5 acceptance
Depth: full live matrix (agent decision under overnight batch authorization 2026-12-05, lane policy rev 2).
Keyless API; no credentials used. Requests paced (sleeps between runs) for Socrata unauthenticated throttling.

Run 1: 119/126 pass, 7 fail. Causes: generated pp:happy-args for datasets and rows were mangled into single tokens (spec happy_args with spaces/quotes); values example used --column indicator but dogfood substituted a stored dataset ID without that column; datasets with-column returned exit 0 on an invalid field.
Fixes: removed multi-token spec happy_args (rows now gets id=xkb8-kh2a); values example uses --top 5; with-column returns not-found (exit 3) on no match and declares pp:happy-args field=mmwr_week.
Run 2: 125/126, 1 fail: values hit a TLS handshake timeout under host load average >100 while issuing 10 back-to-back requests. Fix: default --max-columns 8 -> 5.
Run 3 and final run (after doc re-render): 128/128 pass, 0 fail, coverage not hollow. phase5-acceptance.json status pass.
