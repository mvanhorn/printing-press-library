# Phase 4.85 agentic output review: huntapi-pp-cli

Status: WARN. There were 2 warnings and both are fixed. The review ran without an API key, so only `history` and `spend` produced output worth judging. `download` and `reconcile` were skipped because they mutate state. The `preflight` sample had no input file, and `manifest` was empty on an empty store, which is the correct result.

1. format-bugs (warning, fixed): `spend --agent` reported `meta.source: "live"` while the live call had failed and `balance.source` was `none`. Fix: the envelope source now follows the balance actually used: `live` for a live balance, `local` otherwise.
2. format-bugs (warning, fixed): `spend` said "using the latest snapshot" when no snapshot existed, and it showed "Invalid API Key" when no key was set. Fix: the snapshot fallback is only mentioned when a snapshot exists. A missing key is detected first and points to HUNTAPI_API_KEY or `auth set-token`.

Re-sample after the live dogfood, once local history holds real jobs.
