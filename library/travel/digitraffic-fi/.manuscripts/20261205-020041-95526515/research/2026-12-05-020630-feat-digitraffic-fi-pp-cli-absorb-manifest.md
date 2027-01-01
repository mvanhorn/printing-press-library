# Digitraffic Finland Absorb Manifest

Accepted under lane policy rev 2: agent decision under overnight batch authorization (2026-12-05). Read-only scope; nothing dropped for keys (API is keyless). Endpoint set curated to non-deprecated JSON surfaces (DATEX2/XML/CSV/ZIP/GTFS/SIRI variants, history dumps, version-polling feeds excluded).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-----------|-------------------|-------------|
| 1 | Live station board (departures/arrivals) | junalahdot.fi / digitraffic PyPI live_trains | (generated endpoint) live-trains station | --json/--select, agent-native |
| 2 | Trains between two stations | Junat app | (generated endpoint) live-trains route | scriptable |
| 3 | Train by number + date | digitraffic PyPI get_train | (generated endpoint) trains get | typed exit codes |
| 4 | Latest train by number | rata API | (generated endpoint) trains latest | |
| 5 | Trains for a date | rata API | (generated endpoint) trains by-date | |
| 6 | Train composition (cars, locos) | rata API | (generated endpoint) compositions get | |
| 7 | Compositions for a date | rata API | (generated endpoint) compositions by-date | |
| 8 | Live GPS train locations | node-digitraffic | (generated endpoint) train-locations latest | |
| 9 | Train tracking (track section events) | rata API | (generated endpoint) train-tracking latest | |
| 10 | Station metadata list | digitraffic PyPI stations | (generated endpoint) metadata stations | synced + FTS searchable |
| 11 | Operators, train types/categories, cause codes | rata API | (generated endpoint) metadata operators | synced |
| 12 | Rail traffic restriction notifications | rata API | (generated endpoint) rail-restrictions list | |
| 13 | Trackwork notifications | rata API | (generated endpoint) trackwork list | |
| 14 | Rail passenger information (active) | rata API | (generated endpoint) passenger-information active | |
| 15 | Road weather stations + data | liikennetilanne.fintraffic.fi | (generated endpoint) weather stations / data | |
| 16 | Road weather forecasts by section | tie API | (generated endpoint) weather forecast-sections | |
| 17 | Weathercam stations + image URLs | liikennetilanne | (generated endpoint) weathercams list | |
| 18 | Traffic announcements (incidents) | liikennetilanne | (generated endpoint) traffic announcements | |
| 19 | Roadworks | liikennetilanne | (generated endpoint) traffic roadworks | |
| 20 | Weight restrictions / exempted transports | tie API | (generated endpoint) traffic weight-restrictions | |
| 21 | TMS (traffic measurement) stations + data | tie API | (generated endpoint) tms stations / data | |
| 22 | Variable message signs | tie API | (generated endpoint) signs list | |
| 23 | AIS vessel latest locations | node-digitraffic / marinetraffic-like | (generated endpoint) ais locations | |
| 24 | AIS vessel metadata | meri API | (generated endpoint) ais vessels | synced |
| 25 | Port-call visits | meri API | (generated endpoint) port-calls visits | |
| 26 | Ports (locodes) | meri API | (generated endpoint) port-calls ports | synced |
| 27 | Winter navigation (icebreakers, restrictions) | meri API | (generated endpoint) winter-navigation vessels / locations | |
| 28 | Aids-to-navigation faults | meri API | (generated endpoint) aton faults | |

### Transcendence (only possible with our approach)
| # | Feature | Command | Score | Buildability | Why Only We Can Do This | Long Description |
|---|---------|---------|-------|--------------|------------------------|------------------|
| 1 | Station board with name lookup and delay math | board | 10/10 | hand-code | Resolves station names to codes and flattens live-trains timetables to one row per train with delay minutes, track and cancellation | Use this command for every train at one station, or between two stations with --to. Do NOT use it to follow one specific train across its route; use 'train' instead. |
| 2 | One-shot train status | train | 10/10 | hand-code | Joins train timetable, composition and latest GPS fix, decoding cause codes | Use this command for one train's status, composition and position. Do NOT use it to list what departs from a station; use 'board' instead. |
| 3 | Road weather and cameras near a place | road-weather near | 8/10 | hand-code | Ranks road weather stations and weathercams by haversine distance and fetches live data for the nearest | Use this command for conditions around a point or town. Do NOT use it for a whole road; use 'road' instead. |
| 4 | Road conditions by road number | road | 7/10 | hand-code | Joins forecast sections, traffic announcements/roadworks and weathercams for one road number | Use this command for one numbered road end to end. Do NOT use it for conditions around one point; use 'road-weather near' instead. For combined rail and road incidents around a place, use 'disruptions'. |
| 5 | Vessel lookup | vessel | 8/10 | hand-code | Resolves a vessel name to MMSI and joins AIS position, metadata and port-call visits | Use this command to follow one ship. Do NOT use it to see everything arriving at a port; use 'port' instead. |
| 6 | Port arrivals and departures board | port | 7/10 | hand-code | Joins port-call visits with AIS vessel metadata and winter-navigation restrictions for one port | Use this command for what is due in or out of one port. Do NOT use it to track one named vessel; use 'vessel' instead. |
| 7 | Cross-mode disruptions near a place | disruptions | 6/10 | hand-code | Merges rail passenger information, rail restrictions/trackwork and road announcements/roadworks filtered by distance | Use this command for all active incidents around one place across rail and road. Do NOT use it for road-by-number conditions; use 'road' instead. Do NOT use it for a single train's delay; use 'train' instead. |

No stubs.
Gate 1.5 decision: Approve (agent decision under overnight batch authorization 2026-12-05, lane policy rev 2). 28 absorbed + 7 novel hand-code (board, train, road-weather near, road, vessel, port, disruptions). No stubs.
