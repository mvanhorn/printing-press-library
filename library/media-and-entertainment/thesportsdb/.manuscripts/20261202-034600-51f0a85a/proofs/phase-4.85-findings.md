# Phase 4.85 output review
status: WARN (2 of 6 commands sampled; 4 hit TheSportsDB's real 429 rate limit)
1. settle exited 0 with checked=0 when every lookup was rate-limited. FIXED: now prints the output and exits 7 (rate limit) or 5 (API error) when no game could be checked.
2. resolve per-result "source" conflicted with envelope meta.source. FIXED: renamed to "matched_from".
