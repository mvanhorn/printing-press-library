# Phase 4.95 code review findings (adsb-lol)

Fixed:
- P1 splitLegs merged a short ground stop after taxi into the next leg; now tracks airborne state per leg and drops ground-only segments (test added).
- P1 printAutoTable truncated ISO timestamps to the date; novel tables format times with tableTime.
- P2 whois: hex-miss retries as callsign for 3-letter prefixes, non-404 trace errors classified, live_matches count, nil alt not printed.
- P2 near-airport: nil distances sorted last, stricter not-found, ground/airborne/unknown state.
- P2 seen: drain rows before close, negative --limit is a usage error, missing DB prints hint and [].
- P2 cleanRemote strips Cf and replacement chars; summarizeTrace keeps last_lat/last_lon at 0.
- Response cache TTL lowered from 5m to 15s for live positions (patch entry).

Not fixed (generator-owned, reported in retro):
- client.APIError.Body is printed without terminal scrubbing.

Review round 1 (Greptile on PR 2578): fixed pacer race across processes and goroutines (file lock + mutex) and flight-legs extending legs through parking time (end at touchdown). Both have regression tests.
Review round 2: pacer in-process lock is now ctx-aware (channel semaphore); regression test added.
