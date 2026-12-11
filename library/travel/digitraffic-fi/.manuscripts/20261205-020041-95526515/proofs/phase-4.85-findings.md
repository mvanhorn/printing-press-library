# Phase 4.85 agentic output review: digitraffic-fi

Verdict: WARN, 4 findings. All 4 were fixed in place before shipcheck re-run. Decision recorded as an agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.

1. port / vessel port calls were stale or empty.
   - Cause: v2 `/api/port-call/v2/visits` is sparse and mostly far-future.
   - Fix: both commands now read the live v1 `/api/port-call/v1/port-calls` feed (agent and port ETA/ATA/ETD/ATD, berth) and fall back to v2 visits on error. The port board shows real arrivals, departures and ships in port for FIHEL and FITKU. Verified live.
2. road-weather readings carried placeholder units ("///", "***").
   - Fix: units are blanked through `cleanUnit`.
3. road camera `distance_km` was always 0.
   - This is correct: the value is the distance from the road geometry, and the cameras sit on the road. Matching is now done against pre-parsed section points. No change to semantics.
4. Trackwork disruption titles were a bare "trackwork".
   - Fix: they now read "trackwork near <nearest passenger station>".
