# Phase 4.85 agentic output review: capturekit-pp-cli

Status: WARN (2 format warnings, both fixed in place)

Coverage: thin. Without a key (only the user runs live calls), live-check sampled 8 commands:
leads and spend passed on an empty store; diff and page-diff failed on 401 (no key);
history returned [] on an empty store (correct, flagged only by the query-token check);
shot, markdown and matrix were skipped (they write files and need --allow-destructive).
Relevance, ranking and matrix fan-out are covered by the user's live dogfood run (phase 18).

## Findings

1. format-bugs (warning): `leads --csv` with no rows printed "(no rows)" instead of a header,
   so `leads --csv > leads.csv` was not a valid CSV.
   Fixed: `csvHeaderOnly` in capturekit_util.go writes the header row
   (kind,value,domain,url,domains,categories,summary,analyzed_at; input,host for --missing).
2. format-bugs (warning): `spend --json` printed `since` with nanosecond padding.
   Fixed: the displayed value is RFC3339 to the second; the ledger query keeps full precision.
