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
| 12 | Rail traffic restriction notifications | rata API | (generated endpoint) trafficrestriction-notifications list | |
| 13 | Trackwork notifications | rata API | (generated endpoint) trackwork-notifications list | |
| 14 | Rail passenger information (active) | rata API | (generated endpoint) passenger-information active | |
| 15 | Road weather stations + data | liikennetilanne.fintraffic.fi | (generated endpoint) weather stations / station-data | |
| 16 | Road weather forecasts by section | tie API | (generated endpoint) weather forecast-sections | |
| 17 | Weathercam stations + image URLs | liikennetilanne | (generated endpoint) weathercam stations | |
| 18 | Traffic announcements (incidents) | liikennetilanne | (generated endpoint) traffic-message announcements | |
| 19 | Roadworks | liikennetilanne | (generated endpoint) traffic-message roadworks | |
| 20 | Weight restrictions / exempted transports | tie API | (generated endpoint) traffic-message weight-restrictions | |
| 21 | TMS (traffic measurement) stations + data | tie API | (generated endpoint) tms stations / data | |
| 22 | Variable message signs | tie API | (generated endpoint) variable-sign signs | |
| 23 | AIS vessel latest locations | node-digitraffic / marinetraffic-like | (generated endpoint) ais locations | |
| 24 | AIS vessel metadata | meri API | (generated endpoint) ais vessels | synced |
| 25 | Port-call visits | meri API | (generated endpoint) port-call visits | |
| 26 | Ports (locodes) | meri API | (generated endpoint) port-call ports | synced |
| 27 | Winter navigation (icebreakers, restrictions) | meri API | (generated endpoint) winter-navigation vessels / locations | |
| 28 | Aids-to-navigation faults | meri API | (generated endpoint) aton faults | |
