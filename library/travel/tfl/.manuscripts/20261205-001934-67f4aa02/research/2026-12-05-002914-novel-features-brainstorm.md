# Novel features brainstorm (subagent ad8c6f9194cd9b0bb, 2026-12-05)
Personas: Priya (Zone 4 commuter, Elizabeth + Northern), Tom (developer building a transport agent), Dami (Santander Cycles rider), Ruth (office ops manager, daily disruption sweep + weekly look-back).
Candidates (14): next, disrupted, commute, bikes near, changed, reliability, weekend, stop resolve, interchange, lifts, crowding, night, brief, roads.
Survivors (6): next 10/10, disrupted 10/10, bikes near 9/10, commute 8/10, changed 7/10, reliability 6/10 (all hand-code).
Killed: weekend (thin date wrapper over status-by-date-range), stop resolve (dup of search + next), interchange (speculative), lifts (fragile keyword filter), crowding (sparse single endpoint), night (needs static schedule), brief (composite of survivors), roads (covered by disrupted --roads).
