# Phase 4.85 agentic output review: openbrewerydb-pp-cli

Verdict: WARN (3 findings, all addressed or documented)

1. gaps examples were in map-iteration order; now sorted by group rank (most gaps first) then name. Fixed.
2. JSON output escapes `&` as `&` in brewery names (generator printJSONFilteredKeep uses json.Marshal). Valid JSON, cosmetic; generator retro candidate.
3. hotspots grid cells can split a metro across two cells; documented in the command Long help. Tie-break on lat then lng added for deterministic ordering.
