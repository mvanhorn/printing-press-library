# Phase 4.85 output review: chartquery-pp-cli

status: WARN (Wave B, warnings only)

Samples: shares, spend and label lint judged; plot, build and refill skipped (they write files and need --allow-destructive).
No query, aggregation or ranking commands, so relevance/ranking checks did not apply.

## Findings
1. format-bugs (warning): `spend --json` prints `since` with zero-padded nanoseconds
   (2026-12-02T12:36:13.316644000Z). Suggest RFC3339 truncated to seconds.
2. sample coverage (note): the `label lint` example points at shipping.zpl, which is absent in the
   sample dir, so live-check only saw the file-not-found path (exit 2). Extra runs on a valid ZPL
   (valid:true, exit 0) and a ZPL without ^XZ (valid:false, exit 6) behaved correctly, and spend
   logged those calls by endpoint and by day.

Live-check JSON: /private/tmp/claude-501/s/426490184052/scratchpad/output-review-livecheck.json
