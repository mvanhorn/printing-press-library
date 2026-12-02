Acceptance Report: thesportsdb (final)
  Level: Full Dogfood, run with THESPORTSDB_MIN_GAP=12s and --timeout 120s
  Tests: 224/224 passed; no hollow features
  Fixes since the quick run: recipe --select used envelope paths (events.idEvent); the CLI unwraps the envelope, so it is now idEvent,strEvent,strTimestamp,strStatus
  Finding: the shared free key 123 returns HTTP 429 at 20 and even 10 calls/minute in long runs; 5 calls/minute (12 s gap) passed cleanly
  Gate: PASS
