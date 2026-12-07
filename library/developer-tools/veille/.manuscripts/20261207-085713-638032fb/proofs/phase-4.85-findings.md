# Phase 4.85 output review: veille-pp-cli

Run 20261207-085713-638032fb, 2026-12-07.

How it ran: `cli-printing-press scorecard --live-check --json` was run with the CLI pointed at a local mock of the Veille API
(VEILLE_BASE_URL=http://127.0.0.1:18765, a sandboxed HOME, a placeholder key that only reaches localhost). The real API was
not called: the user runs live tests with their own key (phase 18). The sub-skill itself was not invoked because it runs
live-check against the real API from the environment it inherits; the reviewer step was done directly on the samples below.

Samples: 7 entries, all `status: pass`. Four carried output (signup, recheck --dry-run, spend, asn); clean, kyb and preflight
passed as "graceful empty" because their example files (leads.csv, vendors.csv) do not exist in the CLI dir. Those three
were exercised by hand against the mock with sample files (clean buckets, kyb statuses, preflight fit).

Plausibility is judged on mock data, so it covers format and shape, not real-world answer quality.

## Findings (Wave B: warnings)

1. check: format, severity: warning. `spend` printed `window_days: 0` next to a `burn_per_day` computed over one full day,
   with no hint that the projection rests on minutes of history. Fixed: a note now says the runway is a rough first estimate
   when the window is under a day.
2. check: aggregation, severity: none. `asn` groups and counts add up (3 IPs over 2 ASNs; VPN and datacenter counts match
   the stored answers). No finding.
3. check: format, severity: none. `signup` output carries reused answers with `credits: 0` and `reused: true`; consistent
   with `spend` (credits_saved = reused x price). No finding.
4. check: ranking, severity: none. `spend` groups sort by credits descending. No finding.

status: WARN (1 finding, fixed)
