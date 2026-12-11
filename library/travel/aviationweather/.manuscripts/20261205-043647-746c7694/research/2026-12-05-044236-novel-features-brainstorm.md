# Novel features brainstorm (subagent audit trail, condensed)

## Customer model
1. Dana, weekend GA VFR pilot (KBFI): reads METAR/TAF by hand, mental crosswind math, hunts VFR alternates when destination goes IFR.
2. Raj, Part 135 dispatcher (PNW): briefs 5-15 legs/shift across AWC tabs; no single pull of METAR+TAF+PIREP+advisories per leg; reads 6h of METARs for trends.
3. Kim, Part 107 drone operator: nearest-station wind/gust/ceiling go/no-go, Tango/convective checks.
4. Agent operator: chains 4+ single-product MCP tools and leaves TAF timing/crosswind/route-hazard math to the LLM.

## Candidates (pre-cut)
C1 brief, C2 crosswind, C3 categories, C4 taf-window, C5 trend, C6 alternates, C7 hazards, C8 hazards-at, C9 minimums, C10 density-altitude, C11 winds-aloft, C12 metar-history, C13 decode, C14 nearest, C15 obstacles-near, C16 discussion.

## Survivors
brief 9/10, taf-window 8/10, crosswind 8/10, categories 7/10, alternates 7/10, trend 6/10 (all hand-code, live).

## Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| hazards | same calls/math as brief | brief |
| hazards-at | degenerate route polygon test, thin | brief |
| minimums | composition of three survivors | taf-window |
| density-altitude | seasonal, fails weekly use | crosswind |
| winds-aloft | fragile FD text parsing, hard to verify | brief |
| metar-history | live hours/date cover 30 days; no caching live data | trend |
| decode | reimplementation; API already decodes | taf-window |
| nearest | subset of alternates | alternates |
| obstacles-near | thin wrapper of obstacle get | crosswind |
| discussion | fcstdisc get already aviation-only; else LLM | trend |
