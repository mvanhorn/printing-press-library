# adsb-lol-pp-cli Absorb Manifest

Accepted under overnight batch authorization (2026-12-05), lane policy rev 2: agent decision, read-only scope, nothing requiring paid plans or keys. Optional x-api-key supported via ADSB_LOL_API_KEY but never required.

## Absorb Manifest

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Aircraft near a point | adsblol/api, ha_adsb_lol, nearPlane | (generated endpoint) v2 point | float lat/lon incl. negative longitudes, --select, table/JSON |
| 2 | Closest aircraft | adsblol/api | (generated endpoint) v2 closest | agent JSON |
| 3 | Lookup by ICAO hex | adsblol/api | (generated endpoint) v2 hex | agent JSON |
| 4 | Lookup by callsign | adsblol/api | (generated endpoint) v2 callsign | agent JSON |
| 5 | Lookup by registration | adsblol/api | (generated endpoint) v2 reg | agent JSON |
| 6 | Aircraft by type | adsblol/api | (generated endpoint) v2 type | --select to narrow large payloads |
| 7 | Aircraft by squawk | adsblol/api, nearPlane | (generated endpoint) v2 squawk | agent JSON |
| 8 | Military list | adsblol/api | (generated endpoint) v2 mil | agent JSON |
| 9 | LADD list | adsblol/api | (generated endpoint) v2 ladd | agent JSON |
| 10 | PIA list | adsblol/api | (generated endpoint) v2 pia | agent JSON |
| 11 | Airport by ICAO | adsblol/api | (generated endpoint) airport get | agent JSON |
| 12 | Network stats | adsblol/api | (generated endpoint) stats me | doctor-friendly |
| 13 | Recent / full trace | adsblol/api | (generated endpoint) trace recent / trace full | gzip handled |

Dropped: POST /api/0/routeset (live probe returned 201 with empty body), /1/aircraft-data-links (WebSocket), /0/my (browser redirect). Duplicate alias paths (/v2/sqk, /v2/icao, /v2/registration, /v2/lat/.../lon/.../dist/...) collapse into their canonical twins.

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Emergency scan | emergencies | hand-code | 10/10 | Merges 7500/7600/7700 squawk queries, dedupes by hex, annotates meaning | Use this command to find aircraft squawking emergency codes anywhere in the world right now. Do NOT use this command to find unusual traffic around a specific location; use 'notable' instead. |
| 2 | Aircraft near an airport | near-airport | hand-code | 9/10 | Chains airport lookup and point query, adds distance from field and airborne/ground split | Use this command to list all traffic around an airport by its ICAO code. Do NOT use this command to filter for only military, privacy-flagged or emergency aircraft; use 'notable' instead. |
| 3 | Aircraft whois | whois | hand-code | 9/10 | Identifier auto-detect, live state plus computed recent-trace summary and dbFlags decode | Use this command for a one-shot snapshot of one aircraft: current state plus a summary of its recent track. Do NOT use this command to break a day of flying into separate flights; use 'flight-legs' instead. |
| 4 | Notable traffic near a point | notable | hand-code | 8/10 | Regional filter over dbFlags/emergency/type that the global mil/ladd/pia lists cannot give | Use this command to find military, privacy-flagged, emergency or chosen-type aircraft near a location. Do NOT use this command for a global emergency sweep; use 'emergencies' instead. Do NOT use it to list all traffic at an airport; use 'near-airport' instead. |
| 5 | Flight legs | flight-legs | hand-code | 7/10 | Segments a readsb full trace into flights at ground transitions and time gaps | Use this command to break an aircraft's full-day trace into individual flights. Do NOT use this command for an aircraft's current state; use 'whois' instead. |
| 6 | Seen log | seen | hand-code | 6/10 | Aggregates locally stored sighting snapshots into first/last seen per airframe | none |

Stubs: none.
