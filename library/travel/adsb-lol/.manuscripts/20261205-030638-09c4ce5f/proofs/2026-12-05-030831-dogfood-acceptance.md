# adsb-lol Phase 5 live dogfood acceptance

Level: full live matrix (lane policy rev 2). Keyless, read-only API; no mutations exist.
Result: 160 passed, 0 failed, 108 skipped of 160. Marker: phase5-acceptance.json status pass.

Fixes made to reach pass:
- Lookup commands returned exit 0 for malformed IDs because adsb.lol answers them with 200 and an empty body; added argument validation (exit 2). Patch lookup-argument-validation.
- adsb.lol's undocumented 30-second burst window returned 429 for back-to-back invocations; added a cross-process pacer (6.5s spacing, ADSB_LOL_MIN_INTERVAL override). Patch keyless-cross-process-pacer.

Agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

## Review round 1 (PR 2578, Greptile 4/5)

- Pacer: concurrent processes, MCP calls and sync goroutines could read the same stamp and fire together. The stamp is now read, waited on and rewritten under an exclusive flock/LockFileEx lock plus an in-process mutex. Regression tests: TestPaceKeylessConcurrentGoroutines (5 goroutines) and TestPaceKeylessAcrossProcesses (3 OS processes) assert spacing.
- flight-legs: parking time after touchdown extended the previous leg. Legs now end at the first ground point after airborne points and the next leg starts at the last ground point before takeoff. Regression test: TestSplitLegsEndsAtTouchdownNotParking.
- Full live dogfood re-run on the fixed source at publish time: 160 passed, 0 failed, 108 skipped.

## Review round 2 (PR 2578)

- Pacer: a cancelled call could wait behind another call's interval on the in-process mutex. The mutex is now a 1-slot channel semaphore selected against ctx; the file lock already polls non-blocking (LOCK_NB / LOCKFILE_FAIL_IMMEDIATELY) with a ctx check, and the interval wait is a ctx-selected timer. Regression test: TestPaceKeylessCancelledCallerReturnsPromptly (second caller with a 100ms timeout returns context.DeadlineExceeded in about 100ms).
- Full live dogfood re-run on the fixed source at publish time: 160 passed, 0 failed, 108 skipped.
