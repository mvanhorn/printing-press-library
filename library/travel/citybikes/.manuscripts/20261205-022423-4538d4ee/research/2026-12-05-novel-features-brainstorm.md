# Novel features brainstorm (subagent output, condensed audit trail)

## Customer model
1. Ana, daily commuter (Barcelona, Bicing): needs a bike near home and a dock near work twice a day; operator app shows one map, full destination docks cost her time.
2. Tom, traveler: does not know which bike-share runs in each city; wants "networks in Portugal" and "nearest bike to my hotel".
3. Priya, mobility app developer: curl + jq + hand-written haversine; hits 300 req/hour while iterating; checks network health and gbfs/e-bike capability.
4. Dr. Lee, mobility researcher: cron JSON dumps to answer "is station X usually empty at 8am".

## Candidates (pre-cut)
networks find, nearest, trip, summary, history, snapshot, networks near, ebikes, networks stats, problems, wait, compare, gbfs list, stale, vehicles.

## Survivors and kills
### Survivors
nearest (10/10), networks find (9/10), summary (8/10), trip (7/10), history (6/10). All hand-code.

### Killed candidates
| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| snapshot | every live station fetch already writes snapshots | history |
| networks near | duplicate of --near-lat/--near-lng | networks find |
| ebikes | becomes nearest --ebike | nearest |
| networks stats | framework analytics covers it | networks find |
| problems | subset of summary + stations filters | summary |
| wait | polling loop burns 300 req/hour | nearest |
| compare | N live calls per run under rate limit | summary |
| gbfs list | networks find --gbfs --select | networks find |
| stale | field in summary | summary |
| vehicles | becomes nearest --vehicles | nearest |
